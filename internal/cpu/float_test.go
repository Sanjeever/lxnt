package cpu

import (
	"encoding/binary"
	"errors"
	"io"
	"math"
	"testing"
)

func TestExtendedTransfer(t *testing.T) {
	b := make(code, 56)
	copy(b, code{0xdd, 0x00, 0xd9, 0xc0, 0xdb, 0x3f, 0xdb, 0x7f, 10, 0x0f, 5})
	binary.LittleEndian.PutUint64(b[16:], math.Float64bits(math.Inf(-1)))
	c := New(b, 0, 0, 5)
	c.Regs[RAX], c.Regs[RDI] = 16, 32
	if err := c.Run(); err != nil || c.depth != 0 {
		t.Fatalf("transfer: %v", err)
	}
	for _, offset := range []int{32, 42} {
		if binary.LittleEndian.Uint64(b[offset:]) != 1<<63 || binary.LittleEndian.Uint16(b[offset+8:]) != 0xffff {
			t.Fatalf("negative infinity %x", b[offset:offset+10])
		}
	}
}

func TestExtendedStackFaults(t *testing.T) {
	c := New(code{0xdd, 0x00}, 0, 0, 1)
	if err := c.Run(); !errors.Is(err, io.EOF) || c.depth != 0 || c.IP != 0 {
		t.Fatalf("short load: %v", err)
	}
	c = New(code{0xdb, 0x38}, 0, 0, 1)
	c.depth = 1
	c.fp[0] = extendDouble(1)
	if err := c.Run(); !errors.Is(err, io.EOF) || c.depth != 1 || c.IP != 0 || c.fp[0] != extendDouble(1) {
		t.Fatalf("short store: %v", err)
	}
	c = New(code{0xd9, 0xc9, 0xdd, 0xd9, 0x0f, 5}, 0, 0, 3)
	c.depth = 2
	c.fp[0], c.fp[1] = extendDouble(42), extendDouble(21)
	if err := c.Run(); err != nil || c.depth != 1 || c.fp[0] != extendDouble(42) {
		t.Fatalf("exchange and pop: %v", err)
	}
}
