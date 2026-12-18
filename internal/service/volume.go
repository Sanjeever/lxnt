package service

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/Sanjeever/lxnt/internal/linux"
)

// 卷内的名称始终属于来宾。宿主只打开固定名称的归档和锁文件。
type Volume struct {
	dir    string
	lock   *os.File
	target string
}

func OpenVolume(dir string, root []linux.File, target string) (*Volume, []linux.File, error) {
	err := os.Mkdir(dir, 0700)
	if err != nil && !errors.Is(err, os.ErrExist) {
		return nil, nil, err
	}
	lock, err := lockVolume(filepath.Join(dir, "lxnt.lock"), err == nil)
	if err != nil {
		return nil, nil, err
	}
	v := &Volume{dir: dir, lock: lock, target: target}
	files, err := v.load(root)
	if err != nil {
		v.Close()
		return nil, nil, err
	}
	return v, files, nil
}

func (v *Volume) Close() error { return v.lock.Close() }

const volumeFormat = "lxnt-volume-v1"

func (v *Volume) load(root []linux.File) ([]linux.File, error) {
	path := filepath.Join(v.dir, "files.zip")
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return root, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > linux.MaxWritten+1<<20 {
		return nil, fmt.Errorf("invalid volume archive %q", path)
	}
	r, err := zip.OpenReader(path)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	if r.Comment != volumeFormat || len(r.File) > linux.MaxVolumeFiles || len(root)+len(r.File) > linux.MaxFiles {
		return nil, fmt.Errorf("invalid volume format or too many files in %q", path)
	}
	seen := make(map[string]bool)
	for _, f := range root {
		seen[f.Name] = true
	}
	remaining := uint64(linux.MaxWritten)
	for _, item := range r.File {
		name, mode := item.Name, item.Mode()
		if name == "" || name == "." || name == ".." || len(name) > 255 || strings.ContainsAny(name, "/\x00") ||
			mode&^0o755 != 0 || item.Method != zip.Store || item.UncompressedSize64 > remaining {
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
		root = append(root, linux.File{Name: name, Data: data, Mode: uint32(mode), Created: true})
		seen[name] = true
		remaining -= uint64(len(data))
	}
	return root, nil
}

func (v *Volume) Save(files []linux.File) error {
	tmp, err := os.CreateTemp(v.dir, ".files-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	err = v.writeVolume(tmp, files)
	if err == nil {
		err = tmp.Sync()
	}
	if err = errors.Join(err, tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), filepath.Join(v.dir, "files.zip"))
}

func (v *Volume) writeVolume(dst io.Writer, files []linux.File) error {
	w := zip.NewWriter(dst)
	if err := w.SetComment(volumeFormat); err != nil {
		return err
	}
	for _, f := range files {
		if !f.Created || f.Name == "" {
			continue
		}
		name := f.Name
		if v.target != "" {
			var ok bool
			name, ok = strings.CutPrefix(name, v.target+"/")
			if !ok {
				continue
			}
		}
		if strings.Contains(name, "/") {
			return fmt.Errorf("unsupported nested volume file %q", name)
		}
		h := &zip.FileHeader{Name: name, Method: zip.Store}
		h.SetMode(os.FileMode(f.Mode))
		entry, err := w.CreateHeader(h)
		if err != nil {
			return err
		}
		if _, err := entry.Write(f.Data); err != nil {
			return err
		}
	}
	return w.Close()
}
