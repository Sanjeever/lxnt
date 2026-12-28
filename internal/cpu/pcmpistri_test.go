package cpu

import (
	"errors"
	"io"
	"testing"
)

func TestPCMPISTRI(t *testing.T) {
	const full = "abcdefghijklmnop"
	for _, tc := range []struct {
		name         string
		mode         byte
		a, b         string
		index, flags uint64
	}{
		{"equal any first", 0, "ca", full, 0, signFlag | overflowFlag | 1},
		{"equal any last", 0x40, "ca", full, 2, signFlag | overflowFlag | 1},
		{"first null ends both", 0, "a\x00b", "b\x00a", 16, signFlag | zeroFlag},
		{"unsigned range", 4, "\x81\x7f", "\xfe", 16, signFlag | zeroFlag},
		{"signed range", 6, "\x81\x7f", "\xfe", 0, signFlag | zeroFlag | overflowFlag | 1},
		{"incomplete range", 4, "bdx", "x", 16, signFlag | zeroFlag},
		{"word range", 5, "\x01\x01\x00\x02", "\xff\x02\x01\x01", 1, signFlag | zeroFlag | 1},
		{"signed word range", 7, "\x01\x80\xff\x7f", "\xff\xff", 0, signFlag | zeroFlag | overflowFlag | 1},
		{"word no match", 1, "A\x00", "A\x01", 8, signFlag | zeroFlag},
		{"both invalid equal", 8, "a", "bc", 2, signFlag | zeroFlag | 1},
		{"masked positive", 0x68, "a", "a", 15, signFlag | zeroFlag | overflowFlag | 1},
		{"negative includes invalid", 0x50, "a", "a", 15, signFlag | zeroFlag | 1},
		{"masked negative", 0x70, "a", "ab", 1, signFlag | zeroFlag | 1},
		{"mismatch at terminator", 0x18, full, "abc", 3, zeroFlag | 1},
		{"ordered full", 0x0c, "cde", full, 2, signFlag | 1},
		{"ordered suffix", 0x0c, "opq", full, 14, signFlag | 1},
		{"ordered stops at null", 0x0c, "opq", "op", 16, signFlag | zeroFlag},
		{"empty pattern", 0x4c, "", "", 15, signFlag | zeroFlag | overflowFlag | 1},
		{"no terminator", 0x18, full, full, 16, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := New(code{0x66, 0x0f, 0x3a, 0x63, 0xca, tc.mode}, 0, 0, 1)
			copy(c.xmm[1][:], tc.a)
			copy(c.xmm[2][:], tc.b)
			c.Regs[RCX], c.flags = ^uint64(0), 0x202|0x8d5
			before := c.xmm
			if err := c.Run(); !errors.Is(err, ErrLimit) || c.Regs[RCX] != tc.index || c.flags != 0x202|tc.flags || c.xmm != before {
				t.Fatalf("index=%d flags=%#x, want %d %#x: %v", c.Regs[RCX], c.flags, tc.index, 0x202|tc.flags, err)
			}
		})
	}
}

func TestPCMPISTRIMemory(t *testing.T) {
	mem := make(code, 33)
	copy(mem, code{0x66, 0x44, 0x0f, 0x3a, 0x63, 0x09, 0})
	copy(mem[17:], "xy")
	for _, addr := range []uint64{17, 18} {
		c := New(mem, 0, 0, 1)
		c.Regs[RCX] = addr
		c.xmm[9][0] = 'y'
		err := c.Run()
		if addr == 17 {
			if !errors.Is(err, ErrLimit) || c.Regs[RCX] != 1 || c.flags != 0x2c3 {
				t.Fatalf("unaligned read: rcx=%d flags=%#x err=%v", c.Regs[RCX], c.flags, err)
			}
		} else if !errors.Is(err, io.EOF) || c.Regs[RCX] != addr || c.flags != 0x202 || c.IP != 0 {
			t.Fatalf("incomplete operand: rcx=%d flags=%#x ip=%d err=%v", c.Regs[RCX], c.flags, c.IP, err)
		}
	}
}
