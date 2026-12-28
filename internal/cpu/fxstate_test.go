package cpu

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"testing"
)

func TestFWAIT(t *testing.T) {
	for _, cw := range []uint16{0x37f, 0xf7f} {
		c := New(code{0x9b, 0x0f, 5}, 0, 0, 1)
		c.control, c.fpCondition, c.depth, c.flags = cw, 0x4100, 1, 0x247
		c.fpIP, c.fpData = 42, 84
		if err := c.Run(); !errors.Is(err, ErrLimit) || c.IP != 1 || c.control != cw || c.depth != 1 ||
			c.fpCondition != 0x4100 || c.flags != 0x247 || c.fpIP != 42 || c.fpData != 84 {
			t.Fatalf("fwait: ip=%#x cw=%#x flags=%#x err=%v", c.IP, c.control, c.flags, err)
		}
	}
}

func TestLoadMXCSR(t *testing.T) {
	b := code{0x0f, 0xae, 0x14, 0x24, 0x0f, 5, 0, 0x80, 0x1f, 0, 0}
	c := New(readOnly{b}, 0, 7, 2)
	if err := c.Run(); err != nil || c.IP != 6 || c.Regs[R11] != 0x202 {
		t.Fatalf("ldmxcsr: ip=%#x flags=%#x %v", c.IP, c.Regs[R11], err)
	}
	c = New(b, 0, 8, 1)
	if err := c.Run(); !errors.Is(err, io.EOF) || c.IP != 0 {
		t.Fatalf("short ldmxcsr: %v", err)
	}
	for _, value := range []uint32{0x3f80, 0x1f81, 0x80001f80} {
		binary.LittleEndian.PutUint32(b[7:], value)
		c = New(b, 0, 7, 1)
		if err := c.Run(); err == nil || errors.Is(err, ErrLimit) || c.IP != 0 {
			t.Fatalf("unsupported MXCSR %#x: %v", value, err)
		}
	}
}

func TestStoreMXCSR(t *testing.T) {
	b := code{0x0f, 0xae, 0x1c, 0x24, 0x0f, 5, 0x7a, 0, 0, 0, 0, 0x7b}
	c := New(b, 0, 7, 2)
	if err := c.Run(); err != nil || binary.LittleEndian.Uint32(b[7:]) != 0x1f80 || b[6] != 0x7a || b[11] != 0x7b || c.Regs[RSP] != 7 {
		t.Fatalf("stmxcsr: %x %v", b, err)
	}
	c = New(readOnly{b}, 0, 7, 1)
	if err := c.Run(); !errors.Is(err, io.ErrClosedPipe) || c.IP != 0 {
		t.Fatalf("read-only stmxcsr: %v", err)
	}
}

func TestFXState(t *testing.T) {
	for _, prefix := range []code{nil, {0x48}} {
		b := make(code, 32+512)
		copy(b, append(bytes.Clone(prefix), 0x0f, 0xae, 0x07, 0x0f, 5))
		copy(b[16:], append(bytes.Clone(prefix), 0x0f, 0xae, 0x0f, 0x0f, 5))
		saved := b[32:]
		saved[464], saved[511] = 12, 34
		c := New(b, 0, 0, 2)
		c.Regs[RDI], c.depth, c.control = 32, 2, 0xf7f
		c.fp[0], c.fp[1] = extendDouble(0x3ff0000000000000), extendDouble(0x4000000000000000)
		c.xmm[0][15], c.xmm[15][0] = 1, 2
		if err := c.Run(); err != nil {
			t.Fatal(err)
		}
		if binary.LittleEndian.Uint16(saved) != 0xf7f || saved[4] != 0xc0 || binary.LittleEndian.Uint16(saved[2:]) != 6<<11 ||
			!bytes.Equal(saved[32:42], c.fp[1][:]) || !bytes.Equal(saved[48:58], c.fp[0][:]) ||
			binary.LittleEndian.Uint32(saved[24:]) != 0x1f80 || saved[175] != 1 || saved[400] != 2 || saved[464] != 12 || saved[511] != 34 {
			t.Fatalf("unexpected saved state: %x", saved)
		}
		d := New(b, 16, 0, 2)
		d.Regs[RDI] = 32
		if err := d.Run(); err != nil || d.depth != c.depth || d.control != c.control || d.fp != c.fp || d.xmm != c.xmm {
			t.Fatalf("restore: %v", err)
		}
	}
}

func TestFXStateFaults(t *testing.T) {
	for _, op := range []byte{7, 15} {
		b := make(code, 512)
		copy(b, code{0x0f, 0xae, op})
		for _, addr := range []uint64{1, 128} {
			c := New(b, 0, 0, 1)
			c.Regs[RDI], c.xmm[3][1] = addr, 123
			before := bytes.Clone(b)
			if err := c.Run(); err == nil || errors.Is(err, ErrLimit) || c.IP != 0 || c.xmm[3][1] != 123 || !bytes.Equal(before, b) ||
				addr == 128 && !errors.Is(err, io.EOF) {
				t.Fatalf("operation %x address %d: %v", op, addr, err)
			}
		}
	}
}

func TestFXRestoreUnsupportedState(t *testing.T) {
	for _, offset := range []int{0, 2, 4, 26} {
		b := make(code, 16+512)
		copy(b, code{0x48, 0x0f, 0xae, 0x0f})
		binary.LittleEndian.PutUint16(b[16:], 0x37f)
		binary.LittleEndian.PutUint32(b[40:], 0x1f80)
		b[16+offset] ^= 1
		c := New(b, 0, 0, 1)
		c.Regs[RDI], c.xmm[0][0], c.depth = 16, 42, 1
		if err := c.Run(); err == nil || errors.Is(err, ErrLimit) || c.IP != 0 || c.xmm[0][0] != 42 || c.depth != 1 {
			t.Fatalf("accepted or partially restored field %d: %v", offset, err)
		}
	}
}
