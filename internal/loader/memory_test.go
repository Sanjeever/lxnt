package loader

import (
	"bytes"
	"debug/elf"
	"encoding/binary"
	"strings"
	"testing"
)

func TestMappings(t *testing.T) {
	input := fixture(t, func(_ *elf.Header64, p []elf.Prog64) {
		p[1].Filesz = 4
	})
	img, err := Read(bytes.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	m, err := img.Map("hello")
	if err != nil {
		t.Fatal(err)
	}
	b := bytes.Repeat([]byte{0xff}, 32)
	if err := m.Read(0x402000, b); err != nil || !bytes.Equal(b[:4], input[:4]) || !bytes.Equal(b[4:], make([]byte, 28)) {
		t.Fatalf("data and BSS = %x, %v", b, err)
	}
	if err := m.Write(img.Entry, []byte{0}); err == nil {
		t.Fatal("wrote to text")
	}
	if n, err := m.Fetch(img.Entry+175, b); n != 1 || err == nil || b[0] != input[175] {
		t.Fatalf("fetch at end = %d, %v", n, err)
	}
	tail := bytes.Repeat([]byte{0xff}, pageSize-32)
	if err := m.Read(0x402020, tail); err != nil || !bytes.Equal(tail, make([]byte, len(tail))) {
		t.Fatalf("BSS page tail not zeroed: %v", err)
	}
	if err := m.Write(0x402fff, []byte{42}); err != nil {
		t.Fatal(err)
	}
	if err := m.Write(0x402fff, []byte{1, 2}); err == nil || m.Read(0x402fff, b[:1]) != nil || b[0] != 42 {
		t.Fatal("write crossed the last BSS page")
	}
	for _, addr := range []uint64{0, img.Entry + 176, 0x403000, stackTop, ^uint64(0)} {
		if m.Read(addr, b) == nil || m.Write(addr, b) == nil {
			t.Errorf("access at %#x succeeded", addr)
		}
	}
	for _, addr := range []uint64{0x402000, 0x402fff, m.StackPointer} {
		if n, err := m.Fetch(addr, b); n != 0 || err == nil {
			t.Errorf("executed at %#x", addr)
		}
	}
}

func TestWritableFilePageTail(t *testing.T) {
	input := fixture(t, func(_ *elf.Header64, p []elf.Prog64) {
		p[1].Filesz = p[1].Memsz
	})
	img, err := Read(bytes.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	m, err := img.Map("tail")
	if err != nil {
		t.Fatal(err)
	}
	var page [pageSize]byte
	if err := m.Read(0x402000, page[:]); err != nil || !bytes.Equal(page[:len(input)], input) ||
		!bytes.Equal(page[len(input):], make([]byte, pageSize-len(input))) {
		t.Fatalf("file page contents: %v", err)
	}
	if m.Write(0x402ff8, make([]byte, 8)) != nil || m.Write(0x403000, []byte{1}) == nil {
		t.Fatal("wrong writable page boundary")
	}
}

func TestForkMemory(t *testing.T) {
	img, err := Read(bytes.NewReader(fixture(t, nil)))
	if err != nil {
		t.Fatal(err)
	}
	parent, err := img.Map("parent")
	if err != nil {
		t.Fatal(err)
	}
	base := parent.heapBase
	if parent.Brk(base+1) != base+1 || !parent.Protect(base, 1, true, false) {
		t.Fatal("initialize heap")
	}
	child := parent.Fork()
	if child.Write(base, []byte{1}) == nil || !child.Protect(base, 1, true, true) ||
		child.Write(base, []byte{42}) != nil || child.Write(parent.StackPointer, []byte{2}) != nil {
		t.Fatal("child permissions")
	}
	var b [1]byte
	if parent.Read(base, b[:]) != nil || b[0] != 0 || parent.Write(base, b[:]) == nil ||
		parent.Read(parent.StackPointer, b[:]) != nil || b[0] != 1 {
		t.Fatal("child changed parent memory")
	}
	if child.Brk(base) != base || parent.Brk(0) != base+1 || parent.Read(base, b[:]) != nil {
		t.Fatal("child unmapped parent heap")
	}
}

func TestRegionLookupAfterRemap(t *testing.T) {
	var m Memory
	base, ok := m.MapAnonymous(0, 2*pageSize, true, true, false)
	addr := base + pageSize
	if !ok || m.Write(addr, []byte{42}) != nil || m.WritablePrefix(addr, 1) != 1 {
		t.Fatal("initial writable page")
	}
	var b [1]byte
	if !m.Unmap(base, pageSize) || m.Read(addr, b[:]) != nil || b[0] != 42 {
		t.Fatal("region index shifted after unmap")
	}
	if !m.Protect(addr, pageSize, true, false) || m.WritablePrefix(addr, 1) != 0 || m.Write(addr, []byte{7}) == nil {
		t.Fatal("stale write permission")
	}
	if _, ok := m.MapFile(addr, pageSize, true, false, true, true, []byte{0x90}); !ok {
		t.Fatal("fixed mapping")
	}
	if n, err := m.Fetch(addr, b[:]); err != nil || n != 1 || b[0] != 0x90 {
		t.Fatalf("remapped fetch: %d %x %v", n, b, err)
	}
	if !m.Unmap(addr, pageSize) || m.Read(addr, b[:]) == nil {
		t.Fatal("stale mapping")
	}
}

func TestFetchWindowAtPermissionBoundary(t *testing.T) {
	var m Memory
	image := bytes.Repeat([]byte{0x90}, 2*pageSize)
	image[pageSize] = 0xc3
	base, ok := m.MapFile(0, 2*pageSize, true, false, true, false, image)
	if !ok {
		t.Fatal("map code")
	}
	var window [15]byte
	end := base + pageSize
	for _, remaining := range []int{16, 15, 14} {
		n, err := m.Fetch(end-uint64(remaining), window[:])
		if err != nil || n != len(window) || !bytes.Equal(window[:], image[pageSize-remaining:pageSize-remaining+n]) {
			t.Fatalf("fetch with %d bytes left: %d %x %v", remaining, n, window, err)
		}
	}
	if !m.Protect(end, pageSize, true, false) {
		t.Fatal("revoke execute permission")
	}
	window[14] = 0
	if n, err := m.Fetch(end-14, window[:]); n != 14 || err == nil || window[14] != 0 {
		t.Fatalf("truncated fetch: %d %x %v", n, window, err)
	}
}

func TestAdjacentRegions(t *testing.T) {
	rw := elf.PF_R | elf.PF_W
	m := Memory{regions: []region{{base: 10, flags: rw, data: []byte{0, 1}}, {base: 12, flags: rw, data: []byte{2}}, {base: 13, flags: elf.PF_R, data: []byte{3}}}}
	if err := m.Write(11, []byte{4, 5}); err != nil {
		t.Fatal(err)
	}
	if err := m.Write(11, []byte{6, 7, 8}); err == nil {
		t.Fatal("crossed read-only boundary")
	}
	b := make([]byte, 4)
	if err := m.Read(10, b); err != nil || !bytes.Equal(b, []byte{0, 4, 5, 3}) {
		t.Fatalf("read = %v, %v", b, err)
	}
}

func TestStack(t *testing.T) {
	img, err := Read(bytes.NewReader(fixture(t, nil)))
	if err != nil {
		t.Fatal(err)
	}
	m, err := img.Map("hello")
	if err != nil {
		t.Fatal(err)
	}
	if m.StackPointer%16 != 0 {
		t.Fatalf("unaligned rsp %#x", m.StackPointer)
	}
	var header [160]byte
	if err := m.Read(m.StackPointer, header[:]); err != nil {
		t.Fatal(err)
	}
	if binary.LittleEndian.Uint64(header[:]) != 1 || !bytes.Equal(header[16:32], make([]byte, 16)) {
		t.Fatalf("stack = %x", header)
	}
	for i, want := range []uint64{6, 4096, 3, 0x400040, 4, 56, 5, 2, 7, 0, 9, img.Entry, 25, stackTop - 16, 0, 0} {
		if got := binary.LittleEndian.Uint64(header[32+i*8:]); got != want {
			t.Errorf("auxv[%d] = %#x, want %#x", i, got, want)
		}
	}
	other, err := img.Map("hello")
	if err != nil {
		t.Fatal(err)
	}
	addr := binary.LittleEndian.Uint64(header[136:])
	var first, second [16]byte
	if err := m.Read(addr, first[:]); err != nil {
		t.Fatal(err)
	}
	if err := other.Read(addr, second[:]); err != nil {
		t.Fatal(err)
	}
	if first == second {
		t.Fatal("AT_RANDOM reused across runs")
	}
	var table [112]byte
	if err := m.Read(img.phdr, table[:]); err != nil || !bytes.Equal(table[:], fixture(t, nil)[64:]) {
		t.Fatalf("program headers: %x, %v", table, err)
	}
	var arg [6]byte
	if err := m.Read(binary.LittleEndian.Uint64(header[8:]), arg[:]); err != nil || string(arg[:]) != "hello\x00" {
		t.Fatalf("argv[0] = %q, %v", arg, err)
	}
	if err := m.Write(m.StackPointer-8, []byte{1}); err != nil {
		t.Fatal(err)
	}
	if _, err := img.Map("a\x00b"); err == nil {
		t.Fatal("accepted embedded NUL")
	}
	img.segments[1].Vaddr = stackTop - stackSize
	if _, err := img.Map("hello"); err == nil {
		t.Fatal("accepted stack overlap")
	}
}

func TestEnvironment(t *testing.T) {
	img, err := Read(bytes.NewReader(fixture(t, nil)))
	if err != nil {
		t.Fatal(err)
	}
	m, err := img.MapEnv([]string{"prog"}, []string{"A=1", "B="})
	if err != nil {
		t.Fatal(err)
	}
	var header [56]byte
	if err := m.Read(m.StackPointer, header[:]); err != nil {
		t.Fatal(err)
	}
	word := func(i int) uint64 { return binary.LittleEndian.Uint64(header[8*i:]) }
	if word(0) != 1 || word(2) != 0 || word(5) != 0 || word(6) != 6 || m.StackPointer%16 != 0 {
		t.Fatalf("bad stack %x", header)
	}
	for i, value := range []string{"A=1\x00", "B=\x00"} {
		b := make([]byte, len(value))
		if err := m.Read(word(3+i), b); err != nil || string(b) != value {
			t.Fatalf("envp[%d] = %q, %v", i, b, err)
		}
	}
	for _, invalid := range []string{"a\x00b", strings.Repeat("x", stackSize)} {
		if _, err := img.MapEnv([]string{"prog"}, []string{invalid}); err == nil {
			t.Fatal("accepted invalid environment")
		}
	}
}

func TestArgumentVector(t *testing.T) {
	img, err := Read(bytes.NewReader(fixture(t, nil)))
	if err != nil {
		t.Fatal(err)
	}
	args := []string{"prog", "LX NT", "", "客"}
	m, err := img.Map(args...)
	if err != nil {
		t.Fatal(err)
	}
	header := make([]byte, 56)
	if err := m.Read(m.StackPointer, header); err != nil {
		t.Fatal(err)
	}
	if m.StackPointer%16 != 0 || binary.LittleEndian.Uint64(header) != 4 || !bytes.Equal(header[40:], make([]byte, 16)) {
		t.Fatalf("stack %#x: %x", m.StackPointer, header)
	}
	for i, arg := range args {
		addr := binary.LittleEndian.Uint64(header[8*(i+1):])
		got := make([]byte, len(arg)+1)
		if err := m.Read(addr, got); err != nil || string(got) != arg+"\x00" {
			t.Errorf("argv[%d] = %q, %v", i, got, err)
		}
	}
	if _, err := img.Map(); err == nil {
		t.Fatal("missing argv[0]")
	}
	if _, err := img.Map("prog", strings.Repeat("a", stackSize)); err == nil {
		t.Fatal("accepted oversized arguments")
	}
}
