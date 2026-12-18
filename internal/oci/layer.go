package oci

import (
	"archive/tar"
	"bytes"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/Sanjeever/lxnt/internal/linux"
)

const (
	maxFiles     = 256
	maxRootBytes = 16 << 20
)

// 仅组装运行器能够表示的单层来宾目录，不把归档路径交给宿主文件系统。
func assemble(layers [][]byte) ([]linux.File, error) {
	root := make(map[string]linux.File)
	for i, data := range layers {
		if err := apply(root, data); err != nil {
			return nil, fmt.Errorf("apply layer %d: %w", i, err)
		}
	}
	files := make([]linux.File, 0, len(root))
	for _, f := range root {
		files = append(files, f)
	}
	slices.SortFunc(files, func(a, b linux.File) int { return strings.Compare(a.Name, b.Name) })
	return files, nil
}

func apply(root map[string]linux.File, data []byte) error {
	tr := tar.NewReader(bytes.NewReader(data))
	seen := make(map[string]bool)
	add := make(map[string]linux.File)
	remaining := int64(maxRootBytes)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		name := strings.TrimPrefix(h.Name, "./")
		if h.Typeflag != tar.TypeReg || name == "" || name == "." || name == ".." ||
			len(name) > 255 || strings.ContainsAny(name, "/\\") {
			return fmt.Errorf("unsupported root entry %q (type %d)", h.Name, h.Typeflag)
		}
		if seen[name] || len(seen) >= 2*maxFiles+1 {
			return fmt.Errorf("duplicate or excess layer entry %q", name)
		}
		seen[name] = true
		// 删除操作只作用于下层，当前层新增项一律最后写入。
		if target, ok := strings.CutPrefix(name, ".wh."); ok {
			if h.Size != 0 || target == "" || target == "." || target == ".." {
				return fmt.Errorf("invalid whiteout %q", name)
			}
			if name == ".wh..wh..opq" {
				clear(root)
			} else {
				delete(root, target)
			}
			continue
		}
		if h.Size > remaining || len(add) >= maxFiles {
			return fmt.Errorf("layer exceeds guest root limits")
		}
		if h.Mode != 0o444 && h.Mode != 0o555 || h.Uid != 1000 || h.Gid != 1000 {
			return fmt.Errorf("unsupported metadata for %q: mode %o, uid %d, gid %d", name, h.Mode, h.Uid, h.Gid)
		}
		b := make([]byte, h.Size)
		if _, err := io.ReadFull(tr, b); err != nil {
			return fmt.Errorf("read %q: %w", name, err)
		}
		remaining -= h.Size
		add[name] = linux.File{Name: name, Data: b, Executable: h.Mode == 0o555}
	}
	for name, f := range add {
		root[name] = f
	}
	total := 0
	for _, f := range root {
		total += len(f.Data)
	}
	if len(root) > maxFiles || total > maxRootBytes {
		return fmt.Errorf("merged image exceeds guest root limits")
	}
	return nil
}
