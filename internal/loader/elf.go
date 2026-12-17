package loader

import (
	"bytes"
	"debug/elf"
	"encoding/binary"
	"fmt"
	"io"
)

const (
	maxFileSize = 16 << 20
	maxLoadSize = 64 << 20
	userEnd     = 1 << 47
	pageSize    = 4096
)

type Image struct {
	Entry       uint64
	phdr, phnum uint64
	segments    []segment
}

type segment struct {
	elf.ProgHeader
	data []byte
}

// Read 在分配来宾内存前验证整个静态映像。
func Read(r io.Reader) (*Image, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxFileSize+1))
	if err != nil {
		return nil, fmt.Errorf("read ELF: %w", err)
	}
	if len(data) > maxFileSize {
		return nil, fmt.Errorf("ELF exceeds %d bytes", maxFileSize)
	}
	f, err := elf.NewFile(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("parse ELF: %w", err)
	}
	if f.Class != elf.ELFCLASS64 || f.Data != elf.ELFDATA2LSB || f.Machine != elf.EM_X86_64 {
		return nil, fmt.Errorf("unsupported ELF target: %s %s %s", f.Class, f.Data, f.Machine)
	}
	if f.Type != elf.ET_EXEC {
		return nil, fmt.Errorf("unsupported ELF type %s: expected static ET_EXEC", f.Type)
	}

	// debug/elf.FileHeader 未公开 e_phoff 和 e_phentsize。
	var h elf.Header64
	if _, err := binary.Decode(data, f.ByteOrder, &h); err != nil {
		return nil, fmt.Errorf("decode ELF header: %w", err)
	}
	if int(h.Phentsize) != binary.Size(elf.Prog64{}) {
		return nil, fmt.Errorf("unsupported program header size %d", h.Phentsize)
	}
	img := &Image{Entry: f.Entry, phnum: uint64(h.Phnum)}
	tableSize := img.phnum * uint64(h.Phentsize)
	var mappedHeaders bool
	var end, total uint64
	var executable bool
	for i, p := range f.Progs {
		switch p.Type {
		case elf.PT_INTERP, elf.PT_DYNAMIC:
			return nil, fmt.Errorf("unsupported dynamic ELF: %s", p.Type)
		case elf.PT_GNU_STACK:
			if p.Flags&elf.PF_X != 0 {
				return nil, fmt.Errorf("unsupported executable stack")
			}
			continue
		case elf.PT_LOAD:
		default:
			continue
		}
		if p.Filesz > p.Memsz {
			return nil, fmt.Errorf("PT_LOAD %d: file size exceeds memory size", i)
		}
		size := uint64(len(data))
		if p.Off > size || p.Filesz > size-p.Off {
			return nil, fmt.Errorf("PT_LOAD %d: outside file", i)
		}
		if p.Vaddr >= userEnd || p.Memsz > userEnd-p.Vaddr {
			return nil, fmt.Errorf("PT_LOAD %d: outside guest address space", i)
		}
		if a := p.Align; a > 1 && (a&(a-1) != 0 || p.Vaddr%a != p.Off%a) {
			return nil, fmt.Errorf("PT_LOAD %d: invalid alignment %#x", i, a)
		}
		if p.Vaddr%pageSize != p.Off%pageSize {
			return nil, fmt.Errorf("PT_LOAD %d: mismatched page offsets", i)
		}
		if p.Memsz == 0 {
			continue
		}
		if p.Vaddr < end {
			return nil, fmt.Errorf("PT_LOAD %d: overlapping or unordered segments", i)
		}
		if p.Memsz > maxLoadSize-total {
			return nil, fmt.Errorf("loadable segments exceed %d bytes", maxLoadSize)
		}
		total += p.Memsz
		end = p.Vaddr + p.Memsz
		if !mappedHeaders && p.Flags&elf.PF_R != 0 && p.Off <= h.Phoff && tableSize <= p.Filesz && h.Phoff-p.Off <= p.Filesz-tableSize {
			img.phdr = p.Vaddr + (h.Phoff - p.Off)
			mappedHeaders = true
		}
		if p.Flags&elf.PF_X != 0 && p.Vaddr <= f.Entry && f.Entry < end {
			executable = true
		}
		img.segments = append(img.segments, segment{p.ProgHeader, data[p.Off : p.Off+p.Filesz]})
	}
	if !executable {
		return nil, fmt.Errorf("entry %#x outside executable memory", f.Entry)
	}
	if !mappedHeaders {
		return nil, fmt.Errorf("program headers outside readable file-backed segments")
	}
	return img, nil
}
