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
		if m.regions[i].base < to || !m.addPages(i, from, to, elf.PF_R|elf.PF_W) {
			return m.brk
		}
	case to < from:
		m.removePages(m.pageIndex(to), m.pageIndex(from))
	}
	m.brk = addr
	return addr
}

func (m *Memory) addPages(index int, from, to uint64, flags elf.ProgFlag) bool {
	count := int((to - from) / pageSize)
	if count > maxDynamicPages-m.dynamicPages {
		return false
	}
	pages := make([]region, count)
	for i := range pages {
		pages[i] = region{from + uint64(i)*pageSize, flags, make([]byte, pageSize)}
	}
	m.regions = slices.Insert(m.regions, index, pages...)
	m.dynamicPages += count
	return true
}

func (m *Memory) removePages(first, end int) {
	m.regions = slices.Delete(m.regions, first, end)
	m.dynamicPages -= end - first
}
