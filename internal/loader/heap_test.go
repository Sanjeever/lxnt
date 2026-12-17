package loader

import (
	"bytes"
	"testing"
)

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
