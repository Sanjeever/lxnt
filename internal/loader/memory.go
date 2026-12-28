package loader

import (
	"crypto/rand"
	"debug/elf"
	"encoding/binary"
	"fmt"
	"slices"
	"sort"
	"strings"
)

const (
	stackTop  = userEnd - pageSize
	stackSize = 1 << 20
)

type Memory struct {
	StackPointer  uint64
	regions       []region
	recent        [64]int // 页号对应的候选区域下标，映射变化后可能失效
	heapBase, brk uint64
	interpEnd     uint64 // 位于堆基址上方的解释器保留区间末端，零表示没有该区间
	dynamicPages  int
	pageLimit     int // 此地址空间的动态页上限，零沿用默认预算
}

type region struct {
	reservedEnd uint64       // 私有匿名 PROT_NONE 区间的排他上界，尚无可访问页
	base        uint64       // 区域起始来宾地址
	flags       elf.ProgFlag // 当前地址空间内的读写执行权限
	data        []byte       // 区域对应的存储
	pastEOF     bool         // 整页超出映射文件末尾，访问时触发故障
	copyOnWrite bool         // 首次写入时脱离零页或不可变快照
	shared      bool         // fork 后仍共享可写数据的 MAP_SHARED 区域
	segment     bool         // 显式附加的单页共享段，不能误拆除同地址的替换映射
	fileNode    uint16       // 临时文件共享页所属的来宾节点，零表示无关联
}

func (img *Image) Map(argv ...string) (*Memory, error) {
	return img.MapEnv(argv, nil)
}

// MapEnv 将两组字符串复制到新栈，指针表分别以空指针结束。
func (img *Image) MapEnv(argv, envp []string) (*Memory, error) {
	const randomSize = 16
	aux := [...]uint64{
		6, pageSize, // AT_PAGESZ
		3, img.phdr, // AT_PHDR
		4, uint64(binary.Size(elf.Prog64{})), // AT_PHENT
		5, img.phnum, // AT_PHNUM
		7, img.interpBase, // AT_BASE
		9, img.Entry, // AT_ENTRY
		25, stackTop - randomSize, // AT_RANDOM
		0, 0, // AT_NULL
	}
	// argc、argv 终止项和 envp 终止项各占一个字。
	if len(argv) == 0 || len(argv)+len(envp) > stackSize/8-3-len(aux) {
		return nil, fmt.Errorf("invalid argument or environment count")
	}
	headerSize := (len(argv) + len(envp) + 3 + len(aux)) * 8
	stringsAt := stackSize - randomSize
	vectors := [2][]string{argv, envp}
	for _, vector := range vectors {
		for _, arg := range vector {
			if len(arg) >= stringsAt-headerSize {
				return nil, fmt.Errorf("arguments and environment exceed initial stack")
			}
			if strings.IndexByte(arg, 0) >= 0 {
				return nil, fmt.Errorf("embedded NUL in argument or environment")
			}
			stringsAt -= len(arg) + 1
		}
	}
	last := img.segments[len(img.segments)-1]
	if last.Vaddr+last.Memsz > stackTop-stackSize {
		return nil, fmt.Errorf("PT_LOAD conflicts with reserved stack range")
	}
	m := &Memory{heapBase: img.heapBase, brk: img.heapBase}
	if img.interpBase != 0 && last.Vaddr+last.Memsz > m.heapBase {
		m.interpEnd = pageEnd(last.Vaddr + last.Memsz)
	}
	for _, s := range img.segments {
		data := make([]byte, s.Memsz)
		copy(data, s.data)
		m.regions = append(m.regions, region{base: s.Vaddr, flags: s.Flags, data: data})
	}
	stack := make([]byte, stackSize)
	if _, err := rand.Read(stack[stackSize-randomSize:]); err != nil {
		return nil, fmt.Errorf("initialize AT_RANDOM: %w", err)
	}
	sp := (stringsAt - headerSize) &^ 15
	binary.LittleEndian.PutUint64(stack[sp:], uint64(len(argv)))
	at := sp + 8
	for _, vector := range vectors {
		for _, arg := range vector {
			binary.LittleEndian.PutUint64(stack[at:], stackTop-stackSize+uint64(stringsAt))
			stringsAt += copy(stack[stringsAt:], arg) + 1
			at += 8
		}
		at += 8
	}
	for i, word := range aux {
		binary.LittleEndian.PutUint64(stack[at+8*i:], word)
	}
	m.StackPointer = stackTop - stackSize + uint64(sp)
	m.regions = append(m.regions, region{base: stackTop - stackSize, flags: elf.PF_R | elf.PF_W, data: stack})
	return m, nil
}

func (m *Memory) Fork() *Memory {
	child := *m
	child.regions = slices.Clone(m.regions)
	for i := range child.regions {
		if !m.regions[i].copyOnWrite && !m.regions[i].shared {
			child.regions[i].data = slices.Clone(m.regions[i].data)
		}
	}
	return &child
}

func (m *Memory) Read(addr uint64, dst []byte) error {
	if data := m.contiguous(addr, len(dst), elf.PF_R); data != nil {
		copy(dst, data)
		return nil
	}
	_, err := m.transfer(addr, dst, elf.PF_R)
	return err
}

func (m *Memory) Write(addr uint64, src []byte) error {
	if data := m.contiguous(addr, len(src), elf.PF_W); data != nil {
		copy(data, src)
		return nil
	}
	_, err := m.transfer(addr, src, elf.PF_W)
	return err
}

// Fetch 返回连续可执行的前缀，允许解码器在段末读取短指令。
func (m *Memory) Fetch(addr uint64, dst []byte) (int, error) {
	if data := m.contiguous(addr, len(dst), elf.PF_X); data != nil {
		// x86-64 解释器每次请求 15 字节，固定长度的复制可以内联。
		if len(dst) == 15 {
			copy(dst, data[:15])
		} else {
			copy(dst, data)
		}
		return len(dst), nil
	}
	return m.transfer(addr, dst, elf.PF_X)
}

func (m *Memory) WritablePrefix(addr uint64, size int) int {
	if m.contiguous(addr, size, elf.PF_W) != nil {
		return size
	}
	_, n := m.span(addr, size, elf.PF_W)
	return n
}

// 每次都检查当前映射的权限和边界。跨区间访问和写时复制交给 transfer。
func (m *Memory) contiguous(addr uint64, size int, access elf.ProgFlag) []byte {
	i := m.recent[(addr/pageSize)%uint64(len(m.recent))]
	if i >= len(m.regions) {
		return nil
	}
	r := &m.regions[i]
	off := addr - r.base
	if r.flags&access == 0 || access == elf.PF_W && r.copyOnWrite ||
		off >= uint64(len(r.data)) || uint64(size) > uint64(len(r.data))-off {
		return nil
	}
	return r.data[off : off+uint64(size)]
}

func (m *Memory) span(addr uint64, size int, access elf.ProgFlag) (int, int) {
	first := sort.Search(len(m.regions), func(i int) bool {
		r := &m.regions[i]
		return r.end() > addr
	})
	m.recent[(addr/pageSize)%uint64(len(m.recent))] = first
	n := 0
	for i := first; n < size; i++ {
		at := addr + uint64(n)
		if i == len(m.regions) || m.regions[i].base > at || m.regions[i].flags&access == 0 {
			break
		}
		r := &m.regions[i]
		n += min(size-n, len(r.data)-int(at-r.base))
	}
	return first, n
}

func (m *Memory) transfer(addr uint64, buf []byte, access elf.ProgFlag) (int, error) {
	first, n := m.span(addr, len(buf), access)
	var fault error
	if n < len(buf) {
		fault = fmt.Errorf("guest %s fault at %#x", access, addr+uint64(n))
		if access != elf.PF_X {
			return 0, fault
		}
	}
	for i, done := first, 0; done < n; i++ {
		r := &m.regions[i]
		// span 已检查整个写入范围，跨页失败不会修改任何一页。
		if access == elf.PF_W && r.copyOnWrite {
			r.data = slices.Clone(r.data)
			r.copyOnWrite = false
		}
		data := r.data[addr+uint64(done)-r.base:]
		if access == elf.PF_W {
			done += copy(data, buf[done:n])
		} else {
			done += copy(buf[done:n], data)
		}
	}
	return n, fault
}
