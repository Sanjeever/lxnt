package cpu

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"strings"
	"testing"

	"github.com/Sanjeever/lxnt/internal/loader"
)

func TestPackedSignedWordCompare(t *testing.T) {
	c := New(code{0x66, 0x0f, 0x65, 0xeb, 0x0f, 5}, 0, 0, 2)
	left := []int16{-32768, 32767, -1, 0, 2, -2, -1, 32767}
	right := []int16{32767, -32768, 0, -1, 2, -1, -2, 32767}
	for i := range left {
		binary.LittleEndian.PutUint16(c.xmm[5][2*i:], uint16(left[i]))
		binary.LittleEndian.PutUint16(c.xmm[3][2*i:], uint16(right[i]))
	}
	want := [16]byte{0, 0, 255, 255, 0, 0, 255, 255, 0, 0, 0, 0, 255, 255, 0, 0}
	if err := c.Run(); err != nil || c.xmm[5] != want || c.flags != 0x202 {
		t.Fatalf("pcmpgtw: %x, %v", c.xmm[5], err)
	}
}

func TestRoundScalarDouble(t *testing.T) {
	negativeZero := math.Copysign(0, -1)
	for _, tc := range []struct {
		input float64
		mode  byte
		want  float64
	}{
		{-2.5, 0, -2}, {3.5, 0, 4}, {-2.5, 9, -3}, {-2.5, 2, -2}, {2.5, 2, 3},
		{-3.75, 3, -3}, {2.5, 0xf2, 3}, {2.5, 6, 2}, {3.5, 0xff, 4},
		{negativeZero, 1, negativeZero}, {-0.5, 0, negativeZero}, {-0.5, 2, negativeZero},
		{-math.SmallestNonzeroFloat64, 9, -1}, {math.Inf(1), 3, math.Inf(1)},
		{math.MaxFloat64, 0, math.MaxFloat64},
		{math.Float64frombits(0xfff0000000000042), 1, math.Float64frombits(0xfff8000000000042)},
		{math.Float64frombits(0x7ff8000000000043), 2, math.Float64frombits(0x7ff8000000000043)},
	} {
		c := New(code{0x66, 0x0f, 0x3a, 0x0b, 0xc0, tc.mode, 0x0f, 5}, 0, 0, 2)
		c.flags = 0xad7
		binary.LittleEndian.PutUint64(c.xmm[0][:], math.Float64bits(tc.input))
		copy(c.xmm[0][8:], "abcdefgh")
		want := c.xmm[0]
		binary.LittleEndian.PutUint64(want[:], math.Float64bits(tc.want))
		if err := c.Run(); err != nil || c.xmm[0] != want || c.flags != 0xad7 {
			t.Errorf("roundsd(%v, %#x): xmm0=%x want=%x flags=%#x err=%v", tc.input, tc.mode, c.xmm[0], want, c.flags, err)
		}
	}
}

func TestRoundScalarDoubleMemory(t *testing.T) {
	mem := make(code, 25)
	copy(mem, code{0x66, 0x0f, 0x3a, 0x0b, 0x0f, 9, 0x0f, 5}) // roundsd xmm1,[rdi],9
	binary.LittleEndian.PutUint64(mem[17:], math.Float64bits(-0.25))
	for _, addr := range []uint64{17, 18} {
		c := New(mem, 0, 0, 2)
		c.Regs[RDI] = addr
		copy(c.xmm[1][:], "0123456789abcdef")
		want := c.xmm[1]
		err := c.Run()
		if addr == 17 {
			binary.LittleEndian.PutUint64(want[:], math.Float64bits(-1))
			if err != nil || c.xmm[1] != want {
				t.Errorf("roundsd: xmm1=%x err=%v", c.xmm[1], err)
			}
		} else if !errors.Is(err, io.EOF) || c.IP != 0 || c.xmm[1] != want {
			t.Errorf("short roundsd: ip=%#x xmm1=%x err=%v", c.IP, c.xmm[1], err)
		}
	}
}

func TestInsertDoubleword(t *testing.T) {
	const source = 0x12345678fedcba98
	for lane, imm := range []byte{0, 1, 0xfe, 0xff} {
		c := New(code{0x66, 0x41, 0x0f, 0x3a, 0x22, 0xc5, imm, 0x0f, 5}, 0, 0, 2)
		c.Regs[R13], c.flags = source, 0x247
		copy(c.xmm[0][:], "abcdefghijklmnop")
		want := c.xmm[0]
		binary.LittleEndian.PutUint32(want[4*lane:], 0xfedcba98)
		if err := c.Run(); err != nil || c.xmm[0] != want || c.Regs[R13] != source || c.flags != 0x247 {
			t.Errorf("pinsrd %#x: xmm0=%x r13=%x flags=%#x err=%v", imm, c.xmm[0], c.Regs[R13], c.flags, err)
		}
	}
}

func TestInsertDoublewordMemory(t *testing.T) {
	mem := make(code, 21)
	copy(mem, code{0x66, 0x0f, 0x3a, 0x22, 0x07, 0xfe, 0x0f, 5}) // pinsrd xmm0,[rdi],0xfe
	copy(mem[17:], "abcd")
	for _, addr := range []uint64{17, 18} {
		c := New(mem, 0, 0, 2)
		c.Regs[RDI], c.flags = addr, 0x247
		copy(c.xmm[0][:], "0123456789ABCDEF")
		err := c.Run()
		if addr == 17 {
			if err != nil || string(c.xmm[0][:]) != "01234567abcdCDEF" || c.flags != 0x247 {
				t.Errorf("pinsrd: xmm0=%x flags=%#x err=%v", c.xmm[0], c.flags, err)
			}
		} else if !errors.Is(err, io.EOF) || c.IP != 0 || string(c.xmm[0][:]) != "0123456789ABCDEF" || c.flags != 0x247 {
			t.Errorf("short pinsrd: ip=%#x xmm0=%x flags=%#x err=%v", c.IP, c.xmm[0], c.flags, err)
		}
	}
}

func TestExtractDoubleword(t *testing.T) {
	for i, imm := range []byte{0, 1, 0xfe, 0xff} {
		c := New(code{0x66, 0x0f, 0x3a, 0x16, 0xc8, imm, 0x0f, 5}, 0, 0, 2)
		copy(c.xmm[1][:], "ABCDEFGHIJKLMNOP")
		c.Regs[RAX], c.flags = ^uint64(0), 0x247
		before := c.xmm
		want := binary.LittleEndian.Uint32(before[1][i*4:])
		if err := c.Run(); err != nil || c.Regs[RAX] != uint64(want) || c.xmm != before || c.flags != 0x247 {
			t.Errorf("pextrd %#x: rax=%x flags=%x %v", imm, c.Regs[RAX], c.flags, err)
		}
	}
	for _, addr := range []uint64{9, 10} {
		mem := make(code, 13)
		copy(mem, code{0x66, 0x0f, 0x3a, 0x16, 0x0f, 3, 0x0f, 5})
		c := New(mem, 0, 0, 2)
		c.Regs[RDI] = addr
		copy(c.xmm[1][:], "ABCDEFGHIJKLMNOP")
		err := c.Run()
		if addr == 9 {
			if err != nil || string(mem[9:]) != "MNOP" || mem[8] != 0 {
				t.Fatalf("pextrd memory: %x %v", mem, err)
			}
		} else if !errors.Is(err, io.EOF) || c.IP != 0 || binary.LittleEndian.Uint32(mem[9:]) != 0 {
			t.Fatalf("short pextrd: %x %v", mem, err)
		}
	}
}

func TestExtractQuadword(t *testing.T) {
	const low, high = 0x8123456789abcdef, 0xfedcba9876543210
	for _, tc := range []struct {
		imm  byte
		want uint64
	}{{0, low}, {1, high}, {0xfe, low}, {0xff, high}} {
		c := New(code{0x66, 0x48, 0x0f, 0x3a, 0x16, 0xc1, tc.imm}, 0, 0, 1)
		c.flags = 0x247
		binary.LittleEndian.PutUint64(c.xmm[0][:], low)
		binary.LittleEndian.PutUint64(c.xmm[0][8:], high)
		before := c.xmm
		if err := c.Run(); !errors.Is(err, ErrLimit) || c.IP != 7 || c.Regs[RCX] != tc.want || c.xmm != before || c.flags != 0x247 {
			t.Errorf("pextrq %#x: rcx=%x flags=%#x err=%v", tc.imm, c.Regs[RCX], c.flags, err)
		}
	}
}

func TestExtractQuadwordMemory(t *testing.T) {
	for _, addr := range []uint64{17, 18} {
		mem := make(code, 25)
		copy(mem, code{0x66, 0x4c, 0x0f, 0x3a, 0x16, 0x3f, 0xff, 0x0f, 5}) // pextrq [rdi],xmm15,0xff
		c := New(mem, 0, 0, 2)
		c.Regs[RDI], c.flags = addr, 0x247
		copy(c.xmm[15][:], "0123456789abcdef")
		want := bytes.Clone(mem)
		before := c.xmm
		err := c.Run()
		if addr == 17 {
			copy(want[17:], "89abcdef")
			if err != nil {
				t.Fatal(err)
			}
		} else if !errors.Is(err, io.EOF) || c.IP != 0 {
			t.Errorf("short pextrq: ip=%#x err=%v", c.IP, err)
		}
		if !bytes.Equal(mem, want) || c.xmm != before || c.flags != 0x247 {
			t.Errorf("pextrq at %d: memory=%x xmm15=%x flags=%#x", addr, mem, c.xmm[15], c.flags)
		}
	}
}

func TestInsertQuadword(t *testing.T) {
	const source = 0xfedcba9876543210
	for _, imm := range []byte{0, 1, 0xfe, 0xff} {
		c := New(code{0x66, 0x48, 0x0f, 0x3a, 0x22, 0xd8, imm, 0x0f, 5}, 0, 0, 2)
		c.Regs[RAX], c.flags = source, 0x247
		copy(c.xmm[3][:], "abcdefghijklmnop")
		want := c.xmm[3]
		if imm == 0 || imm == 0xfe {
			binary.LittleEndian.PutUint64(want[:8], source)
		} else {
			binary.LittleEndian.PutUint64(want[8:], source)
		}
		if err := c.Run(); err != nil || c.xmm[3] != want || c.Regs[RAX] != source || c.flags != 0x247 {
			t.Errorf("pinsrq %#x: xmm3=%x rax=%x flags=%#x err=%v", imm, c.xmm[3], c.Regs[RAX], c.flags, err)
		}
	}
}

func TestInsertQuadwordMemory(t *testing.T) {
	mem := make(code, 25)
	copy(mem, code{0x66, 0x4c, 0x0f, 0x3a, 0x22, 0x3f, 0xfe, 0x0f, 5}) // pinsrq xmm15,[rdi],0xfe
	copy(mem[17:], "abcdefgh")
	for _, addr := range []uint64{17, 18} {
		c := New(mem, 0, 0, 2)
		c.Regs[RDI], c.flags = addr, 0x247
		copy(c.xmm[15][:], "0123456789ABCDEF")
		err := c.Run()
		if addr == 17 {
			if err != nil || string(c.xmm[15][:]) != "abcdefgh89ABCDEF" || c.flags != 0x247 {
				t.Errorf("pinsrq: xmm15=%x flags=%#x err=%v", c.xmm[15], c.flags, err)
			}
		} else if !errors.Is(err, io.EOF) || c.IP != 0 || string(c.xmm[15][:]) != "0123456789ABCDEF" || c.flags != 0x247 {
			t.Errorf("short pinsrq: ip=%#x xmm15=%x flags=%#x err=%v", c.IP, c.xmm[15], c.flags, err)
		}
	}
}

func TestPackedExtendDwords(t *testing.T) {
	for _, tc := range []struct {
		op   byte
		want uint64
	}{{0x25, 0xffffffff80000000}, {0x35, 0x80000000}} {
		c := New(code{0x66, 0x0f, 0x38, tc.op, 0xc0, 0x0f, 5}, 0, 0, 2)
		c.flags = 0xad7
		binary.LittleEndian.PutUint64(c.xmm[0][:], 0x7fffffff80000000)
		var want [16]byte
		binary.LittleEndian.PutUint64(want[:], tc.want)
		binary.LittleEndian.PutUint64(want[8:], 0x7fffffff)
		if err := c.Run(); err != nil || c.xmm[0] != want || c.flags != 0xad7 {
			t.Errorf("opcode %#x: xmm0=%x flags=%#x err=%v", tc.op, c.xmm[0], c.flags, err)
		}
	}
}

func TestPackedExtendDwordsMemory(t *testing.T) {
	mem := make(code, 57)
	binary.LittleEndian.PutUint64(mem[49:], 0xffffffff00000000)
	for _, tc := range []struct {
		op   byte
		want uint64
	}{{0x25, math.MaxUint64}, {0x35, math.MaxUint32}} {
		copy(mem, code{0x66, 0x0f, 0x38, tc.op, 0x41, 0x30, 0x0f, 5}) // xmm0,[rcx+0x30]
		c := New(mem, 0, 0, 2)
		c.Regs[RCX] = 1
		var want [16]byte
		binary.LittleEndian.PutUint64(want[8:], tc.want)
		if err := c.Run(); err != nil || c.xmm[0] != want {
			t.Errorf("opcode %#x: xmm0=%x err=%v", tc.op, c.xmm[0], err)
		}
		c = New(mem, 0, 0, 2)
		c.Regs[RCX] = 2
		copy(c.xmm[0][:], "0123456789abcdef")
		if err := c.Run(); !errors.Is(err, io.EOF) || c.IP != 0 || string(c.xmm[0][:]) != "0123456789abcdef" {
			t.Errorf("short opcode %#x: ip=%#x xmm0=%x err=%v", tc.op, c.IP, c.xmm[0], err)
		}
	}
}

func TestPackedSignedDwordMaximum(t *testing.T) {
	testPackedSignedDword(t, 0x3d, [4]int32{0, math.MaxInt32, -3, -1})
}

func TestPackedSignedDwordMinimum(t *testing.T) {
	testPackedSignedDword(t, 0x39, [4]int32{math.MinInt32, -1, -7, -1})
}

func testPackedSignedDword(t *testing.T, op byte, expected [4]int32) {
	t.Helper()
	c := New(code{0x66, 0x0f, 0x38, op, 0xc1, 0x0f, 5}, 0, 0, 2)
	c.flags = 0xad7
	for i, v := range [...]int32{math.MinInt32, math.MaxInt32, -7, -1} {
		binary.LittleEndian.PutUint32(c.xmm[0][4*i:], uint32(v))
	}
	for i, v := range [...]int32{0, -1, -3, -1} {
		binary.LittleEndian.PutUint32(c.xmm[1][4*i:], uint32(v))
	}
	want := c.xmm
	for i, v := range expected {
		binary.LittleEndian.PutUint32(want[0][4*i:], uint32(v))
	}
	if err := c.Run(); err != nil || c.xmm != want || c.flags != 0xad7 {
		t.Fatalf("opcode %#x: xmm0=%x xmm1=%x flags=%#x err=%v", op, c.xmm[0], c.xmm[1], c.flags, err)
	}
}

func TestPackedSignedDwordMaximumMemory(t *testing.T) {
	mem := make(code, 32)
	copy(mem, code{0x66, 0x0f, 0x38, 0x3d, 0x07, 0x0f, 5}) // pmaxsd xmm0,[rdi]
	mem[16] = 1
	c := New(mem, 0, 0, 2)
	c.Regs[RDI] = 16
	if err := c.Run(); err != nil || c.xmm[0] != [16]byte{1} {
		t.Fatalf("pmaxsd: %x %v", c.xmm[0], err)
	}
	for _, addr := range []uint64{15, 32} {
		c := New(mem, 0, 0, 1)
		c.Regs[RDI], c.xmm[0][7] = addr, 0x80
		before := c.xmm
		err := c.Run()
		if err == nil || c.IP != 0 || c.xmm != before || c.flags != 0x202 ||
			addr == 15 && !strings.Contains(err.Error(), "unaligned") || addr == 32 && !errors.Is(err, io.EOF) {
			t.Errorf("pmaxsd at %d: ip=%#x xmm0=%x err=%v", addr, c.IP, c.xmm[0], err)
		}
	}
}

func TestPackedWordBlend(t *testing.T) {
	for mask := range 256 {
		c := New(code{0x66, 0x0f, 0x3a, 0x0e, 0xc1, byte(mask), 0x0f, 5}, 0, 0, 2)
		c.flags = 0xad7
		copy(c.xmm[0][:], "abcdefghijklmnop")
		copy(c.xmm[1][:], "ABCDEFGHIJKLMNOP")
		want := c.xmm
		for i := range want[0] {
			if mask>>(i/2)&1 != 0 {
				want[0][i] = want[1][i]
			}
		}
		if err := c.Run(); err != nil || c.xmm != want || c.flags != 0xad7 {
			t.Fatalf("pblendw %#x: xmm0=%x flags=%#x err=%v", mask, c.xmm[0], c.flags, err)
		}
	}
}

func TestPackedWordBlendMemory(t *testing.T) {
	mem := new(loader.Memory)
	b := make([]byte, 8192)
	copy(b, code{0x66, 0x0f, 0x3a, 0x0e, 0x07, 0x0c, 0x0f, 5}) // pblendw xmm0,[rdi],12
	copy(b[8:], code{0x66, 0x0f, 0x3a, 0x0e, 0x07, 0, 0x0f, 5})
	copy(b[4096:], "ABCDEFGHIJKLMNOP")
	base, ok := mem.MapFile(0, 8192, true, false, true, false, b)
	if !ok {
		t.Fatal("map")
	}
	c := New(mem, base, 0, 2)
	c.Regs[RDI] = base + 4096
	copy(c.xmm[0][:], "abcdefghijklmnop")
	if err := c.Run(); err != nil || string(c.xmm[0][:]) != "abcdEFGHijklmnop" {
		t.Fatalf("pblendw memory: xmm0=%x err=%v", c.xmm[0], err)
	}
	// 即使掩码为零也必须检查对齐和读权限。
	checkFault := func(offset uint64, message string) {
		t.Helper()
		c := New(mem, base+8, 0, 2)
		c.Regs[RDI], c.flags = base+offset, 0xad7
		copy(c.xmm[0][:], "abcdefghijklmnop")
		before := c.xmm
		err := c.Run()
		if err == nil || !strings.Contains(err.Error(), message) || c.IP != base+8 || c.xmm != before || c.flags != 0xad7 {
			t.Fatalf("pblendw at %#x: ip=%#x xmm0=%x err=%v", c.Regs[RDI], c.IP, c.xmm[0], err)
		}
	}
	checkFault(4097, "unaligned")
	if !mem.Protect(base+4096, 4096, false, false) {
		t.Fatal("protect")
	}
	checkFault(4096, "vector read")
}

func TestPackedByteBlend(t *testing.T) {
	c := New(code{0x66, 0x0f, 0x38, 0x10, 0xca, 0x0f, 5}, 0, 0, 2)
	c.xmm[0] = [16]byte{0, 0x80, 1, 0xff, 0x7f, 0x81, 0x80, 0, 1, 2, 3, 4, 5, 6, 7, 0xff}
	copy(c.xmm[1][:], "abcdefghijklmnop")
	copy(c.xmm[2][:], "ABCDEFGHIJKLMNOP")
	want := c.xmm
	copy(want[1][:], "aBcDeFGhijklmnoP")
	c.flags = 0xad7
	if err := c.Run(); err != nil || c.xmm != want || c.flags != 0xad7 {
		t.Fatalf("pblendvb: %x, flags=%#x, %v", c.xmm[1], c.flags, err)
	}
	mem := make(code, 32)
	copy(mem, code{0x66, 0x0f, 0x38, 0x10, 0x07, 0x0f, 5})
	copy(mem[16:], "ABCDEFGHIJKLMNOP")
	for _, addr := range []uint64{15, 16, 32} {
		c := New(mem, 0, 0, 2)
		c.Regs[RDI] = addr
		c.xmm[0] = [16]byte{0x80, 0x7f, 0xff}
		before := c.xmm[0]
		err := c.Run()
		if addr == 16 {
			if err != nil || c.xmm[0] != [16]byte{'A', 0x7f, 'C'} {
				t.Fatalf("overlapping mask: %x %v", c.xmm[0], err)
			}
		} else if err == nil || c.IP != 0 || c.xmm[0] != before ||
			addr == 15 && !strings.Contains(err.Error(), "unaligned") || addr == 32 && !errors.Is(err, io.EOF) {
			t.Fatalf("address %d: %x %v", addr, c.xmm[0], err)
		}
	}
}

func TestPackedByteAlignment(t *testing.T) {
	for _, count := range []byte{0, 1, 15, 16, 31, 32, 255} {
		c := New(code{0x66, 0x0f, 0x3a, 0x0f, 0xca, count, 0x0f, 5}, 0, 0, 2)
		copy(c.xmm[1][:], "0123456789abcdef")
		copy(c.xmm[2][:], "ABCDEFGHIJKLMNOP")
		var want [16]byte
		copy(want[:], "ABCDEFGHIJKLMNOP0123456789abcdef"[min(int(count), 32):])
		if err := c.Run(); err != nil || c.xmm[1] != want || c.flags != 0x202 {
			t.Fatalf("palignr %d: %x, %v", count, c.xmm[1], err)
		}
	}
	mem := make(code, 25)
	copy(mem, code{0xf2, 0x0f, 0xf0, 0x0f, 0x0f, 5})
	copy(mem[9:], "unaligned vector")
	for _, addr := range []uint64{9, 10} {
		c := New(mem, 0, 0, 2)
		c.Regs[RDI] = addr
		err := c.Run()
		if addr == 9 {
			if err != nil || string(c.xmm[1][:]) != "unaligned vector" {
				t.Fatalf("lddqu: %x %v", c.xmm[1], err)
			}
		} else if !errors.Is(err, io.EOF) || c.IP != 0 || c.xmm[1] != [16]byte{} {
			t.Fatalf("short lddqu: %x %v", c.xmm[1], err)
		}
	}
}

func TestPackedTestFlags(t *testing.T) {
	for _, tc := range []struct {
		dst, src byte
		flags    uint64
	}{
		{1, 0, 0x41}, {1, 1, 1}, {1, 2, 0x40}, {1, 3, 0},
	} {
		c := New(code{0x66, 0x0f, 0x38, 0x17, 0xca, 0x0f, 5}, 0, 0, 2)
		c.flags = 0xed7
		c.xmm[1][15], c.xmm[2][15] = tc.dst, tc.src
		before := c.xmm
		if err := c.Run(); err != nil || c.flags != 0x602|tc.flags || c.xmm != before {
			t.Fatalf("ptest %+v: %x %v", tc, c.flags, err)
		}
	}
}

func TestMoveLowPackedDouble(t *testing.T) {
	mem := make(code, 33)
	copy(mem, code{
		0x66, 0x0f, 0x12, 0x48, 0xd8, // movlpd xmm1,[rax-40]
		0x66, 0x0f, 0x13, 0x0f, // movlpd [rdi],xmm1
		0x0f, 5,
	})
	copy(mem[25:], "abcdefgh")
	c := New(mem, 0, 0, 3)
	c.Regs[RAX], c.Regs[RDI], c.flags = 65, 13, 0x247
	copy(c.xmm[1][:], "0123456789ABCDEF")
	if err := c.Run(); err != nil || string(c.xmm[1][:]) != "abcdefgh89ABCDEF" ||
		string(mem[13:21]) != "abcdefgh" || mem[21] != 0 || c.flags != 0x247 {
		t.Fatalf("movlpd: xmm1=%x memory=%x flags=%x err=%v", c.xmm[1], mem, c.flags, err)
	}
	for _, ip := range []uint64{0, 5} {
		c := New(mem, ip, 0, 1)
		c.Regs[RAX], c.Regs[RDI] = 66, 26
		copy(c.xmm[1][:], "0123456789ABCDEF")
		before := bytes.Clone(mem)
		if err := c.Run(); !errors.Is(err, io.EOF) || c.IP != ip || string(c.xmm[1][:]) != "0123456789ABCDEF" || !bytes.Equal(mem, before) {
			t.Fatalf("fault at %d: %v", ip, err)
		}
	}
}

func TestMoveHighPackedDouble(t *testing.T) {
	mem := make(code, 33)
	copy(mem, code{0x66, 0x0f, 0x16, 0x4f, 8, 0x66, 0x0f, 0x17, 0x0f, 0x0f, 5})
	copy(mem[25:], "abcdefgh")
	c := New(mem, 0, 0, 3)
	c.Regs[RDI] = 17
	copy(c.xmm[1][:], "0123456789ABCDEF")
	if err := c.Run(); err != nil || string(c.xmm[1][:]) != "01234567abcdefgh" ||
		string(mem[17:]) != "abcdefghabcdefgh" || c.flags != 0x202 {
		t.Fatalf("movhpd: xmm1=%x memory=%x err=%v", c.xmm[1], mem, err)
	}
}

func TestMoveDuplicateDouble(t *testing.T) {
	for _, src := range []byte{1, 2} {
		c := New(code{0xf2, 0x0f, 0x12, 0xc8 | src, 0x0f, 5}, 0, 0, 2)
		c.flags = 0xad7
		copy(c.xmm[src][:], "0123456789abcdef")
		// 信号 NaN 必须按位复制。
		binary.LittleEndian.PutUint64(c.xmm[src][:], 0xfff0000000000042)
		want := c.xmm
		binary.LittleEndian.PutUint64(want[1][:], 0xfff0000000000042)
		binary.LittleEndian.PutUint64(want[1][8:], 0xfff0000000000042)
		if err := c.Run(); err != nil || c.xmm != want || c.flags != 0xad7 {
			t.Errorf("movddup xmm1,xmm%d: %x flags=%#x err=%v", src, c.xmm[1], c.flags, err)
		}
	}
}

func TestMoveDuplicateDoubleMemory(t *testing.T) {
	mem := make(code, 25)
	copy(mem, code{0xf2, 0x0f, 0x12, 0x0f, 0x0f, 5}) // movddup xmm1,[rdi]
	copy(mem[17:], "abcdefgh")
	for _, addr := range []uint64{17, 18} {
		c := New(mem, 0, 0, 2)
		c.Regs[RDI] = addr
		copy(c.xmm[1][:], "0123456789abcdef")
		err := c.Run()
		if addr == 17 {
			if err != nil || string(c.xmm[1][:]) != "abcdefghabcdefgh" {
				t.Errorf("movddup: %x %v", c.xmm[1], err)
			}
		} else if !errors.Is(err, io.EOF) || c.IP != 0 || string(c.xmm[1][:]) != "0123456789abcdef" {
			t.Errorf("short movddup: ip=%#x xmm1=%x err=%v", c.IP, c.xmm[1], err)
		}
	}
}

func TestMoveHighToLow(t *testing.T) {
	for _, modRM := range []byte{0xf3, 0xf6} {
		c := New(code{0x0f, 0x12, modRM, 0x0f, 5}, 0, 0, 2)
		copy(c.xmm[6][:], "0123456789ABCDEF")
		copy(c.xmm[3][:], "abcdefghijklmnop")
		want := "ijklmnop89ABCDEF"
		if modRM == 0xf6 {
			want = "89ABCDEF89ABCDEF"
		}
		if err := c.Run(); err != nil || string(c.xmm[6][:]) != want || string(c.xmm[3][:]) != "abcdefghijklmnop" || c.flags != 0x202 {
			t.Fatalf("movhlps: xmm6=%x xmm3=%x %v", c.xmm[6], c.xmm[3], err)
		}
	}
}

func TestShiftRightQuadwords(t *testing.T) {
	for _, count := range []uint64{0, 3, 63, 64, 1 << 32} {
		for _, variable := range []bool{false, true} {
			if !variable && count > 255 {
				continue
			}
			b := code{0x66, 0x0f, 0x73, 0xd0, byte(count), 0x0f, 5}
			if variable {
				b = code{0x66, 0x0f, 0xd3, 0xc1, 0x0f, 5}
			}
			c := New(b, 0, 0, 2)
			le := binary.LittleEndian
			le.PutUint64(c.xmm[0][:], 0x8000000000000008)
			le.PutUint64(c.xmm[0][8:], 0x7fffffffffffffff)
			le.PutUint64(c.xmm[1][:], count)
			c.xmm[1][15] = 0xff
			if err := c.Run(); err != nil || le.Uint64(c.xmm[0][:]) != uint64(0x8000000000000008)>>count ||
				le.Uint64(c.xmm[0][8:]) != uint64(0x7fffffffffffffff)>>count || c.flags != 0x202 {
				t.Fatalf("psrlq %d: %x %v", count, c.xmm[0], err)
			}
		}
	}
}

func TestShiftLeftQuadwords(t *testing.T) {
	for _, count := range []uint64{0, 4, 63, 64, 255, 1 << 32} {
		ops := []code{{0x66, 0x0f, 0xf3, 0xc1, 0x0f, 5}}
		if count < 256 {
			ops = append(ops, code{0x66, 0x0f, 0x73, 0xf0, byte(count), 0x0f, 5})
		}
		for _, op := range ops {
			c := New(op, 0, 0, 2)
			le := binary.LittleEndian
			le.PutUint64(c.xmm[0][:], 0x8000000000000001)
			le.PutUint64(c.xmm[0][8:], 0x123456789abcdef0)
			le.PutUint64(c.xmm[1][:], count)
			c.xmm[1][15] = 0xff
			if err := c.Run(); err != nil || le.Uint64(c.xmm[0][:]) != uint64(0x8000000000000001)<<count ||
				le.Uint64(c.xmm[0][8:]) != uint64(0x123456789abcdef0)<<count || c.flags != 0x202 {
				t.Fatalf("psllq %d: %x %v", count, c.xmm[0], err)
			}
		}
	}
}

func TestShiftLeftBytes(t *testing.T) {
	for _, count := range []byte{0, 1, 4, 15, 16, 17, 255} {
		c := New(code{0x66, 0x0f, 0x73, 0xfa, count, 0x0f, 5}, 0, 0, 2)
		copy(c.xmm[2][:], "0123456789abcdef")
		c.flags = 0x247
		var want [16]byte
		for i := int(count); i < len(want); i++ {
			want[i] = c.xmm[2][i-int(count)]
		}
		if err := c.Run(); err != nil || c.xmm[2] != want || c.flags != 0x247 {
			t.Fatalf("pslldq %d: %x flags=%x err=%v", count, c.xmm[2], c.flags, err)
		}
	}
}

func TestPackedDwordSubtract(t *testing.T) {
	for _, op := range []code{{0x66, 0x41, 0x0f, 0xfa, 0xf8}, {0x66, 0x0f, 0xfa, 0x3f}} {
		b := make(code, 32)
		copy(b, op)
		copy(b[len(op):], code{0x0f, 5})
		c := New(b, 0, 0, 2)
		c.Regs[RDI], c.flags = 16, 0x247
		c.xmm[7] = [16]byte{4: 9, 8: 1, 15: 0x80}
		c.xmm[8] = [16]byte{1, 4: 7, 8: 1, 12: 1}
		copy(b[16:], c.xmm[8][:])
		want := [16]byte{0xff, 0xff, 0xff, 0xff, 2, 12: 0xff, 0xff, 0xff, 0x7f}
		if err := c.Run(); err != nil || c.xmm[7] != want || c.flags != 0x247 || !bytes.Equal(c.xmm[8][:], b[16:]) {
			t.Fatalf("psubd: %x %v", c.xmm[7], err)
		}
	}
}

func TestPackedQuadwordSubtract(t *testing.T) {
	for _, modRM := range []byte{0xd1, 0x17} {
		b := make(code, 32)
		copy(b, code{0x66, 0x0f, 0xfb, modRM, 0x0f, 5})
		c := New(b, 0, 0, 2)
		c.Regs[RDI], c.flags = 16, 0x247
		c.xmm[2] = [16]byte{8: 7}
		c.xmm[1] = [16]byte{1, 8: 4}
		copy(b[16:], c.xmm[1][:])
		if err := c.Run(); err != nil || binary.LittleEndian.Uint64(c.xmm[2][:]) != ^uint64(0) ||
			binary.LittleEndian.Uint64(c.xmm[2][8:]) != 3 || c.flags != 0x247 || !bytes.Equal(c.xmm[1][:], b[16:]) {
			t.Fatalf("psubq: %x %v", c.xmm[2], err)
		}
	}
}

func TestPackedByteSubtract(t *testing.T) {
	for _, modRM := range []byte{0xd0, 0x17} {
		mem := make(code, 32)
		copy(mem, code{0x66, 0x0f, 0xf8, modRM, 0x0f, 5})
		c := New(mem, 0, 0, 2)
		c.Regs[RDI], c.flags = 16, 0x247
		c.xmm[0] = [16]byte{1, 2, 0xff, 15: 0x80}
		c.xmm[2] = [16]byte{0, 3, 1, 15: 0x7f}
		copy(mem[16:], c.xmm[0][:])
		want := [16]byte{0xff, 1, 2, 15: 0xff}
		if err := c.Run(); err != nil || c.xmm[2] != want || !bytes.Equal(mem[16:], c.xmm[0][:]) || c.flags != 0x247 {
			t.Fatalf("psubb: xmm2=%x flags=%x err=%v", c.xmm[2], c.flags, err)
		}
	}
}

func TestPackedByteAdd(t *testing.T) {
	c := New(code{0x66, 0x44, 0x0f, 0xfc, 0xc1, 0x0f, 5}, 0, 0, 2)
	c.xmm[1] = [16]byte{1, 2, 0xff, 7: 1, 15: 0x80}
	c.xmm[8] = [16]byte{0xff, 3, 1, 7: 0xff, 15: 0x7f}
	want := [16]byte{1: 5, 15: 0xff}
	if err := c.Run(); err != nil || c.xmm[8] != want || c.flags != 0x202 {
		t.Fatalf("paddb: xmm8=%x err=%v", c.xmm[8], err)
	}
}

func TestPackedSignedByteCompare(t *testing.T) {
	c := New(code{0x66, 0x44, 0x0f, 0x64, 0xc6, 0x0f, 5}, 0, 0, 2)
	c.xmm[6] = [16]byte{0xff, 0x7f, 0xff, 7: 0x80, 15: 0x81}
	c.xmm[8] = [16]byte{0, 0x80, 0xff, 7: 0x7f, 15: 0x82}
	want := [16]byte{0xff, 7: 0xff, 15: 0xff}
	if err := c.Run(); err != nil || c.xmm[8] != want || c.flags != 0x202 {
		t.Fatalf("pcmpgtb: xmm8=%x err=%v", c.xmm[8], err)
	}
}

func TestBaselineFloatArithmetic(t *testing.T) {
	for op, want := range map[byte]float64{0x58: 4.5, 0x5c: 1.5, 0x59: 4.5, 0x5e: 2} {
		for _, prefix := range []code{nil, {0xf3}, {0x66}} {
			c := New(append(prefix, 0x0f, op, 0xc1, 0x0f, 5), 0, 0, 2)
			var result [16]byte
			for i := range 4 {
				if bytes.Equal(prefix, code{0x66}) {
					if i < 2 {
						binary.LittleEndian.PutUint64(c.xmm[0][8*i:], math.Float64bits(3))
						binary.LittleEndian.PutUint64(c.xmm[1][8*i:], math.Float64bits(1.5))
						binary.LittleEndian.PutUint64(result[8*i:], math.Float64bits(want))
					}
					continue
				}
				binary.LittleEndian.PutUint32(c.xmm[0][4*i:], math.Float32bits(3))
				binary.LittleEndian.PutUint32(c.xmm[1][4*i:], math.Float32bits(1.5))
				v := float32(want)
				if i != 0 && len(prefix) != 0 {
					v = 3
				}
				binary.LittleEndian.PutUint32(result[4*i:], math.Float32bits(v))
			}
			if err := c.Run(); err != nil || c.xmm[0] != result || c.flags != 0x202 {
				t.Fatalf("prefix %x op %x: %x want %x %v", prefix, op, c.xmm[0], result, err)
			}
		}
	}
}

func TestPackedUnsignedByteExtrema(t *testing.T) {
	for op, want := range map[byte][16]byte{
		0xda: {0x7f, 0, 0x80, 42, 15: 1},
		0xde: {0xff, 0xff, 0x81, 42, 15: 0xfe},
	} {
		for _, modRM := range []byte{0xc1, 0x07} {
			mem := make(code, 32)
			copy(mem, code{0x66, 0x0f, op, modRM, 0x0f, 5})
			c := New(mem, 0, 0, 2)
			c.Regs[RDI], c.flags = 16, 0x247
			c.xmm[0] = [16]byte{0xff, 0, 0x80, 42, 15: 0xfe}
			c.xmm[1] = [16]byte{0x7f, 0xff, 0x81, 42, 15: 1}
			copy(mem[16:], c.xmm[1][:])
			if err := c.Run(); err != nil || c.xmm[0] != want || !bytes.Equal(mem[16:], c.xmm[1][:]) || c.flags != 0x247 {
				t.Fatalf("opcode %x: %x %v", op, c.xmm[0], err)
			}
		}
	}
}

func TestPackedAndNot(t *testing.T) {
	c := New(code{0x66, 0x44, 0x0f, 0xdf, 0xc7, 0x0f, 5}, 0, 0, 2)
	c.xmm[8] = [16]byte{0xf0, 0xff, 15: 0x0f}
	c.xmm[7] = [16]byte{0x5a, 0xff, 15: 0x81}
	if err := c.Run(); err != nil || c.xmm[8] != [16]byte{0x0a, 15: 0x80} || c.flags != 0x202 {
		t.Fatalf("pandn: xmm8=%x err=%v", c.xmm[8], err)
	}
}

func TestPackedByteMask(t *testing.T) {
	c := New(code{0x66, 0x0f, 0x74, 0xc8, 0x66, 0x0f, 0xd7, 0xd1, 0x0f, 5}, 0, 0, 3)
	copy(c.xmm[0][:], "abcdefghijklmnop")
	copy(c.xmm[1][:], "aBCDEFGHiJKLMNOp")
	c.flags, c.Regs[RDX] = 0x247, ^uint64(0)
	want := [16]byte{0: 255, 8: 255, 15: 255}
	if err := c.Run(); err != nil || c.xmm[1] != want || c.Regs[RDX] != 0x8101 || c.flags != 0x247 {
		t.Fatalf("byte mask: %x %#x %v", c.xmm[1], c.Regs[RDX], err)
	}
	c = New(code{0x66, 0x0f, 0xd7, 0xd1, 0x0f, 5}, 0, 0, 2)
	c.xmm[1] = [16]byte{1, 127, 128, 129}
	if err := c.Run(); err != nil || c.Regs[RDX] != 12 {
		t.Fatalf("sign bits: %#x %v", c.Regs[RDX], err)
	}
}

func TestInsertWord(t *testing.T) {
	// 使用 PostgreSQL 中的指令编码，让非对齐源恰好剩两个可读字节。
	mem := code{0x66, 0x0f, 0xc4, 0x01, 0, 0x0f, 5, 'a', 'b'}
	c := New(mem, 0, 0, 2)
	c.Regs[RCX], c.flags = 7, 0x247
	copy(c.xmm[0][:], "0123456789ABCDEF")
	if err := c.Run(); err != nil || string(c.xmm[0][:]) != "ab23456789ABCDEF" || c.flags != 0x247 {
		t.Fatalf("pinsrw memory: xmm0=%x flags=%x err=%v", c.xmm[0], c.flags, err)
	}

	c = New(mem, 0, 0, 2)
	c.Regs[RCX], c.flags = 8, 0x247
	copy(c.xmm[0][:], "0123456789ABCDEF")
	if err := c.Run(); !errors.Is(err, io.EOF) || c.IP != 0 || string(c.xmm[0][:]) != "0123456789ABCDEF" || c.flags != 0x247 {
		t.Fatalf("pinsrw fault: ip=%x xmm0=%x flags=%x err=%v", c.IP, c.xmm[0], c.flags, err)
	}

	c = New(code{0x66, 0x45, 0x0f, 0xc4, 0xc1, 0xff, 0x0f, 5}, 0, 0, 2)
	c.Regs[R9] = 0xdeadbeef6261
	copy(c.xmm[8][:], "0123456789ABCDEF")
	if err := c.Run(); err != nil || string(c.xmm[8][:]) != "0123456789ABCDab" || c.Regs[R9] != 0xdeadbeef6261 {
		t.Fatalf("pinsrw register: xmm8=%x r9=%x err=%v", c.xmm[8], c.Regs[R9], err)
	}
}

func TestExtractWord(t *testing.T) {
	mem := code{
		0x66, 0x0f, 0xc5, 0xc0, 1, // pextrw eax,xmm0,1
		0x66, 0x45, 0x0f, 0xc5, 0xc1, 0xff, // pextrw r8d,xmm9,255
		0x0f, 5,
	}
	c := New(mem, 0, 0, 3)
	c.Regs[RAX], c.Regs[R8], c.flags = ^uint64(0), ^uint64(0), 0x247
	copy(c.xmm[0][:], "01a\xff456789abcdef")
	copy(c.xmm[9][:], "ABCDEFGHIJKLMNOP")
	before := c.xmm
	if err := c.Run(); err != nil || c.Regs[RAX] != 0xff61 || c.Regs[R8] != 0x504f || c.xmm != before || c.flags != 0x247 {
		t.Fatalf("pextrw: rax=%x r8=%x flags=%x err=%v", c.Regs[RAX], c.Regs[R8], c.flags, err)
	}
}

func TestExtractWordToMemory(t *testing.T) {
	mem := code{0x66, 0x0f, 0x3a, 0x15, 0x07, 3, 0x0f, 5, 42, 0, 0}
	c := New(mem, 0, 0, 2)
	c.Regs[RDI] = 9
	copy(c.xmm[0][:], "0123456789abcdef")
	if err := c.Run(); err != nil || string(mem[8:]) != "*67" {
		t.Fatalf("pextrw memory: %x err=%v", mem, err)
	}
	c = New(mem, 0, 0, 1)
	c.Regs[RDI] = 10
	if err := c.Run(); !errors.Is(err, io.EOF) || c.IP != 0 || string(mem[8:]) != "*67" {
		t.Fatalf("pextrw fault: ip=%x memory=%x err=%v", c.IP, mem, err)
	}
}

func TestUnpackFloats(t *testing.T) {
	for _, tc := range []struct {
		op   code
		want string
	}{
		{code{0x0f, 0x14, 0xc1}, "0123abcd4567efgh"},
		{code{0x0f, 0x14, 0x07}, "0123abcd4567efgh"},
		{code{0x0f, 0x14, 0xc0}, "0123012345674567"},
		{code{0x66, 0x0f, 0x14, 0xc0}, "0123456701234567"},
		{code{0x66, 0x0f, 0x14, 0xc1}, "01234567abcdefgh"},
		{code{0x66, 0x0f, 0x14, 0x07}, "01234567abcdefgh"},
		{code{0x66, 0x0f, 0x15, 0xc0}, "89ABCDEF89ABCDEF"},
		{code{0x66, 0x0f, 0x15, 0xc1}, "89ABCDEFijklmnop"},
		{code{0x66, 0x0f, 0x15, 0x07}, "89ABCDEFijklmnop"},
	} {
		b := make(code, 32)
		copy(b, tc.op)
		copy(b[len(tc.op):], code{0x0f, 5})
		c := New(b, 0, 0, 2)
		c.Regs[RDI] = 16
		copy(c.xmm[0][:], "0123456789ABCDEF")
		copy(c.xmm[1][:], "abcdefghijklmnop")
		copy(b[16:], c.xmm[1][:])
		if err := c.Run(); err != nil || string(c.xmm[0][:]) != tc.want || c.flags != 0x202 {
			t.Fatalf("unpack %x: %q, %v", tc.op, c.xmm[0], err)
		}
	}
}

func TestPackedUnpack(t *testing.T) {
	for op, want := range map[byte]string{
		0x60: "0a1b2c3d4e5f6g7h", 0x68: "8i9jAkBlCmDnEoFp",
		0x61: "01ab23cd45ef67gh", 0x69: "89ijABklCDmnEFop",
		0x62: "0123abcd4567efgh", 0x6a: "89ABijklCDEFmnop",
		0x6c: "01234567abcdefgh", 0x6d: "89ABCDEFijklmnop",
	} {
		c := New(code{0x66, 0x0f, op, 0xc1, 0x0f, 5}, 0, 0, 2)
		copy(c.xmm[0][:], "0123456789ABCDEF")
		copy(c.xmm[1][:], "abcdefghijklmnop")
		if err := c.Run(); err != nil || string(c.xmm[0][:]) != want || c.flags != 0x202 {
			t.Errorf("%x: %q, %v", op, c.xmm[0], err)
		}
	}
}

func TestPackedSignedGreaterDwords(t *testing.T) {
	for _, modRM := range []byte{0xc8, 0x0f} { // xmm1, xmm0 或 [rdi]
		mem := make(code, 32)
		copy(mem, code{0x66, 0x0f, 0x66, modRM})
		c := New(mem, 0, 0, 1)
		c.Regs[RDI], c.flags = 16, 0x247
		for i, pair := range [][2]int32{{0, -1}, {math.MinInt32, 0}, {7, 7}, {-1, -2}} {
			binary.LittleEndian.PutUint32(c.xmm[1][4*i:], uint32(pair[0]))
			binary.LittleEndian.PutUint32(c.xmm[0][4*i:], uint32(pair[1]))
		}
		copy(mem[16:], c.xmm[0][:])
		want := [16]byte{0xff, 0xff, 0xff, 0xff, 12: 0xff, 0xff, 0xff, 0xff}
		if err := c.Run(); !errors.Is(err, ErrLimit) || c.xmm[1] != want || c.flags != 0x247 || !bytes.Equal(mem[16:], c.xmm[0][:]) {
			t.Fatalf("pcmpgtd %x: %x, %v", modRM, c.xmm[1], err)
		}
	}
}

func TestScalarMath(t *testing.T) {
	for op, want := range map[byte]float64{0x58: 4.5, 0x5c: 1.5, 0x59: 4.5, 0x5e: 2} {
		c := New(code{0xf2, 0x0f, op, 0xc1, 0x0f, 5}, 0, 0, 2)
		binary.LittleEndian.PutUint64(c.xmm[0][:], math.Float64bits(3))
		binary.LittleEndian.PutUint64(c.xmm[1][:], math.Float64bits(1.5))
		c.xmm[0][15] = 42
		if err := c.Run(); err != nil || c.xmm[0][15] != 42 || binary.LittleEndian.Uint64(c.xmm[0][:]) != math.Float64bits(want) {
			t.Errorf("%x: %x, %v", op, c.xmm[0], err)
		}
	}
	for _, tc := range []struct {
		v    float64
		want uint64
	}{
		{-2.75, 0xfffffffe}, {math.NaN(), 1 << 31}, {1 << 31, 1 << 31}, {42.125, 42},
	} {
		c := New(code{0xf2, 0x0f, 0x2c, 0xc0, 0x0f, 5}, 0, 0, 2)
		binary.LittleEndian.PutUint64(c.xmm[0][:], math.Float64bits(tc.v))
		if err := c.Run(); err != nil || c.Regs[RAX] != tc.want {
			t.Errorf("%v: %x %v", tc, c.Regs[RAX], err)
		}
	}
}

func TestScalarComparison(t *testing.T) {
	for _, tc := range []struct {
		v     float64
		flags uint64
	}{
		{math.NaN(), 0x247}, {-0.5, 0x203}, {0, 0x242}, {1, 0x202},
	} {
		c := New(code{0x66, 0x0f, 0x2e, 0xc1, 0x0f, 5}, 0, 0, 2)
		c.flags = 0xad7
		binary.LittleEndian.PutUint64(c.xmm[0][:], math.Float64bits(tc.v))
		if err := c.Run(); err != nil || c.flags != tc.flags {
			t.Errorf("%v: %x %v", tc, c.flags, err)
		}
		for _, op := range []byte{0x2e, 0x2f} {
			c = New(code{0x0f, op, 0x07, 0x0f, 5, 0, 0, 0, 0}, 0, 0, 2)
			c.flags, c.Regs[RDI] = 0xad7, 5
			binary.LittleEndian.PutUint32(c.xmm[0][:], math.Float32bits(float32(tc.v)))
			c.xmm[0][7] = 0xff
			before := c.xmm[0]
			if err := c.Run(); err != nil || c.flags != tc.flags || c.xmm[0] != before {
				t.Errorf("single comparison %x %v: %x %v", op, tc, c.flags, err)
			}
		}
	}
}

func TestTruncatePackedSingles(t *testing.T) {
	for _, tc := range []struct {
		input [4]float32
		want  [4]int32
	}{
		{[4]float32{-2.75, 3.99, -0.5, 2147483520}, [4]int32{-2, 3, 0, 2147483520}},
		{[4]float32{1 << 31, -2147483904, 42, float32(math.Inf(1))},
			[4]int32{math.MinInt32, math.MinInt32, 42, math.MinInt32}},
		{[4]float32{float32(math.NaN()), -1 << 31, 0.9, -1.5}, [4]int32{math.MinInt32, math.MinInt32, 0, -1}},
	} {
		for _, modRM := range []byte{0xc0, 0xc1, 0x07} {
			mem := make(code, 32)
			copy(mem, code{0xf3, 0x0f, 0x5b, modRM, 0x0f, 5})
			c := New(mem, 0, 0, 2)
			c.Regs[RDI], c.flags = 16, 0x247
			var want [16]byte
			for i, v := range tc.input {
				binary.LittleEndian.PutUint32(mem[16+4*i:], math.Float32bits(v))
				binary.LittleEndian.PutUint32(want[4*i:], uint32(tc.want[i]))
			}
			copy(c.xmm[1][:], mem[16:])
			if modRM == 0xc0 {
				c.xmm[0] = c.xmm[1]
			}
			if err := c.Run(); err != nil || c.xmm[0] != want || !bytes.Equal(c.xmm[1][:], mem[16:]) || c.flags != 0x247 {
				t.Fatalf("cvttps2dq %x (%v): xmm0=%x flags=%x err=%v", modRM, tc.input, c.xmm[0], c.flags, err)
			}
		}
	}
}

func TestTruncatePackedSinglesFault(t *testing.T) {
	mem := make(code, 31)
	copy(mem, code{0xf3, 0x0f, 0x5b, 0x07})
	c := New(mem, 0, 0, 1)
	c.Regs[RDI] = 16
	copy(c.xmm[0][:], "0123456789abcdef")
	if err := c.Run(); !errors.Is(err, io.EOF) || c.IP != 0 || string(c.xmm[0][:]) != "0123456789abcdef" {
		t.Fatalf("cvttps2dq fault: ip=%x xmm0=%x err=%v", c.IP, c.xmm[0], err)
	}
}

func TestRoundDoubleToInteger(t *testing.T) {
	for _, tc := range []struct {
		value          float64
		want32, want64 uint64
	}{
		{2.5, 2, 2},
		{3.5, 4, 4},
		{-2.5, 0xfffffffe, ^uint64(1)},
		{-2.75, 0xfffffffd, ^uint64(2)},
		{2147483647.5, 1 << 31, 1 << 31},
		{1 << 32, 1 << 31, 1 << 32},
		{math.Nextafter(1<<63, 0), 1 << 31, 1<<63 - 1024},
		{1 << 63, 1 << 31, 1 << 63},
		{math.Inf(-1), 1 << 31, 1 << 63},
		{math.NaN(), 1 << 31, 1 << 63},
	} {
		mem := make(code, 19)
		copy(mem, code{0xf2, 0x48, 0x0f, 0x2d, 0xc0, 0xf2, 0x0f, 0x2d, 0x3e, 0x0f, 5})
		c := New(mem, 0, 0, 3)
		c.Regs[RSI], c.Regs[RDI], c.flags = 11, ^uint64(0), 0x247
		binary.LittleEndian.PutUint64(mem[11:], math.Float64bits(tc.value))
		copy(c.xmm[0][:], mem[11:])
		c.xmm[0][15] = 0xff
		before := c.xmm[0]
		if err := c.Run(); err != nil || c.Regs[RAX] != tc.want64 || c.Regs[RDI] != tc.want32 || c.flags != 0x247 || c.xmm[0] != before {
			t.Fatalf("cvtsd2si %g: %x %x %v", tc.value, c.Regs[RAX], c.Regs[RDI], err)
		}
	}
	mem := make(code, 12)
	copy(mem, code{0xf2, 0x48, 0x0f, 0x2d, 0x06})
	c := New(mem, 0, 0, 1)
	c.Regs[RSI], c.Regs[RAX] = 5, 99
	if err := c.Run(); !errors.Is(err, io.EOF) || c.Regs[RAX] != 99 || c.IP != 0 {
		t.Fatalf("short cvtsd2si: ip=%x rax=%x err=%v", c.IP, c.Regs[RAX], err)
	}
}

func TestTruncateSingleToInteger(t *testing.T) {
	for _, tc := range []struct {
		value          float32
		want32, want64 uint64
	}{
		{-2.75, 0xfffffffe, 0xfffffffffffffffe},
		{1 << 32, 1 << 31, 1 << 32},
		{1 << 63, 1 << 31, 1 << 63},
		{float32(math.NaN()), 1 << 31, 1 << 63},
	} {
		mem := code{0xf3, 0x48, 0x0f, 0x2c, 0xf9, 0xf3, 0x0f, 0x2c, 0x06, 0x0f, 5, 0, 0, 0, 0}
		c := New(mem, 0, 0, 3)
		c.Regs[RSI], c.Regs[RAX] = 11, ^uint64(0)
		binary.LittleEndian.PutUint32(mem[11:], math.Float32bits(tc.value))
		copy(c.xmm[1][:], mem[11:])
		c.xmm[1][7] = 0xff
		if err := c.Run(); err != nil || c.Regs[RDI] != tc.want64 || c.Regs[RAX] != tc.want32 || c.flags != 0x202 {
			t.Fatalf("cvttss2si %g: %x %x %v", tc.value, c.Regs[RDI], c.Regs[RAX], err)
		}
	}
}

func TestConvertDoubleToSingle(t *testing.T) {
	for _, modRM := range []byte{0xc0, 0x07} {
		mem := code{0xf2, 0x0f, 0x5a, modRM, 0x0f, 5, 0, 0, 0, 0, 0, 0, 0, 0}
		c := New(mem, 0, 0, 2)
		c.Regs[RDI] = 6
		binary.LittleEndian.PutUint64(mem[6:], math.Float64bits(-1.25))
		copy(c.xmm[0][:], mem[6:])
		c.xmm[0][15] = 0xfe
		want := c.xmm[0]
		binary.LittleEndian.PutUint32(want[:], math.Float32bits(-1.25))
		if err := c.Run(); err != nil || c.xmm[0] != want || c.flags != 0x202 {
			t.Fatalf("cvtsd2ss: %x %v", c.xmm[0], err)
		}
	}
}

func TestScalarSingle(t *testing.T) {
	b := make(code, 36)
	copy(b, code{
		0xf3, 0x0f, 0x2a, 0xc0, // cvtsi2ss xmm0,eax
		0xf3, 0x48, 0x0f, 0x2a, 0xc9, // cvtsi2ss xmm1,rcx
		0xf3, 0x0f, 0x5e, 0x07, // divss xmm0,[rdi]
		0xf3, 0x0f, 0x5a, 0xd0, // cvtss2sd xmm2,xmm0
		0x0f, 5,
	})
	binary.LittleEndian.PutUint32(b[32:], math.Float32bits(3))
	c := New(b, 0, 0, 5)
	c.Regs[RAX], c.Regs[RCX], c.Regs[RDI] = 0xffffffff, 1<<33, 32
	c.xmm[0][4], c.xmm[1][4], c.xmm[2][8] = 3, 4, 5
	want := float32(-1.0 / 3)
	if err := c.Run(); err != nil || c.xmm[0][4] != 3 || c.xmm[1][4] != 4 || c.xmm[2][8] != 5 ||
		binary.LittleEndian.Uint32(c.xmm[0][:]) != math.Float32bits(want) ||
		binary.LittleEndian.Uint32(c.xmm[1][:]) != math.Float32bits(1<<33) ||
		binary.LittleEndian.Uint64(c.xmm[2][:]) != math.Float64bits(float64(want)) || c.flags != 0x202 {
		t.Fatalf("scalar single %x, %v", c.xmm[:3], err)
	}
}

func TestScalarSingleMin(t *testing.T) {
	testScalarSingleExtrema(t, 0x5d)
}

func TestScalarSingleMax(t *testing.T) {
	testScalarSingleExtrema(t, 0x5f)
}

func testScalarSingleExtrema(t *testing.T, op byte) {
	const negativeZero = 1 << 31
	const signalingNaN = 0x7f800042
	const quietNaN = 0xffc00031
	one, minusTwo := math.Float32bits(1), math.Float32bits(-2)
	for _, tc := range []struct{ a, b, minimum, maximum uint32 }{
		{minusTwo, one, minusTwo, one}, {one, minusTwo, minusTwo, one},
		{0, negativeZero, negativeZero, negativeZero}, {negativeZero, 0, 0, 0},
		{signalingNaN, one, one, one}, {one, signalingNaN, signalingNaN, signalingNaN},
		{quietNaN, signalingNaN, signalingNaN, signalingNaN}, {one, quietNaN, quietNaN, quietNaN},
		{0x80000001, 0, 0x80000001, 0}, {0x7f800000, one, one, 0x7f800000},
	} {
		result := tc.minimum
		if op == 0x5f {
			result = tc.maximum
		}
		for _, modRM := range []byte{0xe1, 0x27} { // xmm4,xmm1 或 xmm4,[rdi]
			mem := make(code, 11)
			copy(mem, code{0xf3, 0x0f, op, modRM, 0x0f, 5})
			c := New(mem, 0, 0, 2)
			c.Regs[RDI], c.flags = 7, 0x247
			binary.LittleEndian.PutUint32(c.xmm[4][:], tc.a)
			copy(c.xmm[4][4:], "abcdefghijkl")
			if modRM == 0xe1 {
				binary.LittleEndian.PutUint32(c.xmm[1][:], tc.b)
			} else {
				binary.LittleEndian.PutUint32(mem[7:], tc.b)
			}
			want := c.xmm
			binary.LittleEndian.PutUint32(want[4][:], result)
			if err := c.Run(); err != nil || c.xmm != want || c.flags != 0x247 {
				t.Fatalf("opcode %x modrm %x (%x, %x): xmm4=%x flags=%x err=%v", op, modRM, tc.a, tc.b, c.xmm[4], c.flags, err)
			}
		}
	}
	mem := code{0xf3, 0x0f, op, 0x27, 0x0f, 5, 1, 2, 3}
	c := New(mem, 0, 0, 2)
	c.Regs[RDI], c.flags = 6, 0x247
	copy(c.xmm[4][:], "0123456789abcdef")
	before := c.xmm
	if err := c.Run(); !errors.Is(err, io.EOF) || c.IP != 0 || c.xmm != before || c.flags != 0x247 {
		t.Fatalf("short operand for opcode %x: ip=%d xmm4=%x flags=%x err=%v", op, c.IP, c.xmm[4], c.flags, err)
	}
}

func TestSquareRootScalarDouble(t *testing.T) {
	for _, tc := range []struct{ input, want uint64 }{
		{math.Float64bits(6.25), math.Float64bits(2.5)},
		{math.Float64bits(2), 0x3ff6a09e667f3bcd},
		{1 << 63, 1 << 63},
		{math.Float64bits(-1), 0xfff8000000000000},
		{0x7ff0000000000042, 0x7ff8000000000042},
	} {
		for _, modRM := range []byte{0xc0, 0xc1, 0x07} {
			mem := make(code, 15)
			copy(mem, code{0xf2, 0x0f, 0x51, modRM, 0x0f, 5})
			c := New(mem, 0, 0, 2)
			c.Regs[RDI], c.flags = 7, 0x247
			binary.LittleEndian.PutUint64(mem[7:], tc.input)
			copy(c.xmm[0][8:], "abcdefgh")
			copy(c.xmm[1][:], mem[7:])
			if modRM == 0xc0 {
				copy(c.xmm[0][:], mem[7:])
			}
			want := c.xmm
			binary.LittleEndian.PutUint64(want[0][:], tc.want)
			if err := c.Run(); err != nil || c.xmm != want || c.flags != 0x247 {
				t.Fatalf("sqrtsd %x (%x): xmm0=%x flags=%x err=%v", modRM, tc.input, c.xmm[0], c.flags, err)
			}
		}
	}
}

func TestScalarDoubleMinMax(t *testing.T) {
	const negativeZero = 1 << 63
	const signalingNaN = 0x7ff0000000000042
	one, minusTwo := math.Float64bits(1), math.Float64bits(-2)
	for _, tc := range []struct{ a, b, minimum, maximum uint64 }{
		{minusTwo, one, minusTwo, one}, {one, minusTwo, minusTwo, one},
		{0, negativeZero, negativeZero, negativeZero}, {negativeZero, 0, 0, 0},
		{signalingNaN, one, one, one}, {one, signalingNaN, signalingNaN, signalingNaN},
	} {
		for _, test := range []struct {
			op  code
			low uint64
		}{
			{code{0xf2, 0x0f, 0x5d, 0xca}, tc.minimum},
			{code{0xf2, 0x0f, 0x5d, 0x0f}, tc.minimum},
			{code{0xf2, 0x0f, 0x5f, 0xca}, tc.maximum},
			{code{0xf2, 0x0f, 0x5f, 0x8d, 0x18, 0xff, 0xff, 0xff}, tc.maximum},
		} {
			mem := make(code, 19)
			copy(mem, test.op)
			copy(mem[len(test.op):], code{0x0f, 5})
			c := New(mem, 0, 0, 2)
			c.Regs[RDI], c.Regs[RBP], c.flags = 11, 11+232, 0x247
			binary.LittleEndian.PutUint64(c.xmm[1][:], tc.a)
			copy(c.xmm[1][8:], "ABCDEFGH")
			binary.LittleEndian.PutUint64(mem[11:], tc.b)
			copy(c.xmm[2][:], mem[11:])
			want := c.xmm
			binary.LittleEndian.PutUint64(want[1][:], test.low)
			if err := c.Run(); err != nil || c.xmm != want || c.flags != 0x247 {
				t.Fatalf("min/max %x (%x, %x): xmm1=%x flags=%x err=%v", test.op, tc.a, tc.b, c.xmm[1], c.flags, err)
			}
		}
	}
}

func TestScalarDouble(t *testing.T) {
	b := make(code, 64)
	copy(b, code{
		0xf2, 0x0f, 0x2a, 0xc0, // cvtsi2sd xmm0,eax
		0xf2, 0x48, 0x0f, 0x2a, 0xc9, // cvtsi2sd xmm1,rcx
		0xf2, 0x0f, 0x5e, 0xc1, // divsd xmm0,xmm1
		0xf2, 0x0f, 0x11, 0x07, // movsd [rdi],xmm0
		0xf2, 0x0f, 0x10, 0x17, // movsd xmm2,[rdi]
		0x0f, 0x16, 0x17, // movhps xmm2,[rdi]
		0x0f, 0x17, 0x57, 8, // movhps [rdi+8],xmm2
		0x0f, 5,
	})
	c := New(b, 0, 0, 8)
	c.Regs[RAX], c.Regs[RCX], c.Regs[RDI] = 0xfffffffd, 1<<33, 48
	c.xmm[0][15] = 42
	want := math.Float64bits(-3.0 / (1 << 33))
	if err := c.Run(); err != nil || c.xmm[0][15] != 42 || binary.LittleEndian.Uint64(b[48:]) != want || binary.LittleEndian.Uint64(b[56:]) != want {
		t.Fatalf("scalar result %x, %v", b[48:], err)
	}
}

func TestDoubleLanes(t *testing.T) {
	b := make(code, 48)
	copy(b, code{0x66, 0x0f, 0x28, 0x00, 0x66, 0x0f, 0xc6, 0xc0, 1, 0x66, 0x0f, 0x57, 0xc1, 0x0f, 5})
	copy(b[32:], "ABCDEFGHabcdefgh")
	c := New(b, 0, 0, 4)
	c.Regs[RAX], c.xmm[1][0] = 32, 32
	if err := c.Run(); err != nil || string(c.xmm[0][:]) != "AbcdefghABCDEFGH" {
		t.Fatalf("double lanes %x, %v", c.xmm[0], err)
	}
}

func TestSetParityAfterCompare(t *testing.T) {
	for _, tc := range []struct {
		input float64
		want  uint64
	}{{0, 1}, {-1, 1}, {math.NaN(), 0}} {
		c := New(code{0x66, 0x0f, 0x2e, 0xc1, 0x0f, 0x9b, 0xc2, 0x0f, 0x9a, 0xc0, 0x0f, 5}, 0, 0, 4)
		binary.LittleEndian.PutUint64(c.xmm[0][:], math.Float64bits(tc.input))
		c.Regs[RDX], c.Regs[RAX] = 0xabff, 0xcdff
		if err := c.Run(); err != nil || c.Regs[RDX] != 0xab00|tc.want || c.Regs[RAX] != 0xcd00|(1-tc.want) ||
			(c.flags&4 == 0) != (tc.want == 1) {
			t.Errorf("setnp/setp after comparing %v: rdx %x rax %x flags %x, %v", tc.input, c.Regs[RDX], c.Regs[RAX], c.flags, err)
		}
	}
}

func TestScalarComparisonMask(t *testing.T) {
	for _, tc := range []struct {
		value float64
		mask  byte
	}{
		{-1, 0x96}, {0, 0xa5}, {1, 0xf0}, {math.NaN(), 0x78},
	} {
		for predicate := byte(0); predicate < 8; predicate++ {
			c := New(code{0xf2, 0x0f, 0xc2, 0xc1, predicate, 0x0f, 5}, 0, 0, 2)
			c.xmm[0][15] = 0x42
			binary.LittleEndian.PutUint64(c.xmm[0][:], math.Float64bits(tc.value))
			var want uint64
			if tc.mask&(1<<predicate) != 0 {
				want = ^uint64(0)
			}
			if err := c.Run(); err != nil || binary.LittleEndian.Uint64(c.xmm[0][:]) != want || c.xmm[0][15] != 0x42 || c.flags != 0x202 {
				t.Errorf("cmpsd %v predicate %d: %x %v", tc.value, predicate, c.xmm[0], err)
			}
			c = New(code{0xf3, 0x0f, 0xc2, 0xc2, predicate, 0x0f, 5}, 0, 0, 2)
			c.xmm[0][4], c.xmm[0][15] = 0x43, 0x42
			binary.LittleEndian.PutUint32(c.xmm[0][:], math.Float32bits(float32(tc.value)))
			if err := c.Run(); err != nil || binary.LittleEndian.Uint32(c.xmm[0][:]) != uint32(want) ||
				c.xmm[0][4] != 0x43 || c.xmm[0][15] != 0x42 || c.flags != 0x202 {
				t.Errorf("cmpss %v predicate %d: %x %v", tc.value, predicate, c.xmm[0], err)
			}
		}
	}
}

func TestAndPackedSingles(t *testing.T) {
	c := New(code{0x0f, 0x54, 0xc8, 0x0f, 5}, 0, 0, 2)
	c.xmm[0] = [16]byte{0x0f, 0xff, 0x80, 15: 0x1f}
	c.xmm[1] = [16]byte{0xf0, 0x4a, 0xff, 15: 0x81}
	if err := c.Run(); err != nil || c.xmm[1] != [16]byte{0, 0x4a, 0x80, 15: 1} || c.flags != 0x202 {
		t.Fatalf("andps: %x %v", c.xmm[1], err)
	}
}

func TestSelectPackedSingles(t *testing.T) {
	c := New(code{0x0f, 0x54, 0xc8, 0x0f, 0x55, 0xc2, 0x0f, 0x56, 0xc1, 0x0f, 5}, 0, 0, 4)
	c.xmm[0] = [16]byte{0x0f, 0xff, 0x80, 15: 0x1f}
	c.xmm[1] = [16]byte{0xf0, 0x4a, 0xff, 15: 0x81}
	c.xmm[2] = [16]byte{0x5a, 0xff, 0x04, 15: 0xe0}
	if err := c.Run(); err != nil || c.xmm[0] != [16]byte{0x50, 0x4a, 0x84, 15: 0xe1} || c.flags != 0x202 {
		t.Fatalf("andps/andnps/orps: %x %v", c.xmm[0], err)
	}
}

func TestShuffleLowWords(t *testing.T) {
	for _, tc := range []struct {
		imm  byte
		want string
	}{
		{0, "0101010189ABCDEF"}, {0x1b, "6745230189ABCDEF"}, {0xe4, "0123456789ABCDEF"},
	} {
		for _, src := range []byte{0xc0, 0x07} {
			b := make(code, 32)
			copy(b, code{0xf2, 0x0f, 0x70, src, tc.imm, 0x0f, 5})
			c := New(b, 0, 0, 2)
			c.Regs[RDI] = 16
			if src == 0xc0 {
				copy(c.xmm[0][:], "0123456789ABCDEF")
			} else {
				copy(b[16:], "0123456789ABCDEF")
			}
			if err := c.Run(); err != nil || string(c.xmm[0][:]) != tc.want || c.flags != 0x202 {
				t.Fatalf("pshuflw %x: %q %v", tc.imm, c.xmm[0], err)
			}
		}
	}
}

func TestShuffleSingles(t *testing.T) {
	for _, tc := range []struct {
		modRM, imm byte
		want       string
	}{
		{0xc2, 0, "01230123abcdabcd"},
		{0xc2, 0x1b, "CDEF89ABefghabcd"},
		{0xc0, 0x01, "4567012301230123"},
	} {
		c := New(code{0x0f, 0xc6, tc.modRM, tc.imm, 0x0f, 5}, 0, 0, 2)
		copy(c.xmm[0][:], "0123456789ABCDEF")
		copy(c.xmm[2][:], "abcdefghijklmnop")
		if err := c.Run(); err != nil || string(c.xmm[0][:]) != tc.want || string(c.xmm[2][:]) != "abcdefghijklmnop" || c.flags != 0x202 {
			t.Fatalf("shufps %+v: %q %v", tc, c.xmm[0], err)
		}
	}
}

func TestPackedWordProducts(t *testing.T) {
	c := New(code{0x66, 0x44, 0x0f, 0xe4, 0xf7, 0x66, 0x44, 0x0f, 0xd5, 0xff, 0x0f, 5}, 0, 0, 3)
	a := [16]byte{255, 255, 0, 128, 1, 0, 14: 255, 255}
	b := [16]byte{255, 255, 2, 0, 255, 255, 14: 0, 128}
	c.xmm[14], c.xmm[15], c.xmm[7] = a, a, b
	high := [16]byte{254, 255, 1, 14: 255, 127}
	low := [16]byte{1, 4: 255, 255, 15: 128}
	if err := c.Run(); err != nil || c.xmm[14] != high || c.xmm[15] != low || c.xmm[7] != b || c.flags != 0x202 {
		t.Fatalf("word products: high %x low %x source %x flags %x, %v", c.xmm[14], c.xmm[15], c.xmm[7], c.flags, err)
	}
}

func TestPackedArithmetic(t *testing.T) {
	for _, tc := range []struct {
		insn       code
		a, b, want [16]byte
	}{
		{code{0xd4, 0xc1}, [16]byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff}, [16]byte{1, 8: 2}, [16]byte{8: 2}},
		{code{0x76, 0xc1}, [16]byte{4: 1, 8: 2, 12: 3}, [16]byte{4: 1}, [16]byte{255, 255, 255, 255, 255, 255, 255, 255}},
		{code{0x54, 0xc1}, [16]byte{0xa5}, [16]byte{0xf0}, [16]byte{0xa0}},
		{code{0x55, 0xc1}, [16]byte{0xa5}, [16]byte{0xf0}, [16]byte{0x50}},
		{code{0x56, 0xc1}, [16]byte{0xa5}, [16]byte{0xf0}, [16]byte{0xf5}},
		{code{0xdb, 0xc1}, [16]byte{0xab, 15: 0xff}, [16]byte{0xf0, 15: 7}, [16]byte{0xa0, 15: 7}},
		{code{0xeb, 0xc1}, [16]byte{0x80}, [16]byte{7}, [16]byte{0x87}},
		{code{0xfe, 0xc1}, [16]byte{255, 255, 255, 255, 4}, [16]byte{2, 0, 0, 0, 5}, [16]byte{1, 0, 0, 0, 9}},
		{code{0x71, 0xd0, 8}, [16]byte{1, 2, 3, 4}, [16]byte{}, [16]byte{2, 0, 4}},
		{code{0x71, 0xf0, 8}, [16]byte{1, 2, 3, 4}, [16]byte{}, [16]byte{0, 1, 0, 3}},
		{code{0x72, 0xd0, 24}, [16]byte{3: 1, 7: 2}, [16]byte{}, [16]byte{1, 4: 2}},
		{code{0x72, 0xf0, 24}, [16]byte{1, 4: 2}, [16]byte{}, [16]byte{3: 1, 7: 2}},
		{code{0xd1, 0xc1}, [16]byte{0xff, 0xff}, [16]byte{16}, [16]byte{}},
		{code{0xf2, 0xc1}, [16]byte{1}, [16]byte{4: 1}, [16]byte{}},
		{code{0x73, 0xd8, 8}, [16]byte{8: 42, 15: 8}, [16]byte{}, [16]byte{42, 7: 8}},
		{code{0x73, 0xd8, 255}, [16]byte{15: 1}, [16]byte{}, [16]byte{}},
		{code{0x67, 0xc1}, [16]byte{255, 255, 255, 0, 0, 1}, [16]byte{1, 0, 0, 128, 255, 127}, [16]byte{0, 255, 255, 8: 1, 0, 255}},
	} {
		b := append(code{0x66, 0x0f}, tc.insn...)
		c := New(append(b, 0x0f, 5), 0, 0, 2)
		c.xmm[0], c.xmm[1] = tc.a, tc.b
		if err := c.Run(); err != nil || c.xmm[0] != tc.want || c.xmm[1] != tc.b || c.flags != 0x202 {
			t.Errorf("%x: %x, want %x, %v", b, c.xmm[0], tc.want, err)
		}
	}
}

func TestScalarSingleTransfer(t *testing.T) {
	mem := make(code, 37)
	copy(mem, code{
		0xf3, 0x0f, 0x11, 0x44, 0x24, 0x20, // movss [rsp+32],xmm0
		0xf3, 0x0f, 0x10, 0x0f, // movss xmm1,[rdi]
		0xf3, 0x0f, 0x10, 0xd1, // movss xmm2,xmm1
		0x0f, 5,
	})
	c := New(mem, 0, 1, 4)
	c.Regs[RDI], mem[32] = 33, 42
	copy(c.xmm[0][:], "0123456789abcdef")
	c.xmm[1][4], c.xmm[1][15] = 1, 2
	copy(c.xmm[2][:], "abcdefghijklmnop")
	if err := c.Run(); err != nil || mem[32] != 42 || string(mem[33:]) != "0123" ||
		c.xmm[1] != [16]byte{'0', '1', '2', '3'} || string(c.xmm[2][:]) != "0123efghijklmnop" || c.flags != 0x202 {
		t.Fatalf("movss: %x %x %x %v", mem, c.xmm[1], c.xmm[2], err)
	}
	c = New(code{0xf3, 0x0f, 0x10, 0x07}, 0, 0, 1)
	c.Regs[RDI], c.xmm[0][15] = 1, 42
	if err := c.Run(); !errors.Is(err, io.EOF) || c.IP != 0 || c.xmm[0][15] != 42 {
		t.Fatalf("short movss: %x %v", c.xmm[0], err)
	}
}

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

func TestMoveUnalignedPackedDouble(t *testing.T) {
	mem := make(code, 51)
	copy(mem, code{
		0x66, 0x41, 0x0f, 0x10, 0x46, 0x18, // movupd xmm0,[r14+24]
		0x66, 0x0f, 0x10, 0xd0, // movupd xmm2,xmm0
		0x66, 0x0f, 0x11, 0x17, // movupd [rdi],xmm2
		0x0f, 5,
	})
	copy(mem[35:], "0123456789abcdef")
	c := New(mem, 0, 0, 4)
	c.Regs[R14], c.Regs[RDI], c.flags = 11, 17, 0x247
	if err := c.Run(); err != nil || string(mem[17:33]) != "0123456789abcdef" ||
		c.xmm[0] != c.xmm[2] || c.flags != 0x247 || mem[16] != 0 || mem[33] != 0 {
		t.Fatalf("movupd: memory=%x xmm0=%x xmm2=%x err=%v", mem, c.xmm[0], c.xmm[2], err)
	}
	for _, ip := range []uint64{0, 10} {
		c := New(mem, ip, 0, 1)
		c.Regs[R14], c.Regs[RDI] = 12, 36
		before := bytes.Clone(mem)
		if err := c.Run(); !errors.Is(err, io.EOF) || c.IP != ip || c.xmm[0] != [16]byte{} || !bytes.Equal(mem, before) {
			t.Fatalf("movupd fault at %d: %v", ip, err)
		}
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

func TestNonTemporalStore(t *testing.T) {
	for _, tc := range []struct {
		addr uint64
		fail string
	}{{32, ""}, {33, "unaligned"}, {48, "vector write"}} {
		mem := make(code, 63)
		copy(mem, code{0x66, 0x0f, 0xe7, 0x47, 0xf0, 0x0f, 0xae, 0xf8, 0x0f, 5})
		c := New(mem, 0, 0, 3)
		c.Regs[RDI], c.flags = tc.addr+16, 0x247
		copy(c.xmm[0][:], "abcdefghijklmnop")
		want := bytes.Clone(mem)
		if tc.fail == "" {
			copy(want[tc.addr:], c.xmm[0][:])
		}
		err := c.Run()
		if tc.fail == "" && err != nil || tc.fail != "" && (err == nil || !strings.Contains(err.Error(), tc.fail) || c.IP != 0) ||
			!bytes.Equal(mem, want) || c.flags != 0x247 || string(c.xmm[0][:]) != "abcdefghijklmnop" {
			t.Fatalf("movntdq addr=%d ip=%x mem=%x err=%v", tc.addr, c.IP, mem, err)
		}
	}
}

func TestNarrowVectorAfterWideLoad(t *testing.T) {
	b := make(code, 32)
	copy(b, code{
		0xf3, 0x0f, 0x6f, 0x07, // movdqu xmm0,[rdi]
		0x66, 0x0f, 0x6e, 0x4f, 12, // movd xmm1,[rdi+12]
		0x0f, 5,
	})
	copy(b[16:], "abcdefghijklmnop")
	c := New(b, 0, 0, 3)
	c.Regs[RDI] = 16
	if err := c.Run(); err != nil || string(c.xmm[0][:]) != "abcdefghijklmnop" || c.xmm[1] != [16]byte{'m', 'n', 'o', 'p'} {
		t.Fatalf("wide=%x narrow=%x err=%v", c.xmm[0], c.xmm[1], err)
	}
}

func TestVectorDwords(t *testing.T) {
	c := New(code{0x66, 0x0f, 0x6e, 0x00}, 0, 0, 1)
	c.Regs[RAX], c.xmm[0][15] = 1, 42
	if err := c.Run(); !errors.Is(err, io.EOF) || c.IP != 0 || c.xmm[0][15] != 42 {
		t.Fatalf("truncated movd: %x, %v", c.xmm[0], err)
	}
	b := make(code, 57)
	copy(b, code{
		0x66, 0x0f, 0x6e, 0xd7, // movd xmm2,edi
		0x66, 0x0f, 0x6e, 0x0e, // movd xmm1,[rsi]
		0x66, 0x0f, 0x7e, 0xd0, // movd eax,xmm2
		0x66, 0x0f, 0x7e, 0x16, // movd [rsi],xmm2
		0x66, 0x0f, 0x62, 0xca, // punpckldq xmm1,xmm2
		0x66, 0x0f, 0x62, 0xc0, // punpckldq xmm0,xmm0
		0x0f, 5,
	})
	copy(b[53:], []byte{1, 2, 3, 4})
	c = New(b, 0, 0, 7)
	c.Regs[RSI], c.Regs[RDI], c.Regs[RAX] = 53, 0x12345678fedcba98, ^uint64(0)
	c.xmm[0] = [16]byte{1, 2, 3, 4, 5, 6, 7, 8, 9}
	c.xmm[1], c.xmm[2] = c.xmm[0], c.xmm[0]
	if err := c.Run(); err != nil {
		t.Fatal(err)
	}
	if c.Regs[RAX] != 0xfedcba98 || c.xmm[2] != [16]byte{0x98, 0xba, 0xdc, 0xfe} || !bytes.Equal(b[53:], c.xmm[2][:4]) {
		t.Fatalf("movd: rax=%x xmm2=%x mem=%x", c.Regs[RAX], c.xmm[2], b[53:])
	}
	if c.xmm[1] != [16]byte{1, 2, 3, 4, 0x98, 0xba, 0xdc, 0xfe} ||
		c.xmm[0] != [16]byte{1, 2, 3, 4, 1, 2, 3, 4, 5, 6, 7, 8, 5, 6, 7, 8} || c.flags != 0x202 {
		t.Fatalf("punpckldq: %x %x flags=%x", c.xmm[0], c.xmm[1], c.flags)
	}
}

func TestShuffleDwords(t *testing.T) {
	b := make(code, 32)
	copy(b, code{
		0x66, 0x0f, 0x70, 0xc0, 0x1b, // pshufd xmm0,xmm0,0x1b
		0x66, 0x44, 0x0f, 0x70, 0x00, 0xaa, // pshufd xmm8,[rax],0xaa
		0x0f, 5,
	})
	copy(b[16:], "abcdEFGHijklMNOP")
	c := New(b, 0, 0, 3)
	c.Regs[RAX] = 16
	copy(c.xmm[0][:], b[16:])
	if err := c.Run(); err != nil || string(c.xmm[0][:]) != "MNOPijklEFGHabcd" ||
		string(c.xmm[8][:]) != "ijklijklijklijkl" || c.flags != 0x202 {
		t.Fatalf("pshufd: %q %q flags=%x: %v", c.xmm[0], c.xmm[8], c.flags, err)
	}
	c = New(b[:31], 5, 0, 1)
	c.Regs[RAX], c.xmm[8][0] = 16, 42
	if err := c.Run(); !errors.Is(err, io.EOF) || c.IP != 5 || c.xmm[8][0] != 42 {
		t.Fatalf("truncated pshufd: %x, %v", c.xmm[8], err)
	}
}

func TestVectorWords(t *testing.T) {
	b := make(code, 65)
	copy(b, code{
		0x66, 0x48, 0x0f, 0x6e, 0xc7, // movq xmm0,rdi
		0x66, 0x0f, 0x6c, 0xc0, // punpcklqdq xmm0,xmm0
		0xf3, 0x0f, 0x7f, 0x06, // movdqu [rsi],xmm0
		0x66, 0x48, 0x0f, 0x7e, 0xc2, // movq rdx,xmm0
		0xf3, 0x0f, 0x7e, 0x0e, // movq xmm1,[rsi]
		0x0f, 0x05,
	})
	c := New(b, 0, 0, 6)
	c.xmm[1][15] = 255
	c.Regs[RSI], c.Regs[RDI] = 49, 0xfedcba9876543210
	if err := c.Run(); err != nil || c.Regs[RDX] != c.Regs[RDI] || !bytes.Equal(b[49:57], b[57:65]) ||
		!bytes.Equal(c.xmm[1][:8], b[49:57]) || c.xmm[1][15] != 0 {
		t.Fatalf("word transfer %x: %v", b[49:], err)
	}
}
