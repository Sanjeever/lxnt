package linux

import (
	"fmt"
	"io"
	"strings"
)

// 绑定文件由宿主预先打开。多个来宾描述符各自维护偏移，不共享宿主游标。
type ReadOnlyFile interface {
	io.ReaderAt
	Size() (int64, error)
}

const MaxWritten = 16 << 20
const MaxFiles = 4096
const MaxLargeFiles = 12288
const MaxVolumeFiles = 256

// 只有显式授权的大镜像才能导入超过默认上限的文件表。挂载和来宾创建不能跨越这个边界。
func FileLimit(files []File) int {
	if len(files) > MaxFiles {
		return MaxLargeFiles
	}
	return MaxFiles
}

// 仅在镜像已有 /dev 目录且挂载点空缺时提供来宾设备，保留原有节点和链接。
func MountNull(files []File) ([]File, error) {
	dev := findNode(files, "dev")
	if dev == 0 || !files[dev-1].Directory || findNode(files, "dev/null") != 0 {
		return files, nil
	}
	if len(files) >= FileLimit(files) {
		return nil, fmt.Errorf("no guest file slot for /dev/null")
	}
	return append(files, File{Name: "dev/null", Mode: 0666, Owner: &Owner{}, nullDevice: true}), nil
}

func (t *Task) canCreate(name string) int64 {
	if dir := parent(name); dir != "" {
		if t.SyncVolume != nil && t.VolumeDir == "" {
			return enosys
		}
		if t.Files[findNode(t.Files, dir)-1].access(t.Identity())&2 == 0 {
			return eacces
		}
	} else if t.uid != t.rootOwner.UID {
		return eacces
	}
	return 0
}

func (t *Task) freeNode() uint16 {
	for i, f := range t.Files {
		if f.Name == "" && t.fileRefs[i] == 0 {
			return uint16(i + 1)
		}
	}
	if len(t.Files) >= FileLimit(t.Files) {
		return 0
	}
	return uint16(len(t.Files) + 1)
}

func (t *Task) mkdir(addr uint64, mode uint32) int64 {
	raw, errno := t.pathname(addr)
	if errno != 0 {
		return errno
	}
	path := strings.TrimRight(string(raw), "/")
	if path == "" {
		return eexist
	}
	_, name, errno := t.Identity().resolve(t.Files, t.CWD.node, path, false)
	if errno == 0 {
		return eexist
	}
	if name == "" {
		return errno
	}
	if err := t.canCreate(name); err != 0 {
		return err
	}
	dir := parent(name)
	if t.SyncVolume != nil && dir == t.VolumeDir {
		return enosys
	}
	node := t.freeNode()
	if node == 0 {
		return enospc
	}
	f := File{Name: name, Directory: true, tempDir: true, Mode: mode & 0o1755, Owner: &Owner{UID: t.uid, GID: t.gid}}
	if parentNode := findNode(t.Files, dir); parentNode != 0 {
		d := t.Files[parentNode-1]
		if d.Mode&0o2000 != 0 && d.Owner != nil {
			f.Owner.GID = d.Owner.GID
			f.Mode |= 0o2000
		}
	}
	if int(node) > len(t.Files) {
		t.Files = append(t.Files, File{})
	}
	t.Files[node-1] = f
	return 0
}

func (t *Task) chown(addr uint64, uid, gid uint32) int64 {
	node, _, errno := t.lookup(addr)
	if errno != 0 {
		return errno
	}
	if node == 0 || !t.Files[node-1].tempDir {
		return enosys
	}
	f := &t.Files[node-1]
	owner := *f.Owner
	if uid != ^uint32(0) {
		owner.UID = uid
	}
	if gid != ^uint32(0) {
		owner.GID = gid
	}
	if t.uid != 0 && (f.Owner.UID != t.uid || owner.UID != t.uid || owner.GID != f.Owner.GID && !t.Identity().inGroup(owner.GID)) {
		return eperm
	}
	f.Owner = &owner
	return 0
}

func (t *Task) LoadFiles(files []File) {
	t.Files = files
	t.FilesChanged = false
	t.written = 0
	for i, f := range files {
		if f.Created {
			if f.Owner == nil {
				owner := Owner{UID: t.uid, GID: t.gid}
				files[i].Owner = &owner
			}
			t.written += len(f.Data)
		}
	}
}

// Docker 和 --image-user 保留镜像挂载点的目录元数据，默认私有卷由启动用户独占。
func (t *Task) MountVolume(target string, save func([]File) error, imageMetadata bool) error {
	if target != "" && save != nil {
		node := findNode(t.Files, target)
		if node == 0 || !t.Files[node-1].Directory {
			return fmt.Errorf("missing guest volume directory %q", target)
		}
		if !imageMetadata {
			t.Files[node-1] = File{Name: target, Directory: true, Mode: 0700, Owner: &Owner{UID: t.uid, GID: t.gid}}
		}
	}
	t.VolumeDir, t.SyncVolume = target, save
	return nil
}

func (t *Task) rename(from, to uint64) int64 {
	const ebusy = -16
	src, _, errno := t.lookupPath(from, false)
	if errno != 0 {
		return errno
	}
	dst, name, errno := t.lookupPath(to, false)
	if errno != 0 && name == "" {
		return errno
	}
	if src == 0 || dst == 0 && name == "" {
		return ebusy
	}
	if !t.Files[src-1].Created || dst != 0 && !t.Files[dst-1].Created {
		return eacces
	}
	if dst != 0 {
		name = t.Files[dst-1].Name
	}
	if t.VolumeDir != "" && (parent(t.Files[src-1].Name) == t.VolumeDir) != (parent(name) == t.VolumeDir) {
		const exdev = -18
		return exdev
	}
	if dst == 0 {
		if errno := t.canCreate(name); errno != 0 {
			return errno
		}
	}
	if src == dst {
		return 0
	}
	if dst != 0 {
		t.Files[dst-1].Name = ""
		t.releaseUnlinked(dst)
	}
	t.Files[src-1].Name = name
	t.FilesChanged = true
	return 0
}

// 替换后旧节点仍可通过已打开的描述符访问，最后一次关闭时才归还配额。
func (t *Task) releaseUnlinked(node uint16) {
	f := &t.Files[node-1]
	if f.Name == "" && t.fileRefs[node-1] == 0 {
		t.written -= len(f.Data)
		*f = File{}
	}
}

func (t *Task) syncFile(fd uint32) int64 {
	switch t.descriptor(fd) {
	case closedFD:
		return ebadf
	case fileFD:
		f := t.Files[t.fds[fd].node-1]
		if !f.Created || parent(f.Name) != t.VolumeDir {
			return enosys
		}
	case rootFD:
		node := t.fds[fd].node
		if node == 0 && t.VolumeDir != "" || node != 0 && t.Files[node-1].Name != t.VolumeDir {
			return enosys
		}
	default:
		return einval
	}
	if t.SyncVolume == nil {
		return enosys
	}
	// 卷作为单个归档提交。文件和目录同步都覆盖当前全部可写文件。
	if t.FilesChanged {
		if err := t.SyncVolume(t.Files); err != nil {
			const eio = -5
			return eio
		}
		t.FilesChanged = false
	}
	return 0
}

func (f *File) permissions() uint32 {
	if f.Owner != nil {
		return f.Mode
	}
	if f.Executable {
		return 0o555
	}
	if !f.Created {
		return 0o444
	}
	return f.Mode
}

// 只根据来宾身份选取权限位，镜像和挂载的只读限制单独检查。
func (f *File) access(user Owner) uint32 {
	mode := f.permissions()
	if f.Owner == nil || f.Owner.UID == user.UID {
		return mode >> 6 & 7
	}
	if user.inGroup(f.Owner.GID) {
		return mode >> 3 & 7
	}
	return mode & 7
}

func (f *File) canExecute(user Owner) bool {
	return f.Executable && f.access(user)&1 != 0
}

// 镜像中的 set-ID 文件即使禁止执行，也不能用挂载替换。
func (f *File) CanMountOver() bool {
	return !f.Directory && f.Link == "" && f.HardLink == nil && !f.Executable && f.Mode&0o6000 == 0 && f.Source == nil && !f.Created
}

func (t *Task) positionedFile(fd uint32, offset uint64) (*openFile, int64) {
	const espipe = -29
	kind := t.descriptor(fd)
	if kind == closedFD {
		return nil, ebadf
	}
	if int64(offset) < 0 {
		return nil, einval
	}
	switch kind {
	case fileFD, rootFD:
		return t.fds[fd].openFile, 0
	case pipeReadFD, pipeWriteFD, socketFD, stdinFD, stdoutFD, stderrFD:
		return nil, espipe
	default:
		return nil, enosys
	}
}

func (t *Task) pwrite(fd uint32, addr, count, offset uint64) int64 {
	entry, errno := t.positionedFile(fd, offset)
	if errno != 0 {
		return errno
	}
	if entry.flags&3 == 0 {
		return ebadf
	}
	if count == 0 {
		return 0
	}
	if t.Files[entry.node-1].nullDevice {
		return enosys
	}
	// Linux 的 O_APPEND 仍强制追加。局部游标保留所有重复描述符的当前位置。
	if offset >= MaxWritten && entry.flags&appendFlag == 0 {
		return enospc
	}
	local := openFile{node: entry.node, flags: entry.flags, cursor: uint32(offset)}
	return t.writeFile(&local, []buffer{{addr, count}})
}

func (t *Task) pread(fd uint32, addr, count, offset uint64) (int64, error) {
	entry, errno := t.positionedFile(fd, offset)
	if errno != 0 {
		return errno, nil
	}
	if entry.kind == rootFD {
		return eisdir, nil
	}
	if entry.flags&3 == 1 {
		return ebadf, nil
	}
	data, err := t.Files[entry.node-1].readAt(offset, count, t.buf[:])
	if err != nil || len(data) == 0 {
		return 0, err
	}
	n := t.Memory.WritablePrefix(addr, len(data))
	if n == 0 {
		return efault, nil
	}
	if err := t.Memory.Write(addr, data[:n]); err != nil {
		return 0, err
	}
	return int64(n), nil
}

func (f *File) readAt(cursor, count uint64, buf []byte) ([]byte, error) {
	if f.Source == nil {
		b := f.Data[min(cursor, uint64(len(f.Data))):]
		return b[:min(count, uint64(len(b)))], nil
	}
	n, err := f.Source.ReadAt(buf[:min(count, uint64(len(buf)))], int64(cursor))
	if err != nil && err != io.EOF {
		return nil, err
	}
	return buf[:n], nil
}

func (t *Task) writeFile(entry *openFile, vectors []buffer) int64 {
	if entry.flags&3 == 0 {
		return ebadf
	}
	f := &t.Files[entry.node-1]
	at := int(entry.cursor)
	if entry.flags&appendFlag != 0 {
		at = len(f.Data)
	}
	var done int64
	for _, v := range vectors {
		for v.size != 0 {
			space := len(f.Data) + MaxWritten - t.written - at
			if space <= 0 {
				if done != 0 {
					return done
				}
				return enospc
			}
			n := int(min(uint64(space), uint64(len(t.buf)), v.size))
			if err := t.Memory.Read(v.addr, t.buf[:n]); err != nil {
				if done != 0 {
					return done
				}
				return efault
			}
			// 另一描述符截断文件后，原偏移与新写入位置之间的空洞读作零。
			if growth := at + n - len(f.Data); growth > 0 {
				f.Data = append(f.Data, make([]byte, growth)...)
				t.written += growth
			}
			copy(f.Data[at:], t.buf[:n])
			t.FilesChanged = t.FilesChanged || f.Name != ""
			at += n
			entry.cursor = uint32(at)
			done += int64(n)
			v.addr += uint64(n)
			v.size -= uint64(n)
		}
	}
	return done
}
