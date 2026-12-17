package cpu

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
)

func TestVectorTransfer(t *testing.T) {
	b := make(code, 96)
	copy(b, code{
		0x44, 0x0f, 0x10, 0x06, // movups xmm8,[rsi]
		0x41, 0x0f, 0x28, 0xc0, // movaps xmm0,xmm8
		0x0f, 0x11, 0x07, // movups [rdi],xmm0
		0x41, 0x0f, 0x57, 0xc0, // xorps xmm0,xmm8
		0x0f, 0x29, 0x00, // movaps [rax],xmm0
		0x0f, 5,
	})
	copy(b[33:], "0123456789abcdef")
	copy(b[80:], b[33:49])
	c := New(b, 0, 0, 6)
	c.Regs[RSI], c.Regs[RDI], c.Regs[RAX] = 33, 51, 80
	if err := c.Run(); err != nil || !bytes.Equal(b[33:49], b[51:67]) || !bytes.Equal(b[80:], make([]byte, 16)) || c.flags != 0x202 {
		t.Fatalf("vector transfer %x: %v", b, err)
	}
}

func TestVectorFaults(t *testing.T) {
	c := New(code{0x0f, 0x10, 0x00}, 0, 0, 1)
	c.xmm[0][0] = 1
	if err := c.Run(); !errors.Is(err, io.EOF) || c.IP != 0 || c.xmm[0][0] != 1 {
		t.Fatalf("partial read: %v", err)
	}
	for _, op := range []byte{0x28, 0x29, 0x57} {
		c := New(code{0x0f, op, 0x00}, 0, 0, 1)
		c.Regs[RAX] = 1
		if err := c.Run(); err == nil || !strings.Contains(err.Error(), "unaligned") || c.IP != 0 {
			t.Errorf("op %#x: %v", op, err)
		}
	}
}
