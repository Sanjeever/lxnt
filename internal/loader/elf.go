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
	maxGuestELF = 56 << 20
	maxLoadSize = 64 << 20
	userEnd     = 1 << 47
	pageSize    = 4096
)

type Image struct {
	Entry       uint64
	Start       uint64
	interpBase  uint64
	loadSize    uint64
	heapBase    uint64 // 主程序最后一个加载段之后的页边界，与解释器位置无关
	phdr, phnum uint64
	segments    []segment
}

type segment struct {
	elf.ProgHeader
	data []byte
}

// Read 接受静态程序和能自行重定位的独立 ET_DYN 映像。
func Read(r io.Reader) (*Image, error) {
	return readImage(r, 0)
}

const (
	programBase     = 0x555500000000
	interpreterBase = 0x400000000000
)

// Load 的解释器由调用方显式提供，绝不按 PT_INTERP 打开宿主路径。
func Load(r, interpreter io.Reader) (*Image, error) {
	if interpreter == nil {
		return Read(r)
	}
	program, err := readImage(r, programBase)
	if err != nil {
		return nil, err
	}
	return program.withInterpreter(interpreter)
}

// LoadGuest 借用来宾只读快照，避免再次复制整个可执行文件。PT_INTERP 仍从来宾文件表解析。
func LoadGuest(data []byte, resolve func(string) ([]byte, error)) (*Image, error) {
	if len(data) > maxGuestELF {
		return nil, fmt.Errorf("guest ELF exceeds %d bytes", maxGuestELF)
	}
	return parseImage(data, 0, resolve)
}

func (program *Image) withInterpreter(interpreter io.Reader) (*Image, error) {
	ld, err := readImage(interpreter, interpreterBase)
	if err != nil {
		return nil, fmt.Errorf("interpreter: %w", err)
	}
	if program.loadSize+ld.loadSize > maxLoadSize {
		return nil, fmt.Errorf("combined images exceed %d bytes", maxLoadSize)
	}
	// 固定地址主程序可位于解释器下方。内存查找要求区域按地址递增且互不重叠。
	switch {
	case ld.heapBase <= program.segments[0].Vaddr:
		program.segments = append(ld.segments, program.segments...)
	case program.heapBase <= ld.segments[0].Vaddr:
		program.segments = append(program.segments, ld.segments...)
	default:
		return nil, fmt.Errorf("interpreter overlaps program address range")
	}
	program.Start = ld.Entry
	program.interpBase = interpreterBase
	return program, nil
}

func readImage(r io.Reader, bias uint64) (*Image, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxFileSize+1))
	if err != nil {
		return nil, fmt.Errorf("read ELF: %w", err)
	}
	if len(data) > maxFileSize {
		return nil, fmt.Errorf("ELF exceeds %d bytes", maxFileSize)
	}
	return parseImage(data, bias, nil)
}

func parseImage(data []byte, bias uint64, resolve func(string) ([]byte, error)) (*Image, error) {
	f, err := elf.NewFile(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("parse ELF: %w", err)
	}
	if f.Class != elf.ELFCLASS64 || f.Data != elf.ELFDATA2LSB || f.Machine != elf.EM_X86_64 {
		return nil, fmt.Errorf("unsupported ELF target: %s %s %s", f.Class, f.Data, f.Machine)
	}
	guestInterp := false
	if resolve != nil {
		for _, p := range f.Progs {
			if p.Type == elf.PT_INTERP {
				guestInterp = true
				break
			}
		}
	}
	if bias == 0 && f.Type == elf.ET_DYN {
		bias = interpreterBase
		if guestInterp {
			bias = programBase
		}
	}
	if bias == 0 && f.Type != elf.ET_EXEC {
		return nil, fmt.Errorf("unsupported ELF type %s", f.Type)
	}
	if bias != 0 && f.Type != elf.ET_DYN {
		return nil, fmt.Errorf("expected ET_DYN, got %s", f.Type)
	}
	if f.Entry >= userEnd-bias {
		return nil, fmt.Errorf("entry %#x outside guest address space", f.Entry)
	}

	// debug/elf.FileHeader 未公开 e_phoff 和 e_phentsize。
	var h elf.Header64
	if _, err := binary.Decode(data, f.ByteOrder, &h); err != nil {
		return nil, fmt.Errorf("decode ELF header: %w", err)
	}
	if int(h.Phentsize) != binary.Size(elf.Prog64{}) {
		return nil, fmt.Errorf("unsupported program header size %d", h.Phentsize)
	}
	img := &Image{Entry: f.Entry + bias, Start: f.Entry + bias, phnum: uint64(h.Phnum)}
	tableSize := img.phnum * uint64(h.Phentsize)
	var mappedHeaders bool
	var end uint64
	var interp string
	var executable bool
	for i, p := range f.Progs {
		switch p.Type {
		case elf.PT_INTERP:
			if interp != "" || bias != programBase && !guestInterp {
				return nil, fmt.Errorf("unexpected PT_INTERP")
			}
			if p.Filesz < 2 || p.Filesz > 4096 || p.Off > uint64(len(data)) || p.Filesz > uint64(len(data))-p.Off {
				return nil, fmt.Errorf("invalid PT_INTERP bounds")
			}
			name := data[p.Off : p.Off+p.Filesz]
			if bytes.IndexByte(name, 0) != len(name)-1 {
				return nil, fmt.Errorf("invalid PT_INTERP path")
			}
			interp = string(name[:len(name)-1])
			continue
		case elf.PT_DYNAMIC:
			if bias == 0 && !guestInterp {
				return nil, fmt.Errorf("unsupported dynamic ELF: %s", p.Type)
			}
			continue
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
		if p.Vaddr >= userEnd-bias || p.Memsz > userEnd-bias-p.Vaddr {
			return nil, fmt.Errorf("PT_LOAD %d: outside guest address space", i)
		}
		p.Vaddr += bias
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
		end = p.Vaddr + p.Memsz
		if !mappedHeaders && p.Flags&elf.PF_R != 0 && p.Off <= h.Phoff && tableSize <= p.Filesz && h.Phoff-p.Off <= p.Filesz-tableSize {
			img.phdr = p.Vaddr + (h.Phoff - p.Off)
			mappedHeaders = true
		}
		if p.Flags&elf.PF_X != 0 && p.Vaddr <= img.Entry && img.Entry < end {
			executable = true
		}
		// musl 会复用可写段的末页空隙。无 BSS 时保留同页文件内容至 EOF。
		fileEnd := p.Off + p.Filesz
		if p.Flags&elf.PF_W != 0 {
			end = pageEnd(end)
			if p.Memsz == p.Filesz {
				fileEnd = min(pageEnd(fileEnd), size)
			}
		}
		mapped := p.ProgHeader
		mapped.Memsz = end - p.Vaddr
		if mapped.Memsz > maxLoadSize-img.loadSize {
			return nil, fmt.Errorf("loadable segments exceed %d bytes", maxLoadSize)
		}
		img.loadSize += mapped.Memsz
		img.segments = append(img.segments, segment{mapped, data[p.Off:fileEnd]})
	}
	if bias == programBase && interp == "" {
		return nil, fmt.Errorf("missing PT_INTERP")
	}
	if !executable {
		return nil, fmt.Errorf("entry %#x outside executable memory", f.Entry)
	}
	if !mappedHeaders {
		return nil, fmt.Errorf("program headers outside readable file-backed segments")
	}
	img.heapBase = pageEnd(end)
	if resolve != nil && interp != "" {
		data, err := resolve(interp)
		if err != nil {
			return nil, fmt.Errorf("interpreter %q: %w", interp, err)
		}
		return img.withInterpreter(bytes.NewReader(data))
	}
	return img, nil
}
