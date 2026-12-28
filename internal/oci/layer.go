package oci

import (
	"archive/tar"
	"bytes"
	"debug/elf"
	"fmt"
	"io"
	"math"
	"path"
	"slices"
	"strings"

	"github.com/Sanjeever/lxnt/internal/linux"
)

type layerTree struct {
	entries map[string]linux.File // 来宾根目录下的合并文件表
	owner   *linux.Owner          // 最近一层显式声明的根目录属主，未声明时为空
	hub     bool                  // 已授权的 Hub 清单，支持只读 set-ID 文件和共享库代码段
}

func (tree *layerTree) assemble(layers [][]byte) error {
	for i, data := range layers {
		if err := tree.apply(bytes.NewReader(data), int64(len(data)), maxExpandedBytes, linux.MaxFiles); err != nil {
			return fmt.Errorf("apply layer %d: %w", i, err)
		}
	}
	return nil
}

func (tree *layerTree) sortedFiles() []linux.File {
	files := make([]linux.File, 0, len(tree.entries))
	for _, f := range tree.entries {
		files = append(files, f)
	}
	slices.SortFunc(files, func(a, b linux.File) int { return strings.Compare(a.Name, b.Name) })
	// 合并所有层后，按最终表中的首个名字分配 inode。
	for i, f := range files {
		if link := f.HardLink; link != nil {
			if link.Count == 0 {
				link.Inode = uint64(i) + 2
			}
			link.Count++
		}
	}
	return files
}

func (tree *layerTree) apply(data io.Reader, remaining, maxRootBytes int64, maxFiles int) error {
	if tree.entries == nil {
		tree.entries = make(map[string]linux.File)
	}
	root := tree.entries
	tr := tar.NewReader(data)
	seen := make(map[string]bool)
	add := make(map[string]linux.File)
	var masked []string
	remaining = min(remaining, maxRootBytes)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		// 节点 0 已代表来宾根目录，不能把它作为空名称插入文件表。
		if h.Typeflag == tar.TypeDir && (h.Name == "." || h.Name == "./") {
			if seen["."] || h.Mode != 0755 || h.Size != 0 || h.Uid < 0 || h.Uid > math.MaxUint32 || h.Gid < 0 || h.Gid > math.MaxUint32 {
				return fmt.Errorf("invalid or unsupported root directory %q: mode %o, uid %d, gid %d", h.Name, h.Mode, h.Uid, h.Gid)
			}
			seen["."] = true
			tree.owner = &linux.Owner{UID: uint32(h.Uid), GID: uint32(h.Gid)}
			continue
		}
		name := strings.TrimPrefix(h.Name, "./")
		if h.Typeflag == tar.TypeDir {
			name = strings.TrimSuffix(name, "/")
		}
		if !validName(name) {
			return fmt.Errorf("unsupported root entry %q (type %d)", h.Name, h.Typeflag)
		}
		if seen[name] || len(seen) >= 2*maxFiles+1 {
			return fmt.Errorf("duplicate or excess layer entry %q", name)
		}
		seen[name] = true
		// 删除操作只作用于下层，当前层新增项一律最后写入。
		dir, base := path.Split(name)
		if target, ok := strings.CutPrefix(base, ".wh."); ok {
			if h.Typeflag != tar.TypeReg || h.Size != 0 || target == "" || target == "." || target == ".." {
				return fmt.Errorf("invalid whiteout %q", name)
			}
			if base == ".wh..wh..opq" {
				removeChildren(root, dir)
			} else {
				delete(root, dir+target)
				removeChildren(root, dir+target+"/")
			}
			continue
		}
		if h.Size > remaining || len(add)+len(masked) >= maxFiles {
			return fmt.Errorf("layer exceeds guest root limits")
		}
		allowed := int64(0o1777)
		if h.Typeflag == tar.TypeDir {
			allowed |= 0o2000
		} else if tree.hub && h.Typeflag == tar.TypeReg {
			allowed |= 0o6000
		}
		if h.Mode&^allowed != 0 || h.Uid < 0 || h.Uid > math.MaxUint32 || h.Gid < 0 || h.Gid > math.MaxUint32 {
			return fmt.Errorf("unsupported metadata for %q: mode %o, uid %d, gid %d", name, h.Mode, h.Uid, h.Gid)
		}
		f := linux.File{Name: name, Mode: uint32(h.Mode), Owner: &linux.Owner{UID: uint32(h.Uid), GID: uint32(h.Gid)}}
		switch h.Typeflag {
		case tar.TypeReg:
			// LXNT 不模拟 set-ID 执行时的身份切换。硬链接也沿用原文件的执行限制。
			f.Executable = f.Mode&0o111 != 0 && f.Mode&0o6000 == 0
			f.Data = make([]byte, h.Size)
			if _, err := io.ReadFull(tr, f.Data); err != nil {
				return fmt.Errorf("read %q: %w", name, err)
			}
			if tree.hub && f.Mode&0o6111 == 0 {
				f.Text = libraryText(f.Data)
			}
		case tar.TypeDir:
			f.Directory = true
		case tar.TypeLink:
			target := strings.TrimPrefix(h.Linkname, "./")
			src, ok := add[target]
			if !ok || src.Directory || src.Link != "" || h.Size != 0 {
				return fmt.Errorf("expected earlier regular file for hard link %q to %q", name, h.Linkname)
			}
			if src.HardLink == nil {
				src.HardLink = &linux.HardLink{}
				add[target] = src
			}
			f = src
			f.Name = name
		case tar.TypeSymlink:
			if h.Linkname == "" || len(h.Linkname) >= 4096 {
				return fmt.Errorf("invalid symlink %q", name)
			}
			f.Link = h.Linkname
		case tar.TypeChar, tar.TypeFifo:
			if !tree.hub || dir != "dev/" || h.Size != 0 {
				return fmt.Errorf("unsupported layer entry %q (type %d)", name, h.Typeflag)
			}
			// 容器设备目录遮住镜像中的设备和 FIFO。它们不能成为硬链接目标。
			masked = append(masked, name)
			continue
		default:
			return fmt.Errorf("unsupported layer entry %q (type %d)", name, h.Typeflag)
		}
		remaining -= h.Size
		add[name] = f
	}
	for _, name := range masked {
		if root[name].Directory {
			removeChildren(root, name+"/")
		}
		delete(root, name)
	}
	for name, f := range add {
		if root[name].Directory && !f.Directory {
			removeChildren(root, name+"/")
		}
	}
	for name, f := range add {
		root[name] = f
	}
	if len(masked) != 0 && !root["dev"].Directory {
		return fmt.Errorf("missing or invalid parent directory for %q", masked[0])
	}
	total := 0
	counted := make(map[*linux.HardLink]bool)
	for _, f := range root {
		if dir := path.Dir(f.Name); dir != "." && !root[dir].Directory {
			return fmt.Errorf("missing or invalid parent directory for %q", f.Name)
		}
		if f.HardLink != nil {
			if counted[f.HardLink] {
				continue
			}
			counted[f.HardLink] = true
		}
		total += len(f.Data)
	}
	if len(root) > maxFiles || int64(total) > maxRootBytes {
		return fmt.Errorf("merged image exceeds guest root limits: %d/%d entries, %d/%d bytes", len(root), maxFiles, total, maxRootBytes)
	}
	return nil
}

// 只为含单个只读代码段的 x86-64 共享库授予映射权限，普通数据仍可按原权限读取。
func libraryText(data []byte) *linux.TextRange {
	if !bytes.HasPrefix(data, []byte(elf.ELFMAG)) {
		return nil
	}
	f, err := elf.NewFile(bytes.NewReader(data))
	if err != nil || f.Type != elf.ET_DYN || f.Machine != elf.EM_X86_64 || f.Class != elf.ELFCLASS64 || f.Data != elf.ELFDATA2LSB {
		return nil
	}
	var text *linux.TextRange
	dynamic := false
	interpreter := false
	size := uint64(len(data))
	for _, p := range f.Progs {
		switch p.Type {
		case elf.PT_INTERP:
			if interpreter || p.Filesz < 2 || p.Filesz > 4096 || p.Off > size || p.Filesz > size-p.Off ||
				bytes.IndexByte(data[p.Off:p.Off+p.Filesz], 0) != int(p.Filesz)-1 {
				return nil
			}
			interpreter = true
		case elf.PT_DYNAMIC:
			dynamic = p.Filesz > 0 && p.Off <= size && p.Filesz <= size-p.Off
		case elf.PT_LOAD:
			if p.Off > size || p.Filesz > size-p.Off || p.Filesz > p.Memsz || p.Off%4096 != p.Vaddr%4096 {
				return nil
			}
			if p.Flags&elf.PF_X == 0 {
				continue
			}
			if text != nil || p.Flags != elf.PF_R|elf.PF_X || p.Filesz == 0 {
				return nil
			}
			text = &linux.TextRange{Start: p.Off &^ 4095, End: (p.Off + p.Filesz + 4095) &^ 4095}
		}
	}
	if !dynamic || text == nil {
		return nil
	}
	// 共享库也可能带 PT_INTERP。要求它显式声明 SONAME，排除标为 PIE 的可执行程序。
	if interpreter {
		names, err := f.DynString(elf.DT_SONAME)
		if err != nil || len(names) != 1 || names[0] == "" {
			return nil
		}
		flags, err := f.DynValue(elf.DT_FLAGS_1)
		if err != nil {
			return nil
		}
		for _, v := range flags {
			if v&uint64(elf.DF_1_PIE) != 0 {
				return nil
			}
		}
	}
	for _, p := range f.Progs {
		if p.Type == elf.PT_LOAD && p.Flags&elf.PF_W != 0 && p.Filesz != 0 &&
			p.Off < text.End && p.Off+p.Filesz > text.Start {
			return nil
		}
	}
	return text
}

func validName(name string) bool {
	if len(name) >= 4096 || strings.Contains(name, "\\") {
		return false
	}
	for _, part := range strings.Split(name, "/") {
		if part == "" || part == "." || part == ".." || len(part) > 255 {
			return false
		}
	}
	return true
}

func removeChildren(root map[string]linux.File, prefix string) {
	for name := range root {
		if strings.HasPrefix(name, prefix) {
			delete(root, name)
		}
	}
}
