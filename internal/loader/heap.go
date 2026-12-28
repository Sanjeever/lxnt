package loader

import (
	"debug/elf"
	"slices"
	"sort"
)

const maxDynamicPages = (64 << 20) / pageSize
const MaxDynamicMiB = 528

func (m *Memory) dynamicLimit() int {
	if m.pageLimit != 0 {
		return m.pageLimit
	}
	return maxDynamicPages
}

// SetDynamicMiB 仅配置尚未开始执行的地址空间。fork 复制上限，exec 沿用原上限。
func (m *Memory) SetDynamicMiB(limit int) bool {
	if limit < 0 || limit > MaxDynamicMiB || m.dynamicPages != 0 {
		return false
	}
	m.pageLimit = (limit << 20) / pageSize
	return true
}

func (m *Memory) DynamicMiB() int {
	return m.dynamicLimit() * pageSize >> 20
}

// 每个不可访问的预留区间占一个动态页额度。获得访问权限后按实际页数计费。
const maxReservation = 1 << 30

func (r region) end() uint64 {
	if r.reservedEnd != 0 {
		return r.reservedEnd
	}
	return r.base + uint64(len(r.data))
}

// 动态页在首次写入前共用只读零页或导入文件中的完整页。
var zeroPage [pageSize]byte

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
		if i < len(m.regions) && m.regions[i].base < to || !m.replacePages(from, to, elf.PF_R|elf.PF_W, true) {
			return m.brk
		}
	case to < from:
		m.removePages(m.pageIndex(to), m.pageIndex(from))
	}
	m.brk = addr
	return addr
}

// 固定映射和解除映射都可切开预留区间。配额不足时保留原映射。
func (m *Memory) replacePages(from, to uint64, flags elf.ProgFlag, mapData bool) bool {
	// ET_EXEC 的解释器可能位于堆与栈之间。它的段不参与动态页计费或替换。
	if from < m.interpEnd && to > interpreterBase {
		return false
	}
	first, end := m.pageIndex(from), m.pageIndex(to)
	var left, right region
	count := 0
	if first > 0 && m.regions[first-1].reservedEnd > from {
		first--
		left = region{base: m.regions[first].base, reservedEnd: from}
		count++
	}
	if end > first && m.regions[end-1].reservedEnd > to {
		right = region{base: to, reservedEnd: m.regions[end-1].reservedEnd}
		count++
	}
	if mapData {
		count += int((to - from) / pageSize)
	}
	delta := count - (end - first)
	if delta > m.dynamicLimit()-m.dynamicPages {
		return false
	}
	pages := make([]region, 0, count)
	if left.reservedEnd != 0 {
		pages = append(pages, left)
	}
	if mapData {
		for at := from; at < to; at += pageSize {
			pages = append(pages, region{base: at, flags: flags, data: zeroPage[:], copyOnWrite: true})
		}
	}
	if right.reservedEnd != 0 {
		pages = append(pages, right)
	}
	m.regions = slices.Replace(m.regions, first, end, pages...)
	m.dynamicPages += delta
	return true
}

// MapAnonymous 在静态映像和栈之间分配。固定映射只能替换动态页。
func (m *Memory) MapAnonymous(addr, length uint64, read, write, fixed bool) (uint64, bool) {
	return m.mapDynamic(addr, length, dataFlags(read, write), fixed, !fixed && !read && !write)
}

// MapExecutableAnonymous 允许解释器从私有匿名页取指，宿主仍使用普通数据页。
func (m *Memory) MapExecutableAnonymous(addr, length uint64, read, write, fixed bool) (uint64, bool) {
	return m.mapDynamic(addr, length, dataFlags(read, write)|elf.PF_X, fixed, false)
}

func (m *Memory) mapDynamic(addr, length uint64, flags elf.ProgFlag, fixed, reserve bool) (uint64, bool) {
	const top = stackTop - stackSize
	if length == 0 || length > maxReservation || !reserve && length > uint64(m.dynamicLimit())*pageSize {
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
			if ceiling-m.regions[i].end() >= size {
				break
			}
			ceiling = m.regions[i].base
		}
		if ceiling-m.heapBase < size {
			return 0, false
		}
		addr = ceiling - size
	}
	end := addr + size
	if reserve {
		if m.dynamicPages == m.dynamicLimit() {
			return 0, false
		}
		m.regions = slices.Insert(m.regions, m.pageIndex(addr), region{base: addr, reservedEnd: end})
		m.dynamicPages++
	} else if !m.replacePages(addr, end, flags, true) {
		return 0, false
	}
	return addr, true
}

// AttachPage 映射调用方持有的共享页，计入当前地址空间的动态页预算。
func (m *Memory) AttachPage(data []byte) (uint64, bool) {
	if len(data) != pageSize {
		return 0, false
	}
	addr, ok := m.mapDynamic(0, pageSize, elf.PF_R|elf.PF_W, false, false)
	if !ok {
		return 0, false
	}
	r := &m.regions[m.pageIndex(addr)]
	r.data, r.shared, r.segment, r.copyOnWrite = data, true, true, false
	return addr, true
}

// SharedWord 返回共享页内 32 位字的存储标识。调用方仅用于比较，读写仍须检查来宾权限。
func (m *Memory) SharedWord(addr uint64) *byte {
	if addr%4 != 0 {
		return nil
	}
	base := addr &^ (pageSize - 1)
	i := m.pageIndex(base)
	if i == len(m.regions) {
		return nil
	}
	r := &m.regions[i]
	if r.base != base || !r.shared || r.flags&elf.PF_R == 0 {
		return nil
	}
	return &r.data[addr-base]
}

func (m *Memory) HasPage(data []byte) bool {
	if len(data) != pageSize {
		return false
	}
	for i := range m.regions {
		r := &m.regions[i]
		if r.segment && &r.data[0] == &data[0] {
			return true
		}
	}
	return false
}

func (m *Memory) DetachPage(addr uint64) bool {
	i := m.pageIndex(addr)
	if i == len(m.regions) || m.regions[i].base != addr || !m.regions[i].segment {
		return false
	}
	m.removePages(i, i+1)
	return true
}

// 每个共享页独立分配，fork 后共享数据，权限和映射仍归各自的地址空间。
func (m *Memory) MapSharedAnonymous(addr, length uint64, read, write, fixed bool) (uint64, bool) {
	base, ok := m.mapDynamic(addr, length, dataFlags(read, write), fixed, false)
	if !ok {
		return 0, false
	}
	first := m.pageIndex(base)
	for i := first; i < first+int(pageEnd(length)/pageSize); i++ {
		r := &m.regions[i]
		r.data = make([]byte, pageSize)
		r.copyOnWrite = false
		r.shared = true
	}
	return base, true
}

// MapSharedFile 使用来宾文件的整页存储。调用方在最后一个映射消失前保持该存储和节点有效。
func (m *Memory) MapSharedFile(node uint16, data []byte, read, write bool) (uint64, bool) {
	if node == 0 || len(data)%pageSize != 0 {
		return 0, false
	}
	base, ok := m.mapDynamic(0, uint64(len(data)), dataFlags(read, write), false, false)
	if !ok {
		return 0, false
	}
	first := m.pageIndex(base)
	for offset := 0; offset < len(data); offset += pageSize {
		r := &m.regions[first+offset/pageSize]
		r.data = data[offset : offset+pageSize : offset+pageSize]
		r.shared, r.copyOnWrite, r.fileNode = true, false, node
	}
	return base, true
}

func (m *Memory) HasSharedFile(node uint16) bool {
	for i := range m.regions {
		if m.regions[i].fileNode == node {
			return true
		}
	}
	return false
}

// MapFile 要求 data 是不可变快照。文件末页补零，完全越过 EOF 的页保留地址但不可访问。
func (m *Memory) MapFile(addr, length uint64, read, write, execute, fixed bool, data []byte) (uint64, bool) {
	flags := dataFlags(read, write)
	if execute {
		flags |= elf.PF_X
	}
	base, ok := m.mapDynamic(addr, length, flags, fixed, false)
	if !ok {
		return 0, false
	}
	first := m.pageIndex(base)
	for i := first; i < first+int(pageEnd(length)/pageSize); i++ {
		r := &m.regions[i]
		if len(data) == 0 {
			r.pastEOF = true
			r.flags = 0
			continue
		}
		if len(data) >= pageSize {
			r.data = data[:pageSize:pageSize]
			data = data[pageSize:]
		} else {
			r.data = make([]byte, pageSize)
			r.copyOnWrite = false
			copy(r.data, data)
			data = nil
		}
	}
	return base, true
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
			tail := region{base: addr, flags: r.flags, data: r.data[offset:]}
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
	m.splitAt(end)
	if first > 0 && m.regions[first-1].reservedEnd > addr {
		first--
	}
	for i := first; addr < end && i < len(m.regions); i++ {
		r := &m.regions[i]
		if r.base&^(pageSize-1) > addr {
			return false
		}
		if r.reservedEnd != 0 {
			stop := min(end, r.reservedEnd)
			if read || write {
				if !m.replacePages(addr, stop, dataFlags(read, write), true) {
					return false
				}
				i = m.pageIndex(stop) - 1
			}
			addr = stop
			continue
		}
		if !r.pastEOF {
			r.flags = dataFlags(read, write)
		}
		addr = pageEnd(r.base + uint64(len(r.data)))
	}
	return addr == end
}

func (m *Memory) Unmap(addr, length uint64) bool {
	const top = stackTop - stackSize
	if length == 0 || addr%pageSize != 0 || addr < m.heapBase || addr >= top || length > top-addr {
		return false
	}
	return m.replacePages(addr, pageEnd(addr+length), 0, false)
}

func (m *Memory) removePages(first, end int) {
	m.regions = slices.Delete(m.regions, first, end)
	m.dynamicPages -= end - first
}
