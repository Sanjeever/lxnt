package runner

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Sanjeever/lxnt/internal/linux"
)

type boundFile struct {
	*os.File
	space *int64
	size  int64
}

// 来宾任务依次执行，按每个文件最近观测到的大小共享导入配额。
func (f *boundFile) Size() (int64, error) {
	info, err := f.Stat()
	if err != nil {
		return 0, err
	}
	growth := info.Size() - f.size
	if growth > *f.space {
		return 0, fmt.Errorf("guest files exceed 16 MiB")
	}
	*f.space -= growth
	f.size = info.Size()
	return f.size, nil
}

func (f *boundFile) ReadAt(dst []byte, offset int64) (int, error) {
	size, err := f.Size()
	if err != nil {
		return 0, err
	}
	if offset >= size {
		return 0, io.EOF
	}
	n, err := f.File.ReadAt(dst[:min(int64(len(dst)), size-offset)], offset)
	if n < len(dst) && err == nil {
		err = io.EOF
	}
	return n, err
}

type boundFiles []*os.File

func (files boundFiles) Close() error {
	var err error
	for _, f := range files {
		err = errors.Join(err, f.Close())
	}
	return err
}

// BindAt 按来宾绝对路径覆盖已有普通文件。目标只与镜像条目比较，不参与宿主路径解析。
func BindAt(path, target string, files []linux.File) ([]linux.File, io.Closer, error) {
	if target == "" {
		return Bind(path, files)
	}
	name, absolute := strings.CutPrefix(target, "/")
	if !absolute || name == "" {
		return nil, nil, fmt.Errorf("expected an absolute guest file path, got %q", target)
	}
	for i, file := range files {
		if name != file.Name {
			continue
		}
		if file.Directory || file.Link != "" || file.HardLink != nil || file.Executable || file.Source != nil || file.Created {
			break
		}
		f, err := openRegular(path, nil)
		if err != nil {
			return nil, nil, err
		}
		space := int64(16 << 20)
		src := &boundFile{File: f, space: &space}
		if _, err := src.Size(); err != nil {
			return nil, nil, errors.Join(err, f.Close())
		}
		root := slices.Clone(files)
		root[i] = linux.File{Name: file.Name, Source: src, Mode: 0444, Owner: file.Owner}
		return root, f, nil
	}
	return nil, nil, fmt.Errorf("expected an existing non-executable image file at %q", target)
}

func Bind(path string, files []linux.File) ([]linux.File, io.Closer, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, nil, err
	}
	paths := []string{path}
	if info.IsDir() {
		dir, err := os.Open(path)
		if err != nil {
			return nil, nil, err
		}
		entries, err := dir.ReadDir(257)
		dir.Close()
		if err != nil && err != io.EOF {
			return nil, nil, err
		}
		paths = make([]string, len(entries))
		for i, entry := range entries {
			paths[i] = filepath.Join(path, entry.Name())
		}
		slices.Sort(paths)
	}
	if len(files)+len(paths) > 256 {
		return nil, nil, fmt.Errorf("too many guest files (limit 256)")
	}
	space := int64(16 << 20)
	for _, file := range files {
		space -= int64(len(file.Data))
	}
	var handles boundFiles
	for _, path := range paths {
		f, err := openRegular(path, files)
		if err != nil {
			return nil, nil, errors.Join(err, handles.Close())
		}
		handles = append(handles, f)
		src := &boundFile{File: f, space: &space}
		if _, err := src.Size(); err != nil {
			return nil, nil, errors.Join(err, handles.Close())
		}
		files = append(files, linux.File{Name: filepath.Base(path), Source: src})
	}
	return files, handles, nil
}

func openRegular(path string, files []linux.File) (*os.File, error) {
	name := filepath.Base(path)
	if name == "." || name == ".." || len(name) > 255 {
		return nil, fmt.Errorf("invalid guest file name %q", name)
	}
	for _, f := range files {
		if f.Name == name {
			return nil, fmt.Errorf("duplicate guest file %q", name)
		}
	}
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("expected a regular file: %q", path)
	}
	return os.Open(path)
}

func snapshot(paths, executables []string) ([]linux.File, error) {
	if len(paths)+len(executables) > 256 {
		return nil, fmt.Errorf("too many guest files (limit 256)")
	}
	var files []linux.File
	remaining := int64(16 << 20)
	for i, path := range slices.Concat(paths, executables) {
		f, err := openRegular(path, files)
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(io.LimitReader(f, remaining+1))
		closeErr := f.Close()
		if err != nil {
			return nil, fmt.Errorf("read %q: %w", path, err)
		}
		if closeErr != nil {
			return nil, closeErr
		}
		remaining -= int64(len(data))
		if remaining < 0 {
			return nil, fmt.Errorf("guest files exceed 16 MiB")
		}
		files = append(files, linux.File{Name: filepath.Base(path), Data: data, Executable: i >= len(paths)})
	}
	return files, nil
}
