package loader

import (
	"debug/elf"
	"encoding/binary"
	"fmt"
	"sort"
	"strings"
)

const (
	stackTop  = userEnd - pageSize
	stackSize = 1 << 20
)

type Memory struct {
	StackPointer uint64
	regions      []region
}

type region struct {
	base  uint64
	flags elf.ProgFlag
	data  []byte
}

// Map 按段的实际字节范围授权。栈上放置 argv[0]、空环境和 AT_NULL。
func (img *Image) Map(name string) (*Memory, error) {
	const headerSize = 6 * 8
	if len(name) >= stackSize-headerSize || strings.IndexByte(name, 0) >= 0 {
		return nil, fmt.Errorf("invalid initial argv[0]")
	}
	last := img.segments[len(img.segments)-1]
	if last.Vaddr+last.Memsz > stackTop-stackSize {
		return nil, fmt.Errorf("PT_LOAD conflicts with reserved stack range")
	}
	m := &Memory{}
	for _, s := range img.segments {
		data := make([]byte, s.Memsz)
		copy(data, s.data)
		m.regions = append(m.regions, region{s.Vaddr, s.Flags, data})
	}
	stack := make([]byte, stackSize)
	arg := stackSize - len(name) - 1
	copy(stack[arg:], name)
	sp := (arg - headerSize) &^ 15
	// 其余四个零值依次终止 argv、envp 和辅助向量（类型、值）。
	binary.LittleEndian.PutUint64(stack[sp:], 1)
	binary.LittleEndian.PutUint64(stack[sp+8:], stackTop-stackSize+uint64(arg))
	m.StackPointer = stackTop - stackSize + uint64(sp)
	m.regions = append(m.regions, region{stackTop - stackSize, elf.PF_R | elf.PF_W, stack})
	return m, nil
}

func (m *Memory) Read(addr uint64, dst []byte) error {
	_, err := m.transfer(addr, dst, elf.PF_R)
	return err
}

func (m *Memory) Write(addr uint64, src []byte) error {
	_, err := m.transfer(addr, src, elf.PF_W)
	return err
}

// Fetch 返回连续可执行的前缀，允许解码器在段末读取短指令。
func (m *Memory) Fetch(addr uint64, dst []byte) (int, error) {
	return m.transfer(addr, dst, elf.PF_X)
}

func (m *Memory) transfer(addr uint64, buf []byte, access elf.ProgFlag) (int, error) {
	first := sort.Search(len(m.regions), func(i int) bool {
		r := &m.regions[i]
		return r.base+uint64(len(r.data)) > addr
	})
	// 先验证完整范围，避免跨段写入在中途失败。
	n := 0
	var fault error
	for i := first; n < len(buf); i++ {
		at := addr + uint64(n)
		if i == len(m.regions) || m.regions[i].base > at || m.regions[i].flags&access == 0 {
			fault = fmt.Errorf("guest %s fault at %#x", access, at)
			if access != elf.PF_X {
				return 0, fault
			}
			break
		}
		r := &m.regions[i]
		n += min(len(buf)-n, len(r.data)-int(at-r.base))
	}
	for i, done := first, 0; done < n; i++ {
		r := &m.regions[i]
		data := r.data[addr+uint64(done)-r.base:]
		if access == elf.PF_W {
			done += copy(data, buf[done:n])
		} else {
			done += copy(buf[done:n], data)
		}
	}
	return n, fault
}
