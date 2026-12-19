package cpu

import (
	"encoding/binary"
	"errors"
	"io"
	"testing"
)

func TestMMXRegisterState(t *testing.T) {
	b := make(code, 32+512)
	copy(b, code{
		0x0f, 0x6e, 0xc8, // movd mm1,eax
		0x0f, 0x6f, 0xd1, // movq mm2,mm1
		0x0f, 0xfc, 0xd1, // paddb mm2,mm1
		0x0f, 0xae, 0x07, // fxsave [rdi]
		0x0f, 0x77, // emms
		0x0f, 0xae, 0x0f, // fxrstor [rdi]
		0x0f, 0x7f, 0x16, // movq [rsi],mm2
		0x0f, 0x77, // emms
		0xd9, 0xee, // fldz
		0x0f, 5,
	})
	c := New(b, 0, 0, 10)
	c.Regs[RAX], c.Regs[RDI], c.Regs[RSI] = 0xffffeeee80ff0140, 32, 504
	if err := c.Run(); err != nil {
		t.Fatal(err)
	}
	le := binary.LittleEndian
	if c.depth != 1 || c.fp[0] != [10]byte{} || b[36] != 0xff || le.Uint64(b[80:]) != 0x80ff0140 ||
		le.Uint16(b[88:]) != 0xffff || le.Uint64(b[96:]) != 0xfe0280 || le.Uint64(b[504:]) != 0xfe0280 || c.flags != 0x202 {
		t.Fatalf("MMX or x87 state: %x depth=%d", b[24:106], c.depth)
	}
}

func TestMMXFault(t *testing.T) {
	for _, op := range []byte{0x6f, 0x7f} {
		c := New(code{0x0f, op, 0x07}, 0, 0, 1)
		c.depth, c.fp[0][0] = 1, 42
		before := c.fp
		if err := c.Run(); !errors.Is(err, io.EOF) || c.depth != 1 || c.fp != before || c.IP != 0 {
			t.Fatalf("fault changed MMX state: %v", err)
		}
	}
}

func TestMMXPackedLanes(t *testing.T) {
	for _, tc := range []struct {
		op                byte
		left, right, want uint64
	}{
		{0xec, 0x807f, 0xff02, 0x807f},                                     // paddsb
		{0xd9, 0xfffe0001, 0x00020003, 0xfffc0000},                         // psubusw
		{0xf5, 0x80008000fffe0003, 0x8000800000040005, 0x8000000000000007}, // pmaddwd
		{0x63, 0x007f0080ff80ff7f, 0x00010002ffff0000, 0x0102ff007f7f8080}, // packsswb
		{0x6a, 0x1111111122222222, 0x3333333344444444, 0x3333333311111111}, // punpckhdq
		{0x65, 0x7fff00008000ffff, 0x800000000001fffe, 0xffff00000000ffff}, // pcmpgtw
		{0xe1, 0xffff80007fff0000, 255, 0xffffffff00000000},                // psraw
	} {
		c := New(code{0x0f, tc.op, 0xc1, 0x0f, 5}, 0, 0, 2)
		binary.LittleEndian.PutUint64(c.fp[7][:], tc.left)
		binary.LittleEndian.PutUint64(c.fp[6][:], tc.right)
		if err := c.Run(); err != nil || binary.LittleEndian.Uint64(c.fp[7][:]) != tc.want || c.flags != 0x202 {
			t.Fatalf("op %x = %x, want %x: %v", tc.op, binary.LittleEndian.Uint64(c.fp[7][:]), tc.want, err)
		}
	}
}
