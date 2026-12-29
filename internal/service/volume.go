package service

import (
	"archive/zip"
	"compress/flate"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Sanjeever/lxnt/internal/linux"
)

// 卷内的名称始终属于来宾。宿主只打开固定名称的归档和锁文件。
type Volume struct {
	entries     int // 卷内文件和目录的总数上限
	limit       int // 卷内文件的数据字节上限
	dir         string
	lock        *os.File
	target      string
	rootComment string                      // 私有挂载遮住卷根时，仍保留打开卷时的根目录元数据
	compressed  map[string]*compressedEntry // 上次成功同步的各个卷内路径对应的压缩数据
	compressor  *flate.Writer               // 同一挂载期间串行保存的 Deflate 工作区
}

func OpenVolume(dir string, root []linux.File, target string) (*Volume, []linux.File, error) {
	return openVolume(dir, root, target, 0, 0)
}

func openVolume(dir string, root []linux.File, target string, writableMiB, entries int) (*Volume, []linux.File, error) {
	limit, err := linux.WritableBytes(writableMiB)
	if err != nil {
		return nil, nil, err
	}
	entries, err = linux.VolumeEntryLimit(entries)
	if err != nil {
		return nil, nil, err
	}
	err = os.Mkdir(dir, 0700)
	if err != nil && !errors.Is(err, os.ErrExist) {
		return nil, nil, err
	}
	lock, err := lockVolume(filepath.Join(dir, "lxnt.lock"), err == nil)
	if err != nil {
		return nil, nil, err
	}
	v := &Volume{dir: dir, lock: lock, target: target, limit: limit, entries: entries}
	files, err := v.load(root)
	if err != nil {
		v.Close()
		return nil, nil, err
	}
	return v, files, nil
}

func (v *Volume) Close() error { return v.lock.Close() }

const volumeFormat = "lxnt-volume-v1"
const volumeRootFormat = "lxnt-volume-v2\n"

// ZIP 自带的修改时间不能保留纳秒精度。旧卷可省略时间字段或整个注释。
type volumeMetadata struct {
	UID   *uint32          `json:"uid"`             // 来宾文件的用户编号
	GID   *uint32          `json:"gid"`             // 来宾文件的组编号
	Times *linux.FileTimes `json:"times,omitempty"` // 来宾显式设置的时间戳
}

// 卷根复用镜像中的挂载点，不占用子项配额。根元数据保存在 ZIP 的全局注释中。
type volumeRootMetadata struct {
	volumeMetadata         // 卷根的属主和时间戳
	Mode           *uint32 `json:"mode"` // 目录权限、粘滞位和 setgid 位
}

func (v *Volume) load(root []linux.File) ([]linux.File, error) {
	var slots []int
	rootIndex := -1
	if v.target != "" {
		for i, f := range root {
			if f.Name == v.target && f.Directory {
				rootIndex = i
			}
			if strings.HasPrefix(f.Name, v.target+"/") {
				if !f.Directory {
					return nil, fmt.Errorf("unsupported image volume entry %q", f.Name)
				}
				slots = append(slots, i)
			}
		}
	}
	path := filepath.Join(v.dir, "files.zip")
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		if len(slots) == 0 {
			return root, nil
		}
		// 首次挂载就保存镜像预置的目录，即使来宾随后没有写入。
		files := slices.Clone(root)
		for _, i := range slots {
			files[i].Created = true
		}
		return files, v.Save(files)
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > v.archiveLimit() {
		return nil, fmt.Errorf("invalid volume archive %q", path)
	}
	r, err := zip.OpenReader(path)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	if len(r.File) > v.entries || len(root)-len(slots)+len(r.File) > linux.FileLimit(root) {
		return nil, fmt.Errorf("invalid volume format or too many files in %q", path)
	}
	var meta volumeRootMetadata
	if r.Comment != volumeFormat {
		raw, ok := strings.CutPrefix(r.Comment, volumeRootFormat)
		if !ok || rootIndex < 0 || json.Unmarshal([]byte(raw), &meta) != nil ||
			meta.UID == nil || meta.GID == nil || meta.Mode == nil || *meta.Mode&^03777 != 0 {
			return nil, fmt.Errorf("invalid volume root metadata in %q", path)
		}
	}
	seen := make(map[string]bool)
	for _, f := range root {
		seen[f.Name] = true
	}
	for _, i := range slots {
		delete(seen, root[i].Name)
	}
	remaining := uint64(v.limit)
	restored := make([]linux.File, 0, len(r.File))
	directories := make(map[string]bool)
	for _, item := range r.File {
		name, dir := strings.CutSuffix(item.Name, "/")
		mode := item.Mode()
		allowed := os.FileMode(0755)
		if dir {
			if v.target == "" || !mode.IsDir() || item.UncompressedSize64 != 0 || item.Comment == "" {
				return nil, fmt.Errorf("invalid volume directory %q", name)
			}
			allowed = 0777 | os.ModeDir | os.ModeSticky | os.ModeSetgid
		}
		methodOK := item.Method == zip.Store || !dir && item.Method == zip.Deflate
		if !validVolumeName(name, v.target) || mode&^allowed != 0 || !methodOK || item.UncompressedSize64 > remaining {
			return nil, fmt.Errorf("invalid or conflicting volume file %q", name)
		}
		if v.target != "" {
			name = v.target + "/" + name
		}
		if seen[name] || len(name) >= 4096 {
			return nil, fmt.Errorf("invalid or conflicting volume file %q", name)
		}
		src, err := item.Open()
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(io.LimitReader(src, int64(remaining)+1))
		if err = errors.Join(err, src.Close()); err != nil {
			return nil, err
		}
		if uint64(len(data)) != item.UncompressedSize64 {
			return nil, fmt.Errorf("invalid volume file size for %q", name)
		}
		f := linux.File{Name: name, Data: data, Mode: uint32(mode.Perm()), Created: true, Directory: dir}
		if dir {
			directories[name] = true
			if mode&os.ModeSetgid != 0 {
				f.Mode |= 02000
			}
			if mode&os.ModeSticky != 0 {
				f.Mode |= 01000
			}
		}
		if item.Comment != "" {
			var meta volumeMetadata
			if json.Unmarshal([]byte(item.Comment), &meta) != nil || meta.UID == nil || meta.GID == nil {
				return nil, fmt.Errorf("invalid volume metadata for %q", name)
			}
			f.Owner = &linux.Owner{UID: *meta.UID, GID: *meta.GID}
			f.Times = meta.Times
		}
		restored = append(restored, f)
		seen[name] = true
		remaining -= uint64(len(data))
	}
	// 来宾节点可复用，归档里的子节点可能早于父目录出现。
	for _, f := range restored {
		if i := strings.LastIndexByte(f.Name, '/'); i >= 0 && f.Name[:i] != v.target && !directories[f.Name[:i]] {
			return nil, fmt.Errorf("missing volume parent directory for %q", f.Name)
		}
	}
	// 已有卷完全遮住镜像目录。复用其槽位，避免改变卷外节点和硬链接的编号。
	files := make([]linux.File, len(root)+max(0, len(restored)-len(slots)))
	copy(files, root)
	if meta.Mode != nil {
		f := &files[rootIndex]
		f.Created, f.Mode, f.Times = true, *meta.Mode, meta.Times
		f.Owner = &linux.Owner{UID: *meta.UID, GID: *meta.GID}
		v.rootComment = r.Comment
	}
	for _, i := range slots {
		files[i] = linux.File{}
		if len(restored) != 0 {
			files[i], restored = restored[0], restored[1:]
		}
	}
	copy(files[len(root):], restored)
	return files, nil
}

func validVolumeName(name, target string) bool {
	if len(name) >= 4096 || strings.ContainsRune(name, 0) || target == "" && strings.Contains(name, "/") {
		return false
	}
	for _, part := range strings.Split(name, "/") {
		if part == "" || part == "." || part == ".." || len(part) > 255 {
			return false
		}
	}
	return true
}

func (v *Volume) archiveLimit() int64 { return int64(v.limit) + 1<<20 }

func (v *Volume) Save(files []linux.File) error {
	// 外部调用方可以直接改写 File.Data，不能依赖来宾文件的内容标识。
	return v.save(files, nil)
}

func (v *Volume) saveGuest(files []linux.File) error {
	if v.limit <= linux.MaxWritten {
		return v.Save(files)
	}
	return v.save(files, make(map[string]*compressedEntry))
}

func (v *Volume) save(files []linux.File, next map[string]*compressedEntry) error {
	tmp, err := os.CreateTemp(v.dir, ".files-*")
	if err != nil {
		return err
	}
	err = v.writeVolume(tmp, files, next)
	if v.compressor != nil {
		// 即使写入失败也断开对本次归档、来宾文件和分片缓存的引用。
		v.compressor.Reset(io.Discard)
	}
	if err == nil {
		var info os.FileInfo
		info, err = tmp.Stat()
		if err == nil && info.Size() > v.archiveLimit() {
			err = fmt.Errorf("volume archive exceeds size limit")
		}
	}
	if err == nil {
		err = tmp.Sync()
	}
	if err = errors.Join(err, tmp.Close()); err == nil {
		err = replaceVolume(tmp.Name(), filepath.Join(v.dir, "files.zip"))
	}
	if err != nil {
		os.Remove(tmp.Name())
		return err
	}
	v.compressed = next
	return nil
}

const maxCompressedBytes = 8 << 20

type compressedEntry struct {
	id     *byte            // 该次保存时的整文件内容标识
	header *zip.FileHeader  // ZIP 写入器在关闭条目时填入 CRC 和长度
	data   []byte           // 当前挂载期间由压缩器生成的 Deflate 字节
	parts  []compressedPart // 各分片在 data 中的位置和对应的来宾数据标识
}

type compressedPart struct {
	id  *byte // 该分片尚未被来宾覆盖时保持不变
	end int   // 本分片压缩数据的结束偏移
}

type partWriter struct {
	encoder *flate.Writer    // 各片段独立开始压缩，避免引用前一片的字节
	out     io.Writer        // 同时写入 ZIP 和有界内存副本
	file    *linux.File      // 正在提交的来宾文件
	current *compressedEntry // 本次生成的分片索引
	old     *compressedEntry // 上一次成功提交的同名条目
}

func (w *partWriter) Write(p []byte) (int, error) {
	if len(p) != len(w.file.Data) {
		return 0, fmt.Errorf("expected complete file for volume compression")
	}
	w.current.parts = make([]compressedPart, 0, (len(p)+linux.ContentPartSize-1)/linux.ContentPartSize)
	for offset := 0; offset < len(p); offset += linux.ContentPartSize {
		i := offset / linux.ContentPartSize
		id := w.file.ContentPartID(i)
		if w.old != nil && i < len(w.old.parts) && w.old.parts[i].id == id {
			start := 0
			if i > 0 {
				start = w.old.parts[i-1].end
			}
			if _, err := w.out.Write(w.old.data[start:w.old.parts[i].end]); err != nil {
				return offset, err
			}
		} else {
			w.encoder.Reset(w.out)
			if _, err := w.encoder.Write(p[offset:min(offset+linux.ContentPartSize, len(p))]); err != nil {
				return offset, err
			}
			// Z_SYNC_FLUSH 将非终止块对齐到字节边界，整条目只在 Close 写入流尾。
			if err := w.encoder.Flush(); err != nil {
				return offset, err
			}
		}
		if w.current.header != nil {
			w.current.parts = append(w.current.parts, compressedPart{id, len(w.current.data)})
		}
	}
	return len(p), nil
}

func (w *partWriter) Close() error {
	w.encoder.Reset(w.out)
	return w.encoder.Close()
}

func (e *compressedEntry) matches(id *byte, h *zip.FileHeader, size int) bool {
	return e != nil && e.id == id && e.header.ExternalAttrs == h.ExternalAttrs &&
		e.header.Comment == h.Comment && e.header.UncompressedSize64 == uint64(size)
}

func (e *compressedEntry) copyTo(w *zip.Writer) error {
	// CreateRaw 接管头部。保留上次提交的副本，直到本次归档原子替换成功。
	header := *e.header
	dst, err := w.CreateRaw(&header)
	if err != nil {
		return err
	}
	_, err = dst.Write(e.data)
	return err
}

type captureEntry struct {
	entry *compressedEntry // 当前正在写入的条目
	space *int             // 该次保存仍可保留的压缩数据容量
}

// 归档始终写入完整内容。超过缓存容量时丢弃该条目的副本。
func (c captureEntry) Write(p []byte) (int, error) {
	e := c.entry
	if e.header == nil {
		return len(p), nil
	}
	if need := len(e.data) + len(p); need > cap(e.data) {
		available := cap(e.data) + *c.space
		if need > available {
			*e = compressedEntry{}
			return len(p), nil
		}
		buf := make([]byte, len(e.data), min(available, max(need, 2*cap(e.data))))
		copy(buf, e.data)
		e.data = buf
		*c.space = available - cap(buf)
	}
	e.data = append(e.data, p...)
	return len(p), nil
}

func (v *Volume) writeVolume(dst io.Writer, files []linux.File, next map[string]*compressedEntry) error {
	remaining := v.limit
	space := maxCompressedBytes
	entries := 0
	w := zip.NewWriter(dst)
	var capture *partWriter
	w.RegisterCompressor(zip.Deflate, func(out io.Writer) (io.WriteCloser, error) {
		if v.compressor == nil {
			var err error
			v.compressor, err = flate.NewWriter(out, flate.BestSpeed)
			if err != nil {
				return nil, err
			}
		} else {
			v.compressor.Reset(out)
		}
		if capture != nil {
			// 小范围覆盖时按上次归档大小预留最多一个分片的增长空间，避免反复复制前缀。
			if old := capture.old; old != nil && len(old.data) > 0 && len(old.data) <= space {
				n := min(space, len(old.data)+linux.ContentPartSize, 2*len(old.data))
				capture.current.data = make([]byte, 0, n)
				space -= n
			}
			capture.encoder = v.compressor
			capture.out = io.MultiWriter(out, captureEntry{capture.current, &space})
			return capture, nil
		}
		return v.compressor, nil
	})
	comment := v.rootComment
	if comment == "" {
		comment = volumeFormat
	}
	for i := range files {
		f := &files[i]
		if !f.Created || f.Name == "" {
			continue
		}
		name := f.Name
		if v.target != "" && name == v.target {
			if !f.Directory || f.Owner == nil || len(f.Data) != 0 || f.Mode&^03777 != 0 {
				return fmt.Errorf("invalid volume root %q", name)
			}
			raw, err := json.Marshal(volumeRootMetadata{
				volumeMetadata: volumeMetadata{UID: &f.Owner.UID, GID: &f.Owner.GID, Times: f.Times},
				Mode:           &f.Mode,
			})
			if err != nil {
				return err
			}
			comment = volumeRootFormat + string(raw)
			continue
		}
		if v.target != "" {
			var ok bool
			name, ok = strings.CutPrefix(name, v.target+"/")
			if !ok {
				continue
			}
		}
		if !validVolumeName(name, v.target) {
			return fmt.Errorf("invalid volume entry %q", name)
		}
		entries++
		if entries > v.entries {
			return fmt.Errorf("volume exceeds %d entries", v.entries)
		}
		if len(f.Data) > remaining {
			return fmt.Errorf("volume files exceed writable budget of %d bytes", v.limit)
		}
		remaining -= len(f.Data)
		h := &zip.FileHeader{Name: name, Method: zip.Store}
		// 大卷中的预分配文件含有大量零页。预算始终按未压缩的字节数计算。
		if v.limit > linux.MaxWritten && len(f.Data) >= linux.ContentPartSize {
			h.Method = zip.Deflate
		}
		mode := os.FileMode(f.Mode & 0777)
		if f.Directory {
			if v.target == "" || f.Owner == nil || len(f.Data) != 0 {
				return fmt.Errorf("invalid volume directory %q", name)
			}
			h.Name += "/"
			mode |= os.ModeDir
			if f.Mode&02000 != 0 {
				mode |= os.ModeSetgid
			}
			if f.Mode&01000 != 0 {
				mode |= os.ModeSticky
			}
		}
		h.SetMode(mode)
		if f.Owner != nil {
			raw, err := json.Marshal(volumeMetadata{UID: &f.Owner.UID, GID: &f.Owner.GID, Times: f.Times})
			if err != nil {
				return err
			}
			h.Comment = string(raw)
		}
		capture = nil
		var id *byte
		if next != nil && h.Method == zip.Deflate {
			id = f.ContentID()
		}
		if id != nil {
			old := v.compressed[name]
			if old.matches(id, h, len(f.Data)) {
				if err := old.copyTo(w); err != nil {
					return err
				}
				// CreateRaw 会先关闭前一个压缩流，此时才能确定剩余容量。
				if cap(old.data) <= space {
					space -= cap(old.data)
					next[name] = old
				}
				continue
			}
			next[name] = &compressedEntry{id: id, header: h}
			capture = &partWriter{file: f, current: next[name], old: old}
		}
		entry, err := w.CreateHeader(h)
		if err != nil {
			return err
		}
		if _, err := entry.Write(f.Data); err != nil {
			return err
		}
	}
	if err := w.SetComment(comment); err != nil {
		return err
	}
	return w.Close()
}
