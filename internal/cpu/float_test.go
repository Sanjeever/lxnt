package cpu

import (
	"encoding/binary"
	"errors"
	"io"
	"math"
	"testing"
)

func TestIntegerRounding(t *testing.T) {
	for _, tc := range []struct {
		value   float64
		control uint16
		want    int64
	}{
		{2.5, 0x37f, 2}, {3.5, 0x37f, 4}, {-2.5, 0x37f, -2}, {-3.5, 0x37f, -4},
		{-3.75, 0xf7f, -3}, {3.75, 0xf7f, 3},
	} {
		b := make(code, 16)
		copy(b, code{0xdf, 0x38, 0x0f, 5})
		c := New(b, 0, 0, 2)
		c.control, c.depth, c.Regs[RAX] = tc.control, 1, 8
		c.fp[0] = extendDouble(math.Float64bits(tc.value))
		if err := c.Run(); err != nil || c.depth != 0 || int64(binary.LittleEndian.Uint64(b[8:])) != tc.want {
			t.Errorf("%+v: %x %v", tc, b[8:], err)
		}
	}
}

func TestFloatProduct(t *testing.T) {
	b := make(code, 32)
	copy(b, code{0xdb, 0x00, 0xd9, 0x40, 4, 0xde, 0xc9, 0xdd, 0x58, 8, 0x0f, 5})
	binary.LittleEndian.PutUint32(b[16:], 0xfffffffe)
	binary.LittleEndian.PutUint32(b[20:], math.Float32bits(0.75))
	c := New(b, 0, 0, 5)
	c.Regs[RAX] = 16
	if err := c.Run(); err != nil || c.depth != 0 || binary.LittleEndian.Uint64(b[24:]) != math.Float64bits(-1.5) {
		t.Fatalf("product %x: %v", b[24:], err)
	}
}

func TestFloatFailureKeepsStack(t *testing.T) {
	for _, insn := range []code{{0xdb, 0x38}, {0xdf, 0x38}, {0xd8, 0xc0}, {0xde, 0xe9}} {
		c := New(insn, 0, 0, 1)
		c.depth = 1
		c.fp[0] = extendDouble(math.Float64bits(math.Inf(1)))
		before := c.fp
		if err := c.Run(); err == nil || errors.Is(err, ErrLimit) || c.IP != 0 || c.depth != 1 || c.fp != before {
			t.Errorf("%x: %v", insn, err)
		}
	}
}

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
