package runner

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"

	"github.com/Sanjeever/lxnt/internal/linux"
)

type boundFile struct {
	*os.File
	limit int64
}

func (f boundFile) Size() (int64, error) {
	info, err := f.Stat()
	if err != nil {
		return 0, err
	}
	if info.Size() > f.limit {
		return 0, fmt.Errorf("guest files exceed 16 MiB")
	}
	return info.Size(), nil
}

func (f boundFile) ReadAt(dst []byte, offset int64) (int, error) {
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

func Bind(path string, files []linux.File) (linux.File, io.Closer, error) {
	if len(files) >= 256 {
		return linux.File{}, nil, fmt.Errorf("too many guest files (limit 256)")
	}
	f, err := openRegular(path, files)
	if err != nil {
		return linux.File{}, nil, err
	}
	src := boundFile{f, 16 << 20}
	for _, file := range files {
		src.limit -= int64(len(file.Data))
	}
	if _, err := src.Size(); err != nil {
		f.Close()
		return linux.File{}, nil, err
	}
	return linux.File{Name: filepath.Base(path), Source: src}, f, nil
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
