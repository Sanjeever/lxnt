package loader

import (
	"bytes"
	"testing"
)

func TestDynamicMemoryBudget(t *testing.T) {
	m := &Memory{heapBase: pageSize, brk: pageSize}
	if m.DynamicMiB() != 64 || m.SetDynamicMiB(-1) || m.SetDynamicMiB(273) {
		t.Fatal("initial budget")
	}
	if _, ok := m.MapAnonymous(0, 128<<20, true, true, false); ok {
		t.Fatal("exceeded default budget")
	}
	if !m.SetDynamicMiB(224) {
		t.Fatal("set budget")
	}
	base, ok := m.MapAnonymous(0, 128<<20, true, true, false)
	if !ok || m.SetDynamicMiB(64) {
		t.Fatal("large mapping or live budget change")
	}
	child := m.Fork()
	if child.DynamicMiB() != 224 || !child.Unmap(base, 128<<20) || m.dynamicPages != 128<<20/pageSize {
		t.Fatal("fork isolation")
	}
	if _, ok := m.MapAnonymous(0, 96<<20, true, true, false); !ok {
		t.Fatal("exact limit")
	}
	if _, ok := m.MapAnonymous(0, 1, true, true, false); ok || m.Brk(2*pageSize) != pageSize {
		t.Fatal("allocation beyond budget")
	}
	large := &Memory{heapBase: pageSize, brk: pageSize}
	if !large.SetDynamicMiB(272) {
		t.Fatal("maximum dynamic budget")
	}
	if _, ok := large.MapAnonymous(0, 272<<20, true, true, false); !ok || large.Brk(2*pageSize) != pageSize {
		t.Fatal("maximum budget must also bound heap growth")
	}
	small := &Memory{}
	if !small.SetDynamicMiB(2) {
		t.Fatal("small budget")
	}
	if _, ok := small.MapFile(0, 1<<20, true, false, false, false, []byte{1}); !ok {
		t.Fatal("file mapping")
	}
	if _, ok := small.MapSharedAnonymous(0, 1<<20, true, true, false); !ok {
		t.Fatal("shared mapping")
	}
	if _, ok := small.MapSharedAnonymous(0, 1, true, true, false); ok {
		t.Fatal("shared mapping beyond budget")
	}
}

func TestPrivateReservation(t *testing.T) {
	m := &Memory{heapBase: pageSize, brk: pageSize}
	const size = 512 << 20
	if _, ok := m.MapAnonymous(0, maxReservation+1, false, false, false); ok {
		t.Fatal("oversized reservation")
	}
	base, ok := m.MapAnonymous(0, size, false, false, false)
	if !ok || len(m.regions) != 1 || m.Read(base, make([]byte, 1)) == nil || m.Write(base+size-1, []byte{1}) == nil {
		t.Fatal("expected an inaccessible sparse reservation")
	}
	if _, ok := m.MapSharedAnonymous(0, size, false, false, false); ok {
		t.Fatal("oversized shared memory")
	}
	if _, ok := m.MapFile(0, size, false, false, false, false, nil); ok {
		t.Fatal("oversized file mapping")
	}
	if addr, ok := m.MapAnonymous(0, pageSize, true, true, false); !ok || addr+pageSize != base {
		t.Fatal("overlapping allocation")
	}
	mid := base + size/2
	if m.Protect(base, size, true, true) || m.Write(base, []byte{1}) == nil {
		t.Fatal("protection bypassed budget")
	}
	if _, ok := m.MapAnonymous(mid, maxDynamicPages*pageSize, true, true, true); ok ||
		m.Write(mid, []byte{1}) == nil || m.dynamicPages != 2 {
		t.Fatal("fixed mapping bypassed budget or damaged reservation")
	}
	if !m.Protect(mid, pageSize, true, true) || m.Write(mid, []byte{3}) != nil || m.Write(mid-1, []byte{4}) == nil || m.Write(mid+pageSize, []byte{4}) == nil {
		t.Fatal("partial activation")
	}
	child := m.Fork()
	if !child.Unmap(base+pageSize, pageSize) || child.Protect(base+pageSize, pageSize, true, true) || !m.Protect(base+pageSize, pageSize, true, true) {
		t.Fatal("fork or unmap changed parent reservation")
	}
	if addr, ok := child.MapAnonymous(mid+2*pageSize, pageSize, true, true, true); !ok || addr != mid+2*pageSize || child.Write(addr, []byte{1}) != nil || m.Write(addr, []byte{1}) == nil {
		t.Fatal("fixed replacement")
	}
	if !child.Protect(mid+pageSize, pageSize, true, true) || !child.Protect(base+size-pageSize, pageSize, true, true) {
		t.Fatal("lost either side of replacement")
	}
	if !m.Unmap(base, size) || m.dynamicPages != 1 || len(m.regions) != 1 {
		t.Fatal("unmap leaked reservation")
	}
}

func TestDemandZeroPages(t *testing.T) {
	m := &Memory{heapBase: pageSize}
	base, ok := m.MapAnonymous(pageSize, 3*pageSize, true, true, true)
	if !ok || m.dynamicPages != 3 {
		t.Fatal("map three pages")
	}
	buf := bytes.Repeat([]byte{0xff}, pageSize+2)
	if m.Read(base+pageSize-1, buf) != nil || !bytes.Equal(buf, make([]byte, len(buf))) {
		t.Fatal("nonzero anonymous data across pages")
	}
	if !m.Protect(base+pageSize, pageSize, true, false) || m.Write(base+pageSize-1, []byte{1, 2}) == nil {
		t.Fatal("write through read-only page")
	}
	for _, r := range m.regions {
		if !r.copyOnWrite || &r.data[0] != &zeroPage[0] {
			t.Fatal("read or rejected write allocated page storage")
		}
	}
	child := m.Fork()
	if !child.Protect(base+pageSize, pageSize, true, true) || child.Write(base+pageSize-1, []byte{3, 4}) != nil {
		t.Fatal("child write across two pages")
	}
	if !child.regions[2].copyOnWrite || child.Read(base+pageSize-1, buf[:2]) != nil || !bytes.Equal(buf[:2], []byte{3, 4}) {
		t.Fatal("unexpected child page contents or allocation")
	}
	if m.Read(base+pageSize-1, buf[:2]) != nil || !bytes.Equal(buf[:2], []byte{0, 0}) {
		t.Fatal("child changed parent")
	}
	if _, ok := child.MapAnonymous(base, pageSize, true, true, true); !ok ||
		child.Read(base+pageSize-1, buf[:2]) != nil || !bytes.Equal(buf[:2], []byte{0, 4}) {
		t.Fatal("fixed replacement did not reset just the first page")
	}
}

func TestSharedAnonymousFork(t *testing.T) {
	parent := &Memory{heapBase: pageSize}
	base, ok := parent.MapSharedAnonymous(0, 1280, true, true, false)
	if !ok || parent.dynamicPages != 1 {
		t.Fatal("map shared page")
	}
	child := parent.Fork()
	var b [1]byte
	if child.Write(base, []byte{42}) != nil || parent.Read(base, b[:]) != nil || b[0] != 42 {
		t.Fatal("first child write not shared")
	}
	if !child.Protect(base, pageSize, true, false) || child.Write(base, []byte{1}) == nil ||
		parent.Write(base, []byte{17}) != nil || child.Read(base, b[:]) != nil || b[0] != 17 {
		t.Fatal("protection must be local and data shared")
	}
	if !child.Unmap(base, pageSize) || child.dynamicPages != 0 || parent.dynamicPages != 1 ||
		parent.Read(base, b[:]) != nil || b[0] != 17 {
		t.Fatal("child unmap changed parent")
	}
	if _, ok := child.MapSharedAnonymous(base, 1280, true, true, true); !ok ||
		child.Read(base, b[:]) != nil || b[0] != 0 || parent.Read(base, b[:]) != nil || b[0] != 17 {
		t.Fatal("independent mappings aliased")
	}
}

func TestSharedWordIdentity(t *testing.T) {
	m := new(Memory)
	data := make([]byte, 2*pageSize)
	base, ok := m.MapSharedFile(1, data, true, true)
	alias, mapped := m.MapSharedFile(1, data[pageSize:], true, false)
	if !ok || !mapped {
		t.Fatal("map shared file")
	}
	word := m.SharedWord(base + pageSize)
	if word == nil || m.SharedWord(alias) != word || m.SharedWord(base) == word ||
		m.SharedWord(alias+1) != nil || m.SharedWord(^uint64(3)) != nil {
		t.Fatal("shared word alias, offset or alignment")
	}
	if !m.Protect(alias, pageSize, false, false) || m.SharedWord(alias) != nil || m.SharedWord(base+pageSize) != word {
		t.Fatal("protection did not exclude inaccessible alias")
	}
	if _, ok := m.MapAnonymous(base, 2*pageSize, true, true, true); !ok || m.SharedWord(base+pageSize) != nil {
		t.Fatal("private replacement retained shared identity")
	}
}

func TestPrivateFilePages(t *testing.T) {
	img, err := Read(bytes.NewReader(fixture(t, nil)))
	if err != nil {
		t.Fatal(err)
	}
	m, err := img.Map("file")
	if err != nil {
		t.Fatal(err)
	}
	src := []byte{0x90, 0xc3}
	addr, ok := m.MapFile(0, 2*pageSize, true, false, true, false, src)
	var buf [3]byte
	if !ok || m.dynamicPages != 2 || m.Write(addr, src) == nil {
		t.Fatal("executable mapping")
	}
	if n, err := m.Fetch(addr, buf[:]); err != nil || n != 3 || buf != [3]byte{0x90, 0xc3, 0} {
		t.Fatalf("fetch %x: %d %v", buf, n, err)
	}
	if !m.Protect(addr, 2*pageSize, true, true) || m.Read(addr+pageSize, buf[:]) == nil ||
		m.Write(addr+pageSize, src) == nil || m.Write(addr, []byte{42}) != nil || src[0] != 0x90 {
		t.Fatal("private write or access past EOF")
	}
	if got, ok := m.MapFile(addr+pageSize, 1, true, false, false, true, src); !ok ||
		got != addr+pageSize || m.dynamicPages != 2 || m.Read(got, buf[:]) != nil || buf[1] != 0xc3 {
		t.Fatal("fixed replacement lost file data")
	}
	if n, _ := m.Fetch(addr+pageSize, buf[:]); n != 0 {
		t.Fatal("executed a data page")
	}
}

func TestSharedFilePages(t *testing.T) {
	m := &Memory{heapBase: pageSize}
	src := bytes.Repeat([]byte{0x90}, pageSize+1)
	base, ok := m.MapFile(pageSize, 3*pageSize, true, false, true, true, src)
	if !ok || m.dynamicPages != 3 || &m.regions[0].data[0] != &src[0] {
		t.Fatal("expected an immutable full page backed by the imported file")
	}
	alias, ok := m.MapFile(base+3*pageSize, pageSize, true, true, false, true, src)
	if !ok || !m.Protect(base, 3*pageSize, true, true) {
		t.Fatal("map alias and allow writes")
	}
	child := m.Fork()
	if &child.regions[0].data[0] != &src[0] || child.Write(base+pageSize-1, []byte{1, 2}) != nil {
		t.Fatal("fork or cross-page write")
	}
	if m.Write(alias, []byte{3}) != nil || m.Write(base+2*pageSize-1, []byte{4, 5}) == nil {
		t.Fatal("private write or access beyond EOF")
	}
	check := func(mem *Memory, addr uint64, want ...byte) {
		t.Helper()
		got := make([]byte, len(want))
		if err := mem.Read(addr, got); err != nil || !bytes.Equal(got, want) {
			t.Fatalf("read at %#x: %x, want %x, %v", addr, got, want, err)
		}
	}
	check(child, base+pageSize-1, 1, 2, 0)
	check(m, base+pageSize-1, 0x90, 0x90, 0)
	check(m, base+2*pageSize-1, 0)
	check(m, alias, 3)
	check(child, alias, 0x90)
	if !bytes.Equal(src, bytes.Repeat([]byte{0x90}, len(src))) {
		t.Fatal("private mapping changed imported bytes")
	}
}

func TestProgramBreak(t *testing.T) {
	img, err := Read(bytes.NewReader(fixture(t, nil)))
	if err != nil {
		t.Fatal(err)
	}
	m, err := img.Map("heap")
	if err != nil {
		t.Fatal(err)
	}
	base := m.Brk(0)
	if base != 0x403000 || m.Brk(base-1) != base {
		t.Fatalf("base %#x", base)
	}
	end := base + pageSize + 1
	if m.Brk(end) != end || m.dynamicPages != 2 {
		t.Fatal("heap growth")
	}
	for _, bad := range []uint64{^uint64(0), stackTop, base + (maxDynamicPages+1)*pageSize} {
		if m.Brk(bad) != end || m.dynamicPages != 2 {
			t.Errorf("changed break for %#x", bad)
		}
	}
	b := []byte{7, 8}
	if err := m.Write(base+pageSize-1, b); err != nil {
		t.Fatal(err)
	}
	if m.Brk(end+1) != end+1 || m.Read(base+pageSize-1, b) != nil || b[1] != 8 {
		t.Fatal("same-page resize lost data")
	}
	if n, err := m.Fetch(base, b); n != 0 || err == nil {
		t.Fatal("executed heap")
	}
	if m.Brk(base+pageSize) != base+pageSize || m.Read(base+pageSize, b) == nil {
		t.Fatal("heap shrink")
	}
	if m.Brk(end) != end || m.Read(base+pageSize-1, b) != nil || !bytes.Equal(b, []byte{7, 0}) {
		t.Fatalf("regrowth %x", b)
	}
	if m.Brk(base) != base || m.dynamicPages != 0 || m.Read(base, b) == nil {
		t.Fatal("heap release")
	}
}

func TestProtect(t *testing.T) {
	img, err := Read(bytes.NewReader(fixture(t, nil)))
	if err != nil {
		t.Fatal(err)
	}
	m, err := img.Map("protect")
	if err != nil {
		t.Fatal(err)
	}
	base := m.heapBase
	if _, ok := m.MapAnonymous(base, 3*pageSize, true, true, true); !ok {
		t.Fatal("map")
	}
	b := []byte{42}
	if m.Write(base, b) != nil || !m.Protect(base, 1, false, false) ||
		m.Read(base, b) == nil || m.WritablePrefix(base+pageSize-1, 2) != 0 ||
		m.WritablePrefix(base+pageSize, 1) != 1 {
		t.Fatal("guard page")
	}
	b[0] = 0
	if !m.Protect(base, 1, true, true) || m.Read(base, b) != nil || b[0] != 42 {
		t.Fatal("restored permissions lost data")
	}
	if !m.Unmap(base+pageSize, 1) || m.Protect(base, 3*pageSize, true, false) ||
		m.Write(base, b) == nil || m.Write(base+2*pageSize, b) != nil || m.dynamicPages != 2 {
		t.Fatal("protection across hole")
	}
	if m.Protect(base, ^uint64(0), true, true) || m.Protect(base+1, 1, true, true) || m.Write(base, b) == nil {
		t.Fatal("invalid range changed permissions")
	}
	if !m.Protect(img.Entry, 1, true, false) || m.Read(img.Entry+176, b) == nil {
		t.Fatal("extended ELF segment")
	}
	if n, err := m.Fetch(img.Entry, b); n != 0 || err == nil {
		t.Fatal("executed read-only page")
	}
	middle := uint64(stackTop - 2*pageSize)
	if !m.Protect(middle, 1, true, false) || m.WritablePrefix(middle-1, 2) != 1 ||
		m.Write(middle+pageSize, b) != nil || m.Write(middle, b) == nil {
		t.Fatal("stack split")
	}
	if addr, ok := m.MapAnonymous(0, 1, true, true, false); !ok || addr != stackTop-stackSize-pageSize {
		t.Fatalf("mapping after split stack: %#x", addr)
	}
}

func TestAnonymousMappings(t *testing.T) {
	img, err := Read(bytes.NewReader(fixture(t, nil)))
	if err != nil {
		t.Fatal(err)
	}
	m, err := img.Map("map")
	if err != nil {
		t.Fatal(err)
	}
	base := m.heapBase
	if m.Brk(base+2*pageSize) != base+2*pageSize {
		t.Fatal("grow")
	}
	if _, ok := m.MapAnonymous(base, 1, false, false, true); !ok {
		t.Fatal("guard")
	}
	b := []byte{42}
	if m.Read(base, b) == nil || m.Write(base, b) == nil || m.Write(base+pageSize, b) != nil {
		t.Fatal("guard permissions")
	}
	addr, ok := m.MapAnonymous(0, 3*pageSize, true, true, false)
	if !ok || addr%pageSize != 0 || m.dynamicPages != 5 {
		t.Fatal("map")
	}
	if m.Write(addr, b) != nil || m.Write(addr+2*pageSize, b) != nil {
		t.Fatal("initialize")
	}
	if !m.Unmap(addr+pageSize, 1) || m.Read(addr+pageSize, b) == nil || m.dynamicPages != 4 {
		t.Fatal("hole")
	}
	for _, at := range []uint64{addr, addr + 2*pageSize} {
		b[0] = 0
		if m.Read(at, b) != nil || b[0] != 42 {
			t.Fatalf("lost byte at %#x", at)
		}
	}
	if _, ok := m.MapAnonymous(addr, 1, true, false, true); !ok || m.Read(addr, b) != nil || b[0] != 0 || m.Write(addr, b) == nil {
		t.Fatal("read-only replacement")
	}
	for _, at := range []uint64{img.Entry, stackTop - stackSize, addr + 1, ^uint64(0)} {
		if _, ok := m.MapAnonymous(at, pageSize, true, true, true); ok || m.Unmap(at, pageSize) {
			t.Errorf("invalid range %#x", at)
		}
	}
	if _, ok := m.MapAnonymous(base, maxDynamicPages*pageSize, true, true, true); ok || m.Read(base, b) == nil {
		t.Fatal("over-budget replacement changed guard")
	}
	if !m.Unmap(addr, 3*pageSize) || !m.Unmap(addr, 3*pageSize) || m.dynamicPages != 2 {
		t.Fatal("unmap across gap")
	}
	if _, ok := m.MapAnonymous(base+2*pageSize, 1, true, true, true); !ok || m.Brk(base+3*pageSize) != base+2*pageSize {
		t.Fatal("heap collision")
	}
}
