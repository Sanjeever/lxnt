package loader

import (
	"debug/elf"
	"slices"
	"sort"
)

const maxDynamicPages = (64 << 20) / pageSize

func pageEnd(addr uint64) uint64 { return (addr + pageSize - 1) &^ (pageSize - 1) }

func (m *Memory) pageIndex(addr uint64) int {
	return sort.Search(len(m.regions), func(i int) bool { return m.regions[i].base >= addr })
}

// Brk 返回实际堆边界。请求失败时保留原值，同一页内的调整不改变映射。
func (m *Memory) Brk(addr uint64) uint64 {
	if addr < m.heapBase || addr > stackTop-stackSize {
		return m.brk
	}
	from, to := pageEnd(m.brk), pageEnd(addr)
	switch {
	case to > from:
		i := m.pageIndex(from)
		if m.regions[i].base < to || !m.replacePages(i, i, from, to, elf.PF_R|elf.PF_W) {
			return m.brk
		}
	case to < from:
		m.removePages(m.pageIndex(to), m.pageIndex(from))
	}
	m.brk = addr
	return addr
}

func (m *Memory) replacePages(first, end int, from, to uint64, flags elf.ProgFlag) bool {
	count := int((to - from) / pageSize)
	delta := count - (end - first)
	if delta > maxDynamicPages-m.dynamicPages {
		return false
	}
	pages := make([]region, count)
	for i := range pages {
		pages[i] = region{from + uint64(i)*pageSize, flags, make([]byte, pageSize)}
	}
	m.regions = slices.Replace(m.regions, first, end, pages...)
	m.dynamicPages += delta
	return true
}

// MapAnonymous 在静态映像和栈之间分配。固定映射只能替换动态页。
func (m *Memory) MapAnonymous(addr, length uint64, read, write, fixed bool) (uint64, bool) {
	const top = stackTop - stackSize
	if length == 0 || length > maxDynamicPages*pageSize {
		return 0, false
	}
	size := pageEnd(length)
	if fixed {
		if addr%pageSize != 0 || addr < m.heapBase || addr > top-size {
			return 0, false
		}
	} else {
		// 自高地址向下找空闲区间，为堆向上增长保留空间。
		ceiling := uint64(top)
		for i := m.pageIndex(top) - 1; i >= 0 && m.regions[i].base >= m.heapBase; i-- {
			base := m.regions[i].base
			if ceiling-(base+pageSize) >= size {
				break
			}
			ceiling = base
		}
		if ceiling-m.heapBase < size {
			return 0, false
		}
		addr = ceiling - size
	}
	end := addr + size
	if !m.replacePages(m.pageIndex(addr), m.pageIndex(end), addr, end, dataFlags(read, write)) {
		return 0, false
	}
	return addr, true
}

func dataFlags(read, write bool) elf.ProgFlag {
	var flags elf.ProgFlag
	if read {
		flags |= elf.PF_R
	}
	if write {
		flags |= elf.PF_W
	}
	return flags
}

// splitAt 共享原有数据，保留 ELF 首尾页内未映射的字节。
func (m *Memory) splitAt(addr uint64) int {
	i := m.pageIndex(addr)
	if i > 0 {
		r := &m.regions[i-1]
		if offset := addr - r.base; offset < uint64(len(r.data)) {
			tail := region{addr, r.flags, r.data[offset:]}
			r.data = r.data[:offset:offset]
			m.regions = slices.Insert(m.regions, i, tail)
		}
	}
	return i
}

// Protect 按页修改已有映射。遇到整页空洞时保留前面已经生效的权限。
func (m *Memory) Protect(addr, length uint64, read, write bool) bool {
	if addr%pageSize != 0 || addr >= userEnd || length > userEnd-addr {
		return false
	}
	end := pageEnd(addr + length)
	first := m.splitAt(addr)
	last := m.splitAt(end)
	for i := first; i < last; i++ {
		r := &m.regions[i]
		if r.base&^(pageSize-1) > addr {
			return false
		}
		r.flags = dataFlags(read, write)
		addr = pageEnd(r.base + uint64(len(r.data)))
	}
	return addr == end
}

func (m *Memory) Unmap(addr, length uint64) bool {
	const top = stackTop - stackSize
	if length == 0 || addr%pageSize != 0 || addr < m.heapBase || addr >= top || length > top-addr {
		return false
	}
	m.removePages(m.pageIndex(addr), m.pageIndex(pageEnd(addr+length)))
	return true
}

func (m *Memory) removePages(first, end int) {
	m.regions = slices.Delete(m.regions, first, end)
	m.dynamicPages -= end - first
}
