package runner

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"

	"github.com/Sanjeever/lxnt/internal/linux"
)

func snapshot(paths, executables []string) ([]linux.File, error) {
	if len(paths)+len(executables) > 256 {
		return nil, fmt.Errorf("too many guest files (limit 256)")
	}
	var files []linux.File
	remaining := int64(16 << 20)
	for i, path := range slices.Concat(paths, executables) {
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
		f, err := os.Open(path)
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
		files = append(files, linux.File{Name: name, Data: data, Executable: i >= len(paths)})
	}
	return files, nil
}
