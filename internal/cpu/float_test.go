package cpu

import (
	"encoding/binary"
	"errors"
	"io"
	"math"
	"testing"
)

func TestPartialRemainder(t *testing.T) {
	for _, tc := range []struct {
		x, y  float64
		flags uint16
	}{
		{17.5, 4, 1 << 8}, {-7, 2, 1<<14 | 1<<9}, {7, -2, 1<<14 | 1<<9},
		{-14, 2, 1<<14 | 1<<9 | 1<<8}, {1, 4, 0}, {0, 3, 0},
		{math.Ldexp(1, 127), 3, 1 << 14},
	} {
		b := code{0xd9, 0xf8, 0xdf, 0xe0, 0xf6, 0xc4, 4, 0x75, 0xf7, 0x0f, 5}
		c := New(b, 0, 0, 40)
		c.Regs[RAX] = 0x12340000
		c.depth = 2
		c.fp[0], c.fp[1] = extendDouble(math.Float64bits(tc.y)), extendDouble(math.Float64bits(tc.x))
		want := extendDouble(math.Float64bits(math.Mod(tc.x, tc.y)))
		if err := c.Run(); err != nil || c.depth != 2 || c.fp[1] != want || c.Regs[RAX] != 0x12343000|uint64(tc.flags) {
			t.Fatalf("fprem %g/%g: %x want %x status=%x err=%v", tc.x, tc.y, c.fp[1], want, c.Regs[RAX], err)
		}
	}
	c := New(code{0xd9, 0xf8}, 0, 0, 1)
	c.depth = 2
	c.fp[0], c.fp[1] = extendDouble(math.Float64bits(3)), extendDouble(math.Float64bits(math.Ldexp(1, 127)))
	if err := c.Run(); !errors.Is(err, ErrLimit) || c.fpCondition&0x400 == 0 {
		t.Fatalf("expected partial reduction, flags=%x err=%v", c.fpCondition, err)
	}
}

func TestRemainderFailures(t *testing.T) {
	for _, divisor := range []float64{0, math.NaN(), math.Inf(1)} {
		c := New(code{0xd9, 0xf8}, 0, 0, 1)
		c.depth, c.fpCondition = 2, 0x400
		c.fp[0], c.fp[1] = extendDouble(math.Float64bits(divisor)), extendDouble(math.Float64bits(3))
		before := c.fp
		if err := c.Run(); err == nil || errors.Is(err, ErrLimit) || c.IP != 0 || c.depth != 2 || c.fp != before || c.fpCondition != 0x400 {
			t.Fatalf("divisor %g changed state: %v", divisor, err)
		}
	}
}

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
func TestFloatConditionalMove(t *testing.T) {
	for i, mask := range []uint64{1, zeroFlag, 1 | zeroFlag, 4} {
		for _, op := range []byte{0xda, 0xdb} {
			for _, flags := range []uint64{0, mask} {
				c := New(code{0xd9, 0xe8, 0xd9, 0xee, op, 0xc1 + byte(i*8), 0x0f, 5}, 0, 0, 4)
				c.flags = 0x202 | flags
				want := [10]byte{}
				if (flags != 0) == (op == 0xda) {
					want = extendDouble(math.Float64bits(1))
				}
				if err := c.Run(); err != nil || c.fp[1] != want || c.depth != 2 || c.flags != 0x202|flags {
					t.Fatalf("conditional move %x %d flags=%x: %x %v", op, i, flags, c.fp[1], err)
				}
			}
		}
	}
}
