package loader

import (
	"bytes"
	"debug/elf"
	"encoding/binary"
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
	for _, addr := range []uint64{0, img.Entry + 176, 0x402020, stackTop, ^uint64(0)} {
		if m.Read(addr, b) == nil || m.Write(addr, b) == nil {
			t.Errorf("access at %#x succeeded", addr)
		}
	}
	for _, addr := range []uint64{0x402000, m.StackPointer} {
		if n, err := m.Fetch(addr, b); n != 0 || err == nil {
			t.Errorf("executed at %#x", addr)
		}
	}
}

func TestAdjacentRegions(t *testing.T) {
	rw := elf.PF_R | elf.PF_W
	m := Memory{regions: []region{{10, rw, []byte{0, 1}}, {12, rw, []byte{2}}, {13, elf.PF_R, []byte{3}}}}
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
	var header [48]byte
	if err := m.Read(m.StackPointer, header[:]); err != nil {
		t.Fatal(err)
	}
	if binary.LittleEndian.Uint64(header[:]) != 1 || !bytes.Equal(header[16:], make([]byte, 32)) {
		t.Fatalf("stack = %x", header)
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
