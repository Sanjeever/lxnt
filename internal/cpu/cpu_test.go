package cpu

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/Sanjeever/lxnt/internal/monotime"
)

type code []byte

func TestCWDE(t *testing.T) {
	for _, tc := range []struct{ before, after uint64 }{
		{0xffff0000, 0}, {0xdeadbeef7fff, 0x7fff}, {0x8000, 0xffff8000}, {0xffff, 0xffffffff},
	} {
		c := New(code{0x98, 0x0f, 5}, 0, 0, 2)
		c.Regs[RAX], c.flags = tc.before, 0x247
		if err := c.Run(); err != nil || c.Regs[RAX] != tc.after || c.flags != 0x247 {
			t.Fatalf("cwde %#x: %#x, flags %#x, %v", tc.before, c.Regs[RAX], c.flags, err)
		}
	}
}

func TestCBW(t *testing.T) {
	const upper = 0xabcd012345670000
	for _, tc := range []struct{ before, after uint64 }{
		{0xff00, 0}, {0x807f, 0x7f}, {0x0080, 0xff80}, {0x11ff, 0xffff},
	} {
		c := New(code{0x66, 0x98, 0x0f, 5}, 0, 0, 2)
		c.Regs[RAX], c.flags = upper|tc.before, 0x247
		if err := c.Run(); err != nil || c.Regs[RAX] != upper|tc.after || c.flags != 0x247 {
			t.Fatalf("cbw %#x: %#x, flags %#x, %v", tc.before, c.Regs[RAX], c.flags, err)
		}
	}
}

func (b code) Read(addr uint64, dst []byte) error {
	if addr > uint64(len(b)) || uint64(len(dst)) > uint64(len(b))-addr {
		return io.EOF
	}
	copy(dst, b[addr:])
	return nil
}

func (b code) Write(addr uint64, src []byte) error {
	if addr > uint64(len(b)) || uint64(len(src)) > uint64(len(b))-addr {
		return io.EOF
	}
	copy(b[addr:], src)
	return nil
}

func (b code) Fetch(ip uint64, dst []byte) (int, error) {
	if ip >= uint64(len(b)) {
		return 0, io.EOF
	}
	n := copy(dst, b[ip:])
	if n < len(dst) {
		return n, io.EOF
	}
	return n, nil
}

func TestResume(t *testing.T) {
	c := New(code{
		0x0f, 0x05, // syscall
		0x48, 0x83, 0xf8, 0xf7, // cmp rax,-9
		0x75, 0x02, // jne +2
		0x0f, 0x05,
		0x0f, 0x05,
	}, 0, 0x100, 4)
	if err := c.Run(); err != nil || c.IP != 2 || c.Regs[RCX] != 2 || c.Regs[RSP] != 0x100 {
		t.Fatalf("first stop: %+v, %v", c, err)
	}
	c.Regs[RAX] = ^uint64(8)
	if err := c.Run(); err != nil || c.IP != 10 || c.Regs[R11] != 0x246 {
		t.Fatalf("second stop: %+v, %v", c, err)
	}
	if err := c.Run(); !errors.Is(err, ErrLimit) {
		t.Fatalf("budget reset: %v", err)
	}
}

func TestByteSwap(t *testing.T) {
	c := New(code{0x41, 0x0f, 0xc8, 0x48, 0x0f, 0xc8, 0x0f, 5}, 0, 64, 3)
	c.Regs[R8], c.Regs[RAX], c.flags = 0xdeadbeef12345678, 0x0123456789abcdef, 0x247
	if err := c.Run(); err != nil || c.Regs[R8] != 0x78563412 || c.Regs[RAX] != 0xefcdab8967452301 || c.Regs[R11] != 0x247 {
		t.Fatalf("bswap registers %x: %v", c.Regs, err)
	}
}

func TestReplace(t *testing.T) {
	c := New(code{0x0f, 5}, 0, 64, 2)
	if err := c.Run(); err != nil {
		t.Fatal(err)
	}
	c.Regs[FSBase], c.xmm[3][5], c.flags = 1234, 42, 0
	c.Replace(code{0, 0x0f, 5}, 1, 128)
	if c.Regs != (Registers{RSP: 128}) || c.xmm != [16][16]byte{} || c.flags != 0x202 {
		t.Fatal("stale registers")
	}
	if err := c.Run(); err != nil || c.IP != 3 {
		t.Fatalf("new entry: %v", err)
	}
	if !errors.Is(c.Run(), ErrLimit) {
		t.Fatal("budget reset")
	}
}

func TestThreadQuantum(t *testing.T) {
	b := code{0xeb, 0xfe}
	c := New(b, 0, 0, 4097)
	child := c.Fork(code{0x0f, 5})
	if err := c.RunSlice(); err != ErrYield || c.IP != 0 {
		t.Fatalf("loop yield: %v", err)
	}
	if err := child.RunSlice(); err != nil || child.IP != 2 {
		t.Fatalf("worker syscall: %v", err)
	}
	if err := c.RunSlice(); !errors.Is(err, ErrLimit) {
		t.Fatalf("shared budget: %v", err)
	}
}

func TestForkBudget(t *testing.T) {
	parent := New(code{0x0f, 5, 0x0f, 5}, 0, 64, 3)
	parent.Regs[FSBase], parent.xmm[3][5] = 1234, 42
	if err := parent.Run(); err != nil {
		t.Fatal(err)
	}
	child := parent.Fork(code{0, 0, 0x90, 0x0f, 5})
	if child.Regs != parent.Regs || child.xmm != parent.xmm || child.flags != parent.flags {
		t.Fatal("child register state")
	}
	if err := child.Run(); err != nil || child.IP != 5 || parent.IP != 2 {
		t.Fatalf("forked execution: %v", err)
	}
	if err := parent.Run(); !errors.Is(err, ErrLimit) {
		t.Fatalf("parent budget: %v", err)
	}
}

func TestCPUID(t *testing.T) {
	for _, tc := range []struct{ leaf, a, b, c, d uint64 }{
		{0, 1, 0x544e584c, 0x726f7461, 0x6c756d45},
		{1, 0x600, 0, 0, 0x07808101}, {7, 0x600, 0, 0, 0x07808101},
		{0x80000000, 0x80000001, 0, 0, 0}, {0x80000001, 0, 0, 0, 1 << 29},
	} {
		c := New(code{0x0f, 0xa2}, 0, 0, 1)
		c.Regs = Registers{RAX: 1<<32 | tc.leaf, RBX: ^uint64(0), RCX: 42, RDX: 123}
		want := Registers{RAX: tc.a, RBX: tc.b, RCX: tc.c, RDX: tc.d}
		if err := c.Run(); !errors.Is(err, ErrLimit) || c.Regs != want || c.flags != 0x202 {
			t.Errorf("leaf %#x: %x, %v", tc.leaf, c.Regs, err)
		}
	}
}

func TestVirtualCPUVendor(t *testing.T) {
	b := code{0x0f, 0xa2}
	c := New(b, 0, 0, 1)
	c.IntelVendor = true
	child := c.Fork(b)
	child.Replace(b, 0, 0)
	if err := child.Run(); !errors.Is(err, ErrLimit) || child.Regs[RBX] != 0x756e6547 || child.Regs[RDX] != 0x49656e69 || child.Regs[RCX] != 0x6c65746e {
		t.Fatalf("vendor after exec: %x %v", child.Regs, err)
	}
	c = New(b, 0, 0, 1)
	c.IntelVendor, c.Regs[RAX] = true, 1
	if err := c.Run(); !errors.Is(err, ErrLimit) || c.Regs[RDX] != 0x07808101 || c.Regs[RCX] != 0 {
		t.Fatalf("unexpected CPU features: %x %v", c.Regs, err)
	}
}

func TestCPUIDX86V2(t *testing.T) {
	b := code{0x0f, 0xa2}
	for _, tc := range []struct{ leaf, a, c, d uint64 }{
		{1, 0x600, 0x982201, 0x07808101},
		{7, 0x600, 0x982201, 0x07808101},
		{0x80000000, 0x80000001, 0, 0},
		{0x80000001, 0, 1, 1 << 29},
	} {
		parent := New(b, 0, 0, 1)
		parent.IntelVendor, parent.X86V2 = true, true
		child := parent.Fork(b)
		child.Replace(b, 0, 0)
		child.Regs = Registers{RAX: tc.leaf, RCX: 42, RBX: 99}
		want := Registers{RAX: tc.a, RCX: tc.c, RDX: tc.d}
		if err := child.Run(); !errors.Is(err, ErrLimit) || child.Regs != want {
			t.Errorf("v2 leaf %#x after fork and exec: %x, %v", tc.leaf, child.Regs, err)
		}
	}
}

func TestBitScanWithoutBMI1(t *testing.T) {
	for _, tc := range []struct {
		src, want uint64
		zero      bool
	}{{0, 99, true}, {1, 0, false}, {1 << 63, 63, false}} {
		c := New(code{0xf3, 0x48, 0x0f, 0xbc, 0xfe, 0x0f, 5}, 0, 0, 2)
		c.Regs[RSI], c.Regs[RDI] = tc.src, 99
		if err := c.Run(); err != nil || c.Regs[RDI] != tc.want || (c.flags&zeroFlag != 0) != tc.zero {
			t.Errorf("rep bsf %#x: got %d flags %#x, %v", tc.src, c.Regs[RDI], c.flags, err)
		}
	}
}

func TestBitScanWithoutLZCNT(t *testing.T) {
	for _, tc := range []struct {
		inst      code
		src, want uint64
	}{
		{code{0xf3, 0x0f, 0xbd, 0xc0}, 0, 0},
		{code{0xf3, 0x0f, 0xbd, 0xc0}, 1, 0},
		{code{0xf3, 0x0f, 0xbd, 0xc0}, 0x80000001, 31},
		{code{0xf3, 0x48, 0x0f, 0xbd, 0xc0}, 1 << 62, 62},
		{code{0x66, 0xf3, 0x0f, 0xbd, 0xc0}, 0xabcd0008, 0xabcd0003},
		{code{0xf3, 0x66, 0x0f, 0xbd, 0xc0}, 0xabcd0008, 0xabcd0003},
	} {
		c := New(append(tc.inst, 0x0f, 5), 0, 0, 2)
		c.IntelVendor, c.X86V2 = true, true
		c.Regs[RAX] = tc.src
		if err := c.Run(); err != nil || c.Regs[RAX] != tc.want || (c.flags&zeroFlag != 0) != (tc.src == 0) {
			t.Errorf("%x input %#x: result %#x flags %#x err %v", tc.inst, tc.src, c.Regs[RAX], c.flags, err)
		}
	}
}

func TestSetCarry(t *testing.T) {
	for _, flags := range []uint64{0x202, 0xad6, 0xad7} {
		c := New(code{0xf9}, 0, 0, 1)
		c.flags = flags
		if err := c.Run(); !errors.Is(err, ErrLimit) || c.IP != 1 || c.flags != flags|1 {
			t.Fatalf("stc: flags %#x -> %#x, %v", flags, c.flags, err)
		}
	}
}

func TestCRC32(t *testing.T) {
	// CRC-32C 的标准输入。指令保留原始累加值，最终结果还需按位取反。
	for _, stream := range []code{
		{0xf2, 0x48, 0x0f, 0x38, 0xf1, 0xc1},
		{0xf2, 0x48, 0x0f, 0x38, 0xf1, 0x47, 0xf7},
		{0xf2, 0x0f, 0x38, 0xf1, 0xc1, 0xf2, 0x0f, 0x38, 0xf1, 0x47, 0xfb},
		{0x66, 0xf2, 0x0f, 0x38, 0xf1, 0xc1, 0xf2, 0x66, 0x0f, 0x38, 0xf1, 0x47, 0xf9, 0xf2, 0x0f, 0x38, 0xf1, 0x47, 0xfb},
	} {
		b := append(stream, 0xf2, 0x0f, 0x38, 0xf0, 0x47, 0xff, 0x0f, 5)
		b = append(b, "123456789"...)
		c := New(b, 0, 0, 5)
		c.Regs[RAX], c.Regs[RCX], c.Regs[RDI], c.flags = ^uint64(0), 0x3837363534333231, uint64(len(b)), 0xad7
		if err := c.Run(); err != nil || c.Regs[RAX] != 0x1cf96d7c || c.flags != 0xad7 {
			t.Errorf("crc32 %x: %#x flags=%#x err=%v", stream, c.Regs[RAX], c.flags, err)
		}
	}
	b := code{0xf2, 0x48, 0x0f, 0x38, 0xf1, 0x07}
	c := New(b, 0, 0, 1)
	c.Regs[RAX] = 42
	if err := c.Run(); !errors.Is(err, io.EOF) || c.IP != 0 || c.Regs[RAX] != 42 || c.flags != 0x202 {
		t.Fatalf("short crc32: %v", err)
	}
}

func TestPrefetchNTA(t *testing.T) {
	c := New(code{0x0f, 0x18, 0x86, 0xc0, 1, 0, 0}, 0, 0, 1)
	c.Regs[RSI], c.flags = 0x400000, 0xad7
	before := c.Regs
	if err := c.Run(); !errors.Is(err, ErrLimit) || c.IP != 7 || c.Regs != before || c.flags != 0xad7 {
		t.Fatalf("prefetchnta at unmapped address: ip=%#x flags=%#x %v", c.IP, c.flags, err)
	}
}

func TestEndbr64(t *testing.T) {
	b := code{0xf3, 0x0f, 0x1e, 0xfa, 0x0f, 5}
	c := New(b, 0, 64, 2)
	c.flags = 0x247
	if err := c.Run(); err != nil || c.IP != 6 || c.Regs[R11] != 0x247 {
		t.Fatalf("endbr64: %+v, %v", c, err)
	}
	if err := New(b[:3], 0, 64, 1).Run(); err == nil || errors.Is(err, ErrLimit) {
		t.Fatalf("truncated endbr64: %v", err)
	}
}

func TestRDSSPWithoutShadowStack(t *testing.T) {
	for _, b := range []code{
		{0xf3, 0x48, 0x0f, 0x1e, 0xc8}, // rdsspq rax
		{0xf3, 0x49, 0x0f, 0x1e, 0xcf}, // rdsspq r15
		{0xf3, 0x0f, 0x1e, 0xc8},       // rdsspd eax
		{0xf3, 0x41, 0x0f, 0x1e, 0xcf}, // rdsspd r15d
	} {
		c := New(append(b, 0x0f, 5), 0, 0, 1)
		want := Registers{RAX: 0x123456789abcdef0, R15: 0xfedcba9876543210}
		c.Regs, c.flags = want, 0xad7
		if err := c.Run(); !errors.Is(err, ErrLimit) || c.IP != uint64(len(b)) || c.Regs != want || c.flags != 0xad7 {
			t.Errorf("% x: ip=%#x regs=%x flags=%#x err=%v", b, c.IP, c.Regs, c.flags, err)
		}
	}
}

func TestRejectInvalidRDSSP(t *testing.T) {
	for _, b := range []code{
		{0xf3, 0x48, 0x0f, 0x1e}, // 缺少 ModR/M
		{0xf3, 0x0f, 0x1e},
		{0xf3, 0x48, 0x0f, 0x1e, 0x08}, // 内存操作数
		{0xf3, 0x0f, 0x1e, 0xc0},       // /0
		{0xf3, 0x48, 0x0f, 0x1e, 0xd0}, // /2
		{0xf0, 0xf3, 0x48, 0x0f, 0x1e, 0xc8},
	} {
		c := New(b, 0, 0, 1)
		if err := c.Run(); err == nil || errors.Is(err, ErrLimit) || c.IP != 0 {
			t.Errorf("% x: ip=%#x err=%v", b, c.IP, err)
		}
	}
}

func TestDataPrefixesBeforeREXW(t *testing.T) {
	b := make(code, 64)
	copy(b, code{
		0x66, 0x48, 0x8d, 0x3d, 0x17, 0x2c, 1, 0, // lea rdi,[rip+0x12c17]
		0x66, 0x66, 0x48, 0xe8, 2, 0, 0, 0, // call rel32
		0x0f, 5, 0xc3,
	})
	c := New(b, 0, 64, 4)
	if err := c.Run(); err != nil || c.IP != 18 || c.Regs[RDI] != 0x12c1f || c.Regs[RSP] != 64 || binary.LittleEndian.Uint64(b[56:]) != 16 {
		t.Fatalf("prefixed lea and call: ip=%#x rdi=%#x rsp=%#x err=%v", c.IP, c.Regs[RDI], c.Regs[RSP], err)
	}
	c = New(code{0x66, 0xe8, 0, 0, 0, 0}, 0, 64, 1)
	if err := c.Run(); err == nil || !strings.Contains(err.Error(), "unsupported prefix") || c.IP != 0 {
		t.Fatalf("16-bit call: %v", err)
	}
}

func TestDataPrefixBeforeWideMove(t *testing.T) {
	b := make(code, 32)
	copy(b, code{
		0x66, 0x48, 0x8b, 0x1f, // mov rbx,[rdi]
		0x66, 0x66, 0x48, 0x89, 0x5f, 8, // mov [rdi+8],rbx
		0x0f, 5,
	})
	const value = 0x8000000087654321
	binary.LittleEndian.PutUint64(b[16:], value)
	c := New(b, 0, 0, 3)
	c.Regs[RDI] = 16
	if err := c.Run(); err != nil || c.Regs[RBX] != value || binary.LittleEndian.Uint64(b[24:]) != value || c.flags != 0x202 {
		t.Fatalf("prefixed MOV: rbx=%#x data=%x %v", c.Regs[RBX], b[24:], err)
	}
	c = New(b[:23], 0, 0, 1)
	c.Regs[RDI] = 16
	if err := c.Run(); !errors.Is(err, io.EOF) || c.IP != 0 || c.Regs[RBX] != 0 {
		t.Fatalf("truncated prefixed MOV: %v", err)
	}
}

func TestDataPrefixBeforeWideArithmetic(t *testing.T) {
	b := make(code, 24)
	copy(b, code{0x66, 0x4c, 0x03, 0x07, 0x66, 0x66, 0x4c, 0x11, 0x07, 0x0f, 5})
	binary.LittleEndian.PutUint64(b[16:], 1<<63)
	c := New(b, 0, 0, 1)
	c.Regs[RDI], c.Regs[R8] = 16, 1<<63
	if err := c.Run(); !errors.Is(err, ErrLimit) || c.IP != 4 || c.Regs[R8] != 0 || c.flags != 0xa47 {
		t.Fatalf("prefixed ADD: r8=%#x flags=%#x %v", c.Regs[R8], c.flags, err)
	}
	c = New(b, 4, 0, 2)
	c.Regs[RDI], c.flags = 16, 0xa47
	if err := c.Run(); err != nil || binary.LittleEndian.Uint64(b[16:]) != 1<<63|1 {
		t.Fatalf("prefixed ADC: %x %v", b[16:], err)
	}
}

func TestAddressPrefixLEA(t *testing.T) {
	for _, tc := range []struct {
		code code
		want uint64
	}{
		{code{0x67, 0x8d, 0x51, 0xff}, 0xffffffff},                         // lea edx,[ecx-1]
		{code{0x67, 0x48, 0x8d, 0x54, 0x81, 0x10}, 12},                     // lea rdx,[ecx+eax*4+16]
		{code{0x67, 0x48, 0x8d, 0x15, 0xf0, 0xff, 0xff, 0xff}, 0xfffffff8}, // lea rdx,[eip-16]
	} {
		c := New(tc.code, 0, 0, 1)
		c.Regs[RCX], c.Regs[RAX], c.Regs[RDX] = 1<<32, ^uint64(0), ^uint64(0)
		if err := c.Run(); !errors.Is(err, ErrLimit) || c.Regs[RDX] != tc.want || c.IP != uint64(len(tc.code)) || c.flags != 0x202 {
			t.Fatalf("lea %x = %#x, want %#x: %v", tc.code, c.Regs[RDX], tc.want, err)
		}
	}
}

func TestAddressPrefixRegisterMultiply(t *testing.T) {
	c := New(code{0x67, 0x49, 0xf7, 0xe6}, 0, 0, 1)
	c.Regs[RAX], c.Regs[R14] = 3, 1<<63
	if err := c.Run(); !errors.Is(err, ErrLimit) || c.IP != 4 || c.Regs[RAX] != 1<<63 || c.Regs[RDX] != 1 ||
		c.flags&(1|overflowFlag) != 1|overflowFlag {
		t.Fatalf("addr32 mul r14: rdx:rax=%x:%x flags=%x %v", c.Regs[RDX], c.Regs[RAX], c.flags, err)
	}
	c = New(code{0x67, 0x48, 0xf7, 0x20}, 0, 0, 1)
	if err := c.Run(); err == nil || !strings.Contains(err.Error(), "unsupported prefix") || c.IP != 0 {
		t.Fatalf("unsupported 32-bit memory addressing: %v", err)
	}
}

func TestAddressPrefixRegisterShift(t *testing.T) {
	c := New(code{0x67, 0x49, 0xc1, 0xea, 63}, 0, 0, 1)
	c.Regs[R10] = 3 << 62
	if err := c.Run(); !errors.Is(err, ErrLimit) || c.IP != 5 || c.Regs[R10] != 1 || c.flags&1 == 0 {
		t.Fatalf("addr32 shr: r10=%#x flags=%#x %v", c.Regs[R10], c.flags, err)
	}
	c = New(code{0x67, 0x49, 0xc1, 0x2a, 63}, 0, 0, 1)
	if err := c.Run(); err == nil || !strings.Contains(err.Error(), "unsupported prefix") || c.IP != 0 {
		t.Fatalf("accepted 32-bit memory shift: %v", err)
	}
}

func TestAddressPaddingOnVectorRegisters(t *testing.T) {
	c := New(code{0x67, 0x67, 0x66, 0x0f, 0x6f, 0xd1, 0x0f, 5}, 0, 0, 2)
	copy(c.xmm[1][:], "0123456789abcdef")
	if err := c.Run(); err != nil || c.IP != 8 || c.xmm[2] != c.xmm[1] || c.flags != 0x202 {
		t.Fatalf("padded MOVDQA: ip=%x result=%x err=%v", c.IP, c.xmm[2], err)
	}
	c = New(code{0x67, 0x67, 0x66, 0x0f, 0x6f, 0x11}, 0, 0, 1)
	if err := c.Run(); err == nil || !strings.Contains(err.Error(), "unsupported prefix") || c.IP != 0 {
		t.Fatalf("accepted 32-bit memory source: %v", err)
	}
}

func TestAddressPrefixCall(t *testing.T) {
	b := make(code, 64)
	copy(b, code{0x67, 0xe8, 2, 0, 0, 0, 0x0f, 5, 0xf3, 0xc3})
	c := New(b, 0, 64, 3)
	if err := c.Run(); err != nil || c.IP != 8 || c.Regs[RSP] != 64 || binary.LittleEndian.Uint64(b[56:]) != 6 {
		t.Fatalf("direct call: %+v, %v", c, err)
	}
	c = New(code{0x67, 0xff, 0x10}, 0, 64, 1)
	if err := c.Run(); err == nil || !strings.Contains(err.Error(), "unsupported prefix") {
		t.Fatalf("indirect call: %v", err)
	}
}

func TestNotrackIndirectBranch(t *testing.T) {
	for _, tc := range []struct {
		inst code
		call bool
	}{
		{code{0x3e, 0xff, 0xe0}, false},      // jmp rax
		{code{0x3e, 0x41, 0xff, 0xd0}, true}, // call r8
		{code{0x3e, 0xff, 0x27}, false},      // jmp [rdi]
		{code{0x3e, 0xff, 0x17}, true},       // call [rdi]
	} {
		mem := make(code, 48)
		copy(mem, tc.inst)
		copy(mem[8:], code{0x0f, 5})
		binary.LittleEndian.PutUint64(mem[16:], 8)
		c := New(mem, 0, 48, 2)
		c.Regs[RAX], c.Regs[R8], c.Regs[RDI] = 8, 8, 16
		if err := c.Run(); err != nil || c.IP != 10 || c.flags != 0x202 {
			t.Fatalf("branch %x: ip=%x %v", tc.inst, c.IP, err)
		}
		if tc.call && (c.Regs[RSP] != 40 || binary.LittleEndian.Uint64(mem[40:]) != uint64(len(tc.inst))) ||
			!tc.call && c.Regs[RSP] != 48 {
			t.Fatalf("stack after %x: %x", tc.inst, c.Regs[RSP])
		}
	}
	for _, b := range []code{{0x3e, 0x8b, 0x01}, {0x3e, 0xeb, 0}, {0x3e, 0xff, 0x01}} {
		c := New(b, 0, 0, 1)
		if err := c.Run(); err == nil || !strings.Contains(err.Error(), "unsupported prefix") || c.IP != 0 {
			t.Fatalf("unexpected DS prefix %x: %v", b, err)
		}
	}
}

func TestBNDBranchesWithoutMPX(t *testing.T) {
	for _, tc := range []struct {
		inst code
		call bool
	}{
		{code{0xf2, 0xff, 0x25, 9, 0, 0, 0}, false}, // jmp [rip+9]
		{code{0xf2, 0x41, 0xff, 0xd0}, true},        // call r8
		{code{0xf2, 0xe8, 2, 0, 0, 0}, true},        // call rel32
		{code{0xf2, 0xe9, 2, 0, 0, 0}, false},       // jmp rel32
		{code{0xf2, 0x74, 5}, false},                // je rel8
		{code{0xf2, 0x0f, 0x84, 1, 0, 0, 0}, false}, // je rel32
	} {
		mem := make(code, 48)
		copy(mem, tc.inst)
		binary.LittleEndian.PutUint64(mem[16:], 8)
		c := New(mem, 0, 48, 1)
		c.Regs[R8], c.flags = 8, 0x247
		if err := c.Run(); !errors.Is(err, ErrLimit) || c.IP != 8 || c.flags != 0x247 {
			t.Errorf("% x: ip=%#x flags=%#x err=%v", tc.inst, c.IP, c.flags, err)
		}
		if tc.call && (c.Regs[RSP] != 40 || binary.LittleEndian.Uint64(mem[40:]) != uint64(len(tc.inst))) ||
			!tc.call && c.Regs[RSP] != 48 {
			t.Errorf("stack after % x: %#x", tc.inst, c.Regs[RSP])
		}
	}
	b := code{0xf2, 0xc3, 42, 0, 0, 0, 0, 0, 0, 0}
	c := New(b, 0, 2, 1)
	if err := c.Run(); !errors.Is(err, ErrLimit) || c.IP != 42 || c.Regs[RSP] != 10 || c.flags != 0x202 {
		t.Errorf("bnd ret: ip=%#x rsp=%#x flags=%#x err=%v", c.IP, c.Regs[RSP], c.flags, err)
	}
}

func TestBNDBranchFaults(t *testing.T) {
	for _, b := range []code{
		{0xf2, 0xf2, 0xff, 0xe0},
		{0xf0, 0xf2, 0xff, 0xe0},
		{0xf2, 0xf3, 0xc3},
		{0xf2, 0xeb, 0},
		{0xf2, 0xff, 0xc0},
	} {
		c := New(b, 0, 0, 1)
		if err := c.Run(); err == nil || !strings.Contains(err.Error(), "unsupported prefix") || c.IP != 0 {
			t.Errorf("unexpected prefix % x: %v", b, err)
		}
	}
	c := New(code{0xf2, 0xff, 0x15, 0, 0, 0, 0}, 0, 48, 1)
	if err := c.Run(); !errors.Is(err, io.EOF) || c.IP != 0 || c.Regs[RSP] != 48 {
		t.Errorf("indirect call to unreadable target: ip=%#x rsp=%#x err=%v", c.IP, c.Regs[RSP], err)
	}
}

func TestCallStack(t *testing.T) {
	b := make(code, 64)
	copy(b, code{
		0xe8, 2, 0, 0, 0, // call 7
		0x0f, 0x05,
		0x41, 0x55, // push r13
		0x5f, // pop rdi
		0xc3, // ret
	})
	c := New(b, 0, 64, 5)
	c.Regs[R13] = 0x1234567887654321
	if err := c.Run(); err != nil {
		t.Fatal(err)
	}
	if c.IP != 7 || c.Regs[RSP] != 64 || c.Regs[RDI] != c.Regs[R13] || binary.LittleEndian.Uint64(b[56:]) != 5 {
		t.Fatalf("after return: %+v", c)
	}
}

func TestLeave(t *testing.T) {
	b := make(code, 33)
	copy(b, code{0xc9, 0x0f, 5})
	binary.LittleEndian.PutUint64(b[25:], 0x123456789abcdef0)
	c := New(b, 0, 8, 2)
	c.Regs[RBP], c.flags = 25, 0x247
	if err := c.Run(); err != nil || c.Regs[RSP] != 33 || c.Regs[RBP] != 0x123456789abcdef0 || c.flags != 0x247 {
		t.Fatalf("leave: sp=%x bp=%x flags=%x %v", c.Regs[RSP], c.Regs[RBP], c.flags, err)
	}
	c = New(b, 0, 8, 1)
	c.Regs[RBP] = 26
	before := c.Regs
	if err := c.Run(); !errors.Is(err, io.EOF) || c.IP != 0 || c.Regs != before {
		t.Fatalf("partial leave on stack fault: %v", err)
	}
}

func TestStackFaults(t *testing.T) {
	for _, b := range []code{{0xe8, 0, 0, 0, 0}, {0xc3}, {0x50}, {0x5f}} {
		c := New(b, 0, 4, 1)
		c.Regs[RDI] = 123
		before := c.Regs
		if err := c.Run(); !errors.Is(err, io.EOF) || c.IP != 0 || c.Regs != before {
			t.Fatalf("stack fault for %x: %+v, %v", b, c, err)
		}
	}
}

func TestPushMemory(t *testing.T) {
	b := make(code, 64)
	copy(b, code{0xff, 0x74, 0x24, 0x20}) // push [rsp+32]
	binary.LittleEndian.PutUint64(b[56:], 0xfedcba9876543210)
	c := New(b, 0, 24, 1)
	if err := c.Run(); !errors.Is(err, ErrLimit) || c.Regs[RSP] != 16 || !bytes.Equal(b[16:24], b[56:]) || c.IP != 4 {
		t.Fatalf("push: sp=%x data=%x, %v", c.Regs[RSP], b[16:24], err)
	}
	for _, tc := range []struct {
		mem Memory
		err error
	}{{b[:63], io.EOF}, {readOnly{b}, io.ErrClosedPipe}} {
		c = New(tc.mem, 0, 24, 1)
		before := c.Regs
		if err := c.Run(); !errors.Is(err, tc.err) || c.Regs != before || c.IP != 0 {
			t.Errorf("push fault: sp=%x ip=%x, %v", c.Regs[RSP], c.IP, err)
		}
	}
}

func TestPopMemory(t *testing.T) {
	for _, tc := range []struct {
		inst code
		dst  int
	}{
		{code{0x8f, 0x04, 0x24}, 32},          // pop [rsp]
		{code{0x8f, 0x44, 0x24, 0xfc}, 28},    // pop [rsp-4]，与源部分重叠
		{code{0x8f, 0x44, 0x24, 0xf8}, 24},    // pop [rsp-8]，与源相同
		{code{0x8f, 0x44, 0x44, 0x02}, 40},    // pop [rsp+rax*2+2]
		{code{0x8f, 0x07}, 48},                // pop [rdi]
		{code{0x8f, 0x05, 0x0b, 0, 0, 0}, 17}, // pop [rip+11]
	} {
		b := make(code, 56)
		copy(b, tc.inst)
		binary.LittleEndian.PutUint64(b[24:], 0xfedcba9876543210)
		want := bytes.Clone(b)
		copy(want[tc.dst:], b[24:32])
		c := New(b, 0, 24, 1)
		c.Regs[RAX], c.Regs[RDI], c.flags = 3, 48, 0x247
		regs := c.Regs
		regs[RSP] = 32
		if err := c.Run(); !errors.Is(err, ErrLimit) || c.IP != uint64(len(tc.inst)) || c.Regs != regs || c.flags != 0x247 || !bytes.Equal(b, want) {
			t.Fatalf("pop %x: ip=%x sp=%x data=%x, %v", tc.inst, c.IP, c.Regs[RSP], b, err)
		}
	}
}

func TestPopMemoryFaults(t *testing.T) {
	b := make(code, 32)
	copy(b, code{0x8f, 0x04, 0x24})
	copy(b[16:], "0123456789abcdef")
	before := bytes.Clone(b)
	for _, tc := range []struct {
		mem Memory
		sp  uint64
		err error
	}{
		{readOnly{b}, 25, io.EOF},           // 栈只剩 7 字节，先报告读错误
		{b, 17, io.EOF},                     // RSP 增加后目标只剩 7 字节
		{readOnly{b}, 16, io.ErrClosedPipe}, // 写入失败，撤销栈指针更新
	} {
		c := New(tc.mem, 0, tc.sp, 1)
		regs := c.Regs
		if err := c.Run(); !errors.Is(err, tc.err) || c.IP != 0 || c.Regs != regs || c.flags != 0x202 || !bytes.Equal(b, before) {
			t.Fatalf("pop fault at sp=%x: ip=%x sp=%x data=%x, %v", tc.sp, c.IP, c.Regs[RSP], b, err)
		}
	}
}

func TestPushImmediate(t *testing.T) {
	b := make(code, 32)
	copy(b, code{0x6a, 0xff, 0x68, 0, 0, 0, 0x80, 0x5a, 0x58, 0x0f, 5})
	c := New(b, 0, 32, 5)
	if err := c.Run(); err != nil || c.Regs[RSP] != 32 || c.Regs[RAX] != ^uint64(0) || c.Regs[RDX] != 0xffffffff80000000 {
		t.Fatalf("push immediate: %+v, %v", c, err)
	}
}

func TestRepeatedStore(t *testing.T) {
	for _, tc := range []struct {
		count, budget, completed, ip uint64
		err                          error
	}{
		{0, 1, 0, 2, ErrLimit},
		{2, 2, 2, 2, ErrLimit},
		{3, 4, 2, 0, io.EOF},
		{^uint64(0), 1, 1, 0, ErrLimit},
	} {
		b := make(code, 14)
		copy(b, code{0xf3, 0xab, 0x0f, 0x05})
		c := New(b, 0, 0, tc.budget)
		c.Regs[RAX], c.Regs[RCX], c.Regs[RDI] = 0xff12345678, tc.count, 4
		err := c.Run()
		if !errors.Is(err, tc.err) || c.IP != tc.ip || c.Regs[RCX] != tc.count-tc.completed || c.Regs[RDI] != 4+4*tc.completed {
			t.Errorf("%+v: %+v, %v", tc, c, err)
		}
		for i := uint64(0); i < 2; i++ {
			var want uint32
			if i < tc.completed {
				want = 0x12345678
			}
			if got := binary.LittleEndian.Uint32(b[4+4*i:]); got != want {
				t.Errorf("word %d = %#x, want %#x", i, got, want)
			}
		}
	}
}

func TestRepeatedByteFill(t *testing.T) {
	b := code{0xf3, 0xaa, 0x0f, 5, 0, 0, 0, 0}
	c := New(b, 0, 0, 4)
	c.Regs[RAX], c.Regs[RDI], c.Regs[RCX], c.Regs[RSI] = 0x1234, 4, 3, ^uint64(0)
	if err := c.Run(); err != nil || !bytes.Equal(b[4:], []byte{0x34, 0x34, 0x34, 0}) || c.Regs[RDI] != 7 || c.Regs[RSI] != ^uint64(0) || c.flags != 0x202 {
		t.Fatalf("fill %x: %+v %v", b, c, err)
	}
}

func TestLimitAndFaults(t *testing.T) {
	if err := New(code{0xeb, 0xfe}, 0, 0, 100).Run(); !errors.Is(err, ErrLimit) {
		t.Fatalf("loop: %v", err)
	}
	for _, b := range []code{{0x0f}, {0xe9, 1, 0, 0, 0}, {0x48, 0x8d}} {
		if err := New(b, 0, 0, 5).Run(); !errors.Is(err, io.EOF) {
			t.Errorf("fetch %x: %v", b, err)
		}
	}
	for _, b := range []code{{0xf4}, {0x67, 0x8b, 0x00}, {0xf0, 0x0f, 0x05}} {
		if err := New(b, 0, 0, 5).Run(); err == nil || !strings.Contains(err.Error(), "unsupported") {
			t.Errorf("instruction %x: %v", b, err)
		}
	}
}

func TestWordOperands(t *testing.T) {
	b := code{
		0x66, 0x81, 0xe7, 0, 0xf0, // and di,0xf000
		0x66, 0x89, 0x3e, // mov [rsi],di
		0x66, 0x8b, 0x06, // mov ax,[rsi]
		0x0f, 5, 0, 0, 0xff,
	}
	c := New(b, 0, 0, 4)
	c.Regs[RDI], c.Regs[RSI], c.Regs[RAX] = 0x123456789abc, 13, ^uint64(0)
	if err := c.Run(); err != nil || c.Regs[RDI] != 0x123456789000 || c.Regs[RAX] != 0xffffffffffff9000 || b[15] != 0xff {
		t.Fatalf("word operands: %+v, %v", c, err)
	}
}

func TestIndirectTransfers(t *testing.T) {
	b := make(code, 48)
	copy(b, code{
		0xff, 0x14, 0x24, // call [rsp]
		0x0f, 0x05,
		0xff, 0xe0, // jmp rax
		0xc3,
	})
	binary.LittleEndian.PutUint64(b[40:], 5)
	c := New(b, 0, 40, 4)
	c.Regs[RAX] = 7
	if err := c.Run(); err != nil || c.IP != 5 || c.Regs[RSP] != 40 || binary.LittleEndian.Uint64(b[32:]) != 3 {
		t.Fatalf("indirect return: %+v, %v", c, err)
	}
	c = New(b, 0, 48, 2)
	if err := c.Run(); !errors.Is(err, io.EOF) || c.IP != 0 || c.Regs[RSP] != 48 || binary.LittleEndian.Uint64(b[40:]) != 5 {
		t.Fatalf("target read fault: %+v, %v", c, err)
	}
	c = New(b, 5, 40, 2)
	c.Regs[RAX] = 1234
	if err := c.Run(); !errors.Is(err, io.EOF) || c.IP != 1234 {
		t.Fatalf("target fetch fault: %+v, %v", c, err)
	}
}

func TestPartialRegisters(t *testing.T) {
	b := code{
		0x8a, 0x06, // mov al,[rsi]
		0x88, 0xc4, // mov ah,al
		0x41, 0x88, 0xc0, // mov r8b,al
		0x48, 0xff, 0xc6, // inc rsi
		0x0f, 0x05,
		0x84, 0xc0, // test al,al
		0x0f, 0x05,
		0x80,
	}
	c := New(b, 0, 0, 7)
	c.flags |= 1
	c.Regs[RSI], c.Regs[RAX], c.Regs[R8] = 16, 0x123456789abcdef0, 0xff00
	if err := c.Run(); err != nil || c.Regs[RAX] != 0x123456789abc8080 || c.Regs[R8] != 0xff80 || c.Regs[RSI] != 17 || c.Regs[R11]&1 != 1 {
		t.Fatalf("byte moves and INC: %+v, %v", c, err)
	}
	if err := c.Run(); err != nil || c.Regs[RAX] != 0x123456789abc8080 || c.Regs[R11] != 0x282 {
		t.Fatalf("TEST: %+v, %v", c, err)
	}
}

func TestComplementAndPadding(t *testing.T) {
	c := New(code{
		0x48, 0xf7, 0xd2, // not rdx
		0x66, 0x90, // nop
		0x0f, 0x1f, 0x00, // nop [rax]
		0x0f, 0x05,
	}, 0, 0, 4)
	c.Regs[RDX] = 0x8080808080808080
	c.Regs[RAX] = ^uint64(0)
	c.flags = 0x247
	if err := c.Run(); err != nil || c.Regs[RDX] != 0x7f7f7f7f7f7f7f7f || c.Regs[R11] != 0x247 {
		t.Fatalf("complement: %+v, %v", c, err)
	}
}

func TestTimestampCounter(t *testing.T) {
	mem := code{0x0f, 0xae, 0xe8, 0x0f, 0x31, 0x0f, 5}
	c := New(mem, 0, 0, 3)
	c.started -= 5 * time.Second
	child := c.Fork(mem)
	child.Replace(mem, 0, 0)
	child.flags = 0x247
	child.Regs[RAX], child.Regs[RDX] = ^uint64(0), ^uint64(0)
	before := uint64(monotime.Now() - c.started)
	err := child.Run()
	after := uint64(monotime.Now() - c.started)
	lo, hi := child.Regs[RAX], child.Regs[RDX]
	if err != nil || hi>>32 != 0 || lo>>32 != 0 || hi<<32|lo < before || hi<<32|lo > after || child.flags != 0x247 {
		t.Fatalf("rdtsc: %x:%x %v", hi, lo, err)
	}
}

func TestMemoryFence(t *testing.T) {
	mem := make(code, 16)
	copy(mem, code{0x89, 0x07, 0x0f, 0xae, 0xf0, 0x8b, 0x17}) // mov [rdi],eax; mfence; mov edx,[rdi]
	c := New(mem, 0, 0, 3)
	c.Regs[RDI], c.Regs[RAX], c.flags = 12, 42, 0x247
	want := c.Regs
	want[RDX] = 42
	if err := c.Run(); !errors.Is(err, ErrLimit) || c.IP != 7 || c.Regs != want || c.flags != 0x247 {
		t.Fatalf("mfence: registers %x, ip %d, flags %x, %v", c.Regs, c.IP, c.flags, err)
	}
	if err := New(code{0xf0, 0x0f, 0xae, 0xf0, 0x0f, 5}, 0, 0, 2).Run(); err == nil {
		t.Fatal("accepted LOCK MFENCE")
	}
}

func TestPause(t *testing.T) {
	c := New(code{0xf3, 0x90, 0x0f, 5}, 0, 32, 1)
	c.Regs[RAX], c.flags = 42, 0x247
	before := c.Regs
	if err := c.Run(); !errors.Is(err, ErrLimit) || c.IP != 2 || c.Regs != before || c.flags != 0x247 {
		t.Fatalf("pause: %+v %v", c, err)
	}
	if err := New(code{0xf0, 0xf3, 0x90, 0x0f, 5}, 0, 0, 2).Run(); err == nil {
		t.Fatal("accepted LOCK PAUSE")
	}
}

func TestPrefixedPadding(t *testing.T) {
	c := New(code{0x66, 0x66, 0x2e, 0x0f, 0x1f, 0x84, 0x00, 0, 0, 0, 0, 0x0f, 5}, 0, 0, 2)
	c.Regs[RAX] = ^uint64(0)
	if err := c.Run(); err != nil || c.IP != 13 || c.Regs[RAX] != ^uint64(0) {
		t.Fatalf("prefixed NOP: %+v %v", c, err)
	}
	if err := New(code{0xf0, 0x90, 0x0f, 5}, 0, 0, 2).Run(); err == nil {
		t.Fatal("accepted LOCK NOP")
	}
}

func TestZeroExtension(t *testing.T) {
	c := New(code{
		0x40, 0x0f, 0xb6, 0xf6, // movzx esi,sil
		0x0f, 0xb6, 0xc4, // movzx eax,ah
		0x4d, 0x0f, 0xb7, 0xc1, // movzx r8,r9w
		0x0f, 0xb6, 0x17, // movzx edx,[rdi]
		0x0f, 0x05,
		0xfe,
	}, 0, 0, 5)
	c.Regs[RSI], c.Regs[RAX], c.Regs[R9], c.Regs[RDI] = 0x1234ff, 0xabcdee, 0xfffff012, 16
	if err := c.Run(); err != nil || c.Regs[RSI] != 255 || c.Regs[RAX] != 0xcd || c.Regs[R8] != 0xf012 || c.Regs[RDX] != 254 {
		t.Fatalf("zero extension: %+v, %v", c, err)
	}
}

func TestFullRegisterCarry(t *testing.T) {
	c := New(code{
		0x4d, 0x01, 0xff, // add r15,r15
		0x4c, 0x89, 0xf8, // mov rax,r15
		0x49, 0x83, 0xd0, 0xff, // adc r8,-1
		0x0f, 5,
	}, 0, 0, 4)
	c.Regs[R15], c.Regs[R8], c.Regs[RAX], c.flags = 1<<63, 7, 9, 0x203
	// ADD 忽略旧进位，MOV 保留它产生的进位，ADC 对立即数作符号扩展。
	if err := c.Run(); err != nil || c.Regs[R15] != 0 || c.Regs[RAX] != 0 || c.Regs[R8] != 7 || c.flags != 0x213 {
		t.Fatalf("add/mov/adc: registers=%x flags=%#x err=%v", c.Regs, c.flags, err)
	}
}

func TestFullRegisterReadFault(t *testing.T) {
	for _, op := range []byte{0x8b, 0x03, 0x13} { // mov/add/adc rax,[rax]
		c := New(code{0x48, op, 0x00}, 0, 0, 1)
		c.Regs[RAX], c.flags = 0x1000, 0x247
		if err := c.Run(); !errors.Is(err, io.EOF) || c.IP != 0 || c.Regs[RAX] != 0x1000 || c.flags != 0x247 {
			t.Fatalf("opcode %#x: ip=%#x rax=%#x flags=%#x err=%v", op, c.IP, c.Regs[RAX], c.flags, err)
		}
	}
}

func TestSignedTableLookup(t *testing.T) {
	c := New(code{
		0x0f, 0xbe, 0x07, // movsx eax,byte [rdi]
		0x48, 0x0f, 0xbf, 0xd0, // movsx rdx,ax
		0x83, 0xd0, 0xff, // adc eax,-1
		0x0f, 0x05,
		0x80,
	}, 0, 0, 4)
	c.Regs[RDI] = 12
	c.flags |= 1
	if err := c.Run(); err != nil || c.Regs[RAX] != 0xffffff80 || c.Regs[RDX] != 0xffffffffffffff80 || c.flags&1 == 0 {
		t.Fatalf("signed lookup and carry: %+v, %v", c, err)
	}
}

func TestMemoryOperands(t *testing.T) {
	b := make(code, 80)
	copy(b, code{
		0x48, 0x8d, 0x7c, 0xc2, 0xf8, // lea rdi,[rdx+rax*8-8]
		0x48, 0x89, 0x37, // mov [rdi],rsi
		0x4c, 0x8b, 0x47, 0x00, // mov r8,[rdi]
		0x89, 0x77, 0x08, // mov [rdi+8],esi
		0x44, 0x8b, 0x4f, 0x08, // mov r9d,[rdi+8]
		0x0f, 0x05,
	})
	b[68] = 0xab
	c := New(b, 0, 0, 6)
	c.Regs[RDX], c.Regs[RAX], c.Regs[RSI], c.Regs[R9] = 40, 3, 0x1234567887654321, ^uint64(0)
	if err := c.Run(); err != nil {
		t.Fatal(err)
	}
	if c.Regs[RDI] != 56 || c.Regs[R8] != c.Regs[RSI] || c.Regs[R9] != 0x87654321 || b[68] != 0xab {
		t.Fatalf("memory operands: %+v, %x", c, b[56:])
	}
}

func TestNarrowReadAfterStackWrite(t *testing.T) {
	b := make(code, 64)
	copy(b, code{
		0x50,                   // push rax
		0x48, 0x0f, 0xb6, 0x17, // movzx rdx, byte [rdi]
		0x58,                   // pop rax
		0x48, 0x0f, 0xb7, 0x37, // movzx rsi, word [rdi]
		0x0f, 0x05,
	})
	b[32], b[33] = 0x80, 0xfe
	c := New(b, 0, 64, 5)
	c.Regs[RAX], c.Regs[RDI] = ^uint64(0), 32
	if err := c.Run(); err != nil || c.Regs[RDX] != 0x80 || c.Regs[RSI] != 0xfe80 || c.Regs[RAX] != ^uint64(0) {
		t.Fatalf("narrow read: %x %v", c.Regs, err)
	}
}

func TestMemoryFaults(t *testing.T) {
	for _, b := range []code{{0x48, 0x8b, 0x37}, {0x48, 0x89, 0x37}, {0x48, 0x39, 0x37}, {0x48, 0x85, 0x37}} {
		c := New(b, 0, 0, 1)
		c.Regs[RSI] = 99
		if err := c.Run(); !errors.Is(err, io.EOF) || c.IP != 0 || c.Regs[RSI] != 99 || c.flags != 0x202 {
			t.Fatalf("memory fault: %+v, %v", c, err)
		}
	}
}

func TestMemoryComparison(t *testing.T) {
	b := code{
		0x83, 0x3f, 0xff, // cmp dword [rdi],-1
		0x0f, 0x05,
		0xf6, 0x07, 0x80, // test byte [rdi],0x80
		0x0f, 0x05,
		0xff, 0xff, 0xff, 0xff,
	}
	c := New(b, 0, 0, 4)
	c.Regs[RDI] = 10
	if err := c.Run(); err != nil || c.Regs[R11] != 0x246 {
		t.Fatalf("cmp: %+v, %v", c, err)
	}
	if err := c.Run(); err != nil || c.Regs[R11] != 0x282 || binary.LittleEndian.Uint32(b[10:]) != 0xffffffff {
		t.Fatalf("test: %+v, %v", c, err)
	}
}

func TestNegativeDisplacement(t *testing.T) {
	c := New(code{
		0x4c, 0x8d, 0x05, 0xf9, 0xff, 0xff, 0xff, // lea r8,[rip-7]
		0x48, 0x8d, 0x87, 0x00, 0xff, 0xff, 0xff, // lea rax,[rdi-256]
		0x0f, 0x05,
	}, 0, 0, 3)
	c.Regs[RDI] = 300
	if err := c.Run(); err != nil || c.Regs[R8] != 0 || c.Regs[RAX] != 44 {
		t.Fatalf("rip relative %#x, base relative %#x: %v", c.Regs[R8], c.Regs[RAX], err)
	}
	// moffs64 为完整地址，高 32 位不能丢失。
	c = New(code{0x48, 0xa1, 0, 0, 0, 0, 1, 0, 0, 0, 0x0f, 0x05}, 0, 0, 2)
	if err := c.Run(); !errors.Is(err, io.EOF) {
		t.Fatalf("absolute address: %v", err)
	}
}

func TestSignedStackArithmetic(t *testing.T) {
	for _, tc := range []struct {
		insn               code
		input, want, flags uint64
	}{
		{code{0x48, 0x63, 0xc0}, 0x80000000, 0xffffffff80000000, 0x202},
		{code{0x48, 0x63, 0xc0}, 0xffffffff00000002, 2, 0x202},
		{code{0x48, 0x83, 0xe8, 1}, 0, ^uint64(0), 0x297},
		{code{0x48, 0x83, 0xc0, 1}, ^uint64(0), 0, 0x257},
		{code{0x83, 0xe8, 1}, 0x80000000, 0x7fffffff, 0xa16},
		{code{0x83, 0xc0, 1}, 0x7fffffff, 0x80000000, 0xa96},
		{code{0x48, 0xf7, 0xd8}, 0, 0, 0x246},
		{code{0x48, 0xf7, 0xd8}, 8, 0xfffffffffffffff8, 0x293},
		{code{0xf7, 0xd8}, 0x80000000, 0x80000000, 0xa87},
	} {
		c := New(append(tc.insn, 0x0f, 0x05), 0, 0, 2)
		c.Regs[RAX] = tc.input
		if err := c.Run(); err != nil || c.Regs[RAX] != tc.want || c.Regs[R11] != tc.flags {
			t.Errorf("%x input %#x: rax %#x flags %#x, %v", tc.insn, tc.input, c.Regs[RAX], c.Regs[R11], err)
		}
	}
}

func TestRegisterOperations(t *testing.T) {
	c := New(code{
		0x48, 0x31, 0xed, // xor rbp,rbp
		0x48, 0x89, 0xe7, // mov rdi,rsp
		0x0f, 0x05,
		0x48, 0x83, 0xe4, 0xf0, // and rsp,-16
		0x45, 0x31, 0xc1, // xor r9d,r8d
		0x0f, 0x05,
		0x45, 0x21, 0xc1, // and r9d,r8d
		0x44, 0x89, 0xc8, // mov eax,r9d
		0x0f, 0x05,
	}, 0, 0x10000000f, 10)
	c.Regs[RBP], c.Regs[R8], c.Regs[R9] = 123, 0x80000003, 0xffffffff00000002
	c.Regs[RAX] = ^uint64(0)
	if err := c.Run(); err != nil || c.Regs[RBP] != 0 || c.Regs[RDI] != 0x10000000f || c.Regs[R11] != 0x246 {
		t.Fatalf("xor and mov: %+v, %v", c, err)
	}
	if err := c.Run(); err != nil || c.Regs[RSP] != 0x100000000 || c.Regs[R9] != 0x80000001 || c.Regs[R11] != 0x282 {
		t.Fatalf("and and xor: %+v, %v", c, err)
	}
	if err := c.Run(); err != nil || c.Regs[RAX] != 0x80000001 || c.Regs[R11] != 0x282 {
		t.Fatalf("32-bit mov: %+v, %v", c, err)
	}
}

func TestUnsignedBranches(t *testing.T) {
	for _, tc := range []struct {
		op    byte
		taken [3]bool
	}{
		{0x77, [3]bool{false, false, true}}, // JA
		{0x76, [3]bool{true, true, false}},  // JBE
		{0x72, [3]bool{true, false, false}}, // JB
		{0x73, [3]bool{false, true, true}},  // JAE
	} {
		for i, x := range []uint64{0, 1, ^uint64(0)} {
			c := New(code{0x48, 0x83, 0xf8, 1, tc.op, 2, 0x0f, 5, 0x0f, 5}, 0, 0, 3)
			c.Regs[RAX] = x
			if err := c.Run(); err != nil || (c.IP == 10) != tc.taken[i] {
				t.Errorf("op %#x value %#x: ip %d, %v", tc.op, x, c.IP, err)
			}
		}
	}
	c := New(code{0x48, 0xff, 0xc8, 0x0f, 0x05}, 0, 0, 2)
	c.flags |= 1
	c.Regs[RAX] = 1
	if err := c.Run(); err != nil || c.Regs[RAX] != 0 || c.Regs[R11] != 0x247 {
		t.Fatalf("dec: %+v, %v", c, err)
	}
}

func TestSignBranches(t *testing.T) {
	c := New(code{
		0x83, 0xc8, 0xff, // or eax,-1
		0x79, 0x02, // jns +2
		0x78, 0x01, // js +1
		0xf4,
		0x48, 0x85, 0xc0, // test rax,rax
		0x78, 0x02, // js +2
		0x79, 0x01, // jns +1
		0xf4,
		0x0f, 0x05,
	}, 0, 0, 7)
	c.Regs[RAX] = 1 << 63
	if err := c.Run(); err != nil || c.Regs[RAX] != 0xffffffff || c.Regs[R11]&signFlag != 0 {
		t.Fatalf("OR and sign branches: %+v, %v", c, err)
	}
}

func TestConditionalData(t *testing.T) {
	b := code{
		0x39, 0xd0, // cmp eax,edx
		0x0f, 0x46, 0xda, // cmovbe ebx,edx
		0x40, 0x0f, 0x97, 0xc6, // seta sil
		0x0f, 0x94, 0x07, // sete [rdi]
		0x0f, 5, 0xff,
	}
	for _, tc := range []struct {
		a, b, s uint64
		equal   byte
	}{{1, 2, 0xff00, 0}, {2, 2, 0xff00, 1}, {3, 4, 0xff01, 0}} {
		c := New(b, 0, 0, 5)
		c.Regs[RAX], c.Regs[RDX], c.Regs[RBX], c.Regs[RSI], c.Regs[RDI] = tc.a, 2, 0xffffffff00000004, 0xffff, 14
		if err := c.Run(); err != nil || c.Regs[RBX] != tc.b || c.Regs[RSI] != tc.s || b[14] != tc.equal {
			t.Errorf("%+v: %+v, %v", tc, c, err)
		}
	}
	c := New(code{0x0f, 0x44, 0x07}, 0, 0, 1)
	c.Regs[RAX] = 42
	if err := c.Run(); !errors.Is(err, io.EOF) || c.Regs[RAX] != 42 {
		t.Fatalf("false condition fault: %+v %v", c, err)
	}
}

func TestSignedBranches(t *testing.T) {
	for _, p := range [][2]int64{{-1 << 63, 1}, {1<<63 - 1, -1}, {-3, -3}, {-2, 0}, {0, -1}} {
		a, b := p[0], p[1]
		for op, taken := range map[byte]bool{0x7f: a > b, 0x7d: a >= b, 0x7c: a < b, 0x7e: a <= b} {
			c := New(code{0x48, 0x39, 0xd0, op, 2, 0x0f, 5, 0x0f, 5}, 0, 0, 3)
			c.Regs[RAX], c.Regs[RDX] = uint64(a), uint64(b)
			if err := c.Run(); err != nil || (c.IP == 9) != taken {
				t.Errorf("op %#x comparing %d and %d: ip %d, %v", op, a, b, c.IP, err)
			}
		}
	}
}

func TestShifts(t *testing.T) {
	for _, tc := range []struct {
		insn                 code
		input, result, flags uint64
	}{
		{code{0x48, 0xd1, 0xe8}, 1<<63 | 1, 1 << 62, 0xa07},
		{code{0x48, 0xd1, 0xf8}, 1 << 63, 3 << 62, 0x286},
		{code{0x48, 0xc1, 0xe8, 63}, 1 << 63, 1, 0x202},
		{code{0x48, 0xc1, 0xf8, 64}, 1 << 63, 1 << 63, 0x202},
		{code{0xc1, 0xf8, 34}, 0xfffffff7, 0xfffffffd, 0x283},
		{code{0xd3, 0xe8}, 0x80000000, 1, 0x202},
		{code{0xd1, 0xe0}, 0x80000000, 0, 0xa47},
		{code{0x48, 0xd1, 0xe0}, 1 << 62, 1 << 63, 0xa86},
		{code{0x48, 0xd3, 0xe0}, 1, 1 << 31, 0x206},
		{code{0xc1, 0xe0, 36}, 2, 32, 0x202},
	} {
		c := New(append(tc.insn, 0x0f, 0x05), 0, 0, 2)
		c.Regs[RAX], c.Regs[RCX] = tc.input, 31
		if err := c.Run(); err != nil || c.Regs[RAX] != tc.result || c.Regs[R11] != tc.flags {
			t.Errorf("%x: rax %#x, flags %#x, %v", tc.insn, c.Regs[RAX], c.Regs[R11], err)
		}
	}
}

func TestSignedDivision64(t *testing.T) {
	for _, tc := range []struct{ a, b, q, r int64 }{
		{-9, 4, -2, -1}, {9, -4, -2, 1}, {-9, -4, 2, -1},
		{-1 << 63, 1, -1 << 63, 0}, {-1 << 63, -1 << 63, 1, 0},
	} {
		c := New(code{0x48, 0x99, 0x48, 0xf7, 0xf9, 0x0f, 5}, 0, 0, 3)
		c.Regs[RAX], c.Regs[RCX] = uint64(tc.a), uint64(tc.b)
		if err := c.Run(); err != nil || int64(c.Regs[RAX]) != tc.q || int64(c.Regs[RDX]) != tc.r {
			t.Errorf("%+v: %x, %v", tc, c.Regs, err)
		}
	}
	c := New(code{0x48, 0xf7, 0xf9, 0x0f, 5}, 0, 0, 2)
	c.Regs[RDX], c.Regs[RCX] = 1, 3
	if err := c.Run(); err != nil || c.Regs[RAX] != 0x5555555555555555 || c.Regs[RDX] != 1 {
		t.Fatalf("wide dividend: %x %v", c.Regs, err)
	}
	for _, r := range []Registers{
		{RCX: 0}, {RDX: 1, RCX: 1}, {RAX: 1 << 63, RCX: 1},
		{RDX: ^uint64(0), RAX: 1 << 63, RCX: ^uint64(0)},
	} {
		c := New(code{0x48, 0xf7, 0xf9}, 0, 0, 1)
		c.Regs = r
		if err := c.Run(); !errors.Is(err, ErrDivide) || c.IP != 0 || c.Regs != r {
			t.Fatalf("fault %+v: %x %v", r, c.Regs, err)
		}
	}
}

func TestSignedDivision(t *testing.T) {
	c := New(code{0x99, 0xf7, 0xf9, 0x48, 0x98, 0x0f, 0x05}, 0, 0, 4)
	c.Regs[RAX], c.Regs[RCX] = 0xfffffff7, 4
	if err := c.Run(); err != nil || c.Regs[RAX] != ^uint64(1) || c.Regs[RDX] != 0xffffffff {
		t.Fatalf("signed division: %+v, %v", c, err)
	}
	for _, r := range []Registers{
		{RAX: 1, RCX: 0},
		{RDX: 1, RCX: 1},
		{RDX: 0xffffffff, RAX: 0x80000000, RCX: 0xffffffff},
		{RDX: 0x80000000, RCX: 0xffffffff},
	} {
		c := New(code{0xf7, 0xf9}, 0, 0, 1)
		c.Regs = r
		if err := c.Run(); !errors.Is(err, ErrDivide) || c.IP != 0 || c.Regs != r {
			t.Fatalf("fault %+v: %+v, %v", r, c, err)
		}
	}
}

func TestUnsignedDivision16(t *testing.T) {
	for _, divisor := range []uint64{0, 1, 3} {
		c := New(code{0x66, 0x41, 0xf7, 0xf3, 0x0f, 5}, 0, 0, 2)
		c.Regs[RAX], c.Regs[RDX], c.Regs[R11] = 0xaaaa0001, 0xbbbb0001, divisor
		before := c.Regs
		err := c.Run()
		if divisor <= 1 {
			if !errors.Is(err, ErrDivide) || c.IP != 0 || c.Regs != before {
				t.Fatalf("division fault: %x %v", c.Regs, err)
			}
		} else if err != nil || c.Regs[RAX] != 0xaaaa5555 || c.Regs[RDX] != 0xbbbb0002 {
			t.Fatalf("div r11w: %x %v", c.Regs, err)
		}
	}
}

func TestUnsignedDivision(t *testing.T) {
	d := New(code{0xf7, 0xf1, 0x0f, 5}, 0, 0, 2)
	d.Regs[RDX], d.Regs[RAX], d.Regs[RCX] = 0xffffffff00000001, 0xffffffff00000001, 2
	if err := d.Run(); err != nil || d.Regs[RAX] != 1<<31 || d.Regs[RDX] != 1 {
		t.Fatalf("32-bit division: %+v, %v", d, err)
	}
	b := code{0x49, 0xf7, 0xf7, 0x0f, 5}
	c := New(b, 0, 0, 2)
	c.Regs[RDX], c.Regs[RAX], c.Regs[R15] = 1, 1, 2
	if err := c.Run(); err != nil || c.Regs[RAX] != 1<<63 || c.Regs[RDX] != 1 {
		t.Fatalf("division: %+v, %v", c, err)
	}
	for _, divisor := range []uint64{0, 1, 2} {
		c := New(b, 0, 0, 1)
		c.Regs[RDX], c.Regs[R15] = 2, divisor
		before := c.Regs
		if err := c.Run(); !errors.Is(err, ErrDivide) || c.Regs != before || c.IP != 0 {
			t.Fatalf("divisor %d: %+v, %v", divisor, c, err)
		}
	}
}

func TestUnsignedByteProduct(t *testing.T) {
	for _, tc := range []struct {
		modRM     byte
		ax, flags uint64
	}{
		{0xe1, 0x01fe, 0x801}, // mul cl
		{0xe4, 0x00ff, 0},     // mul ah
		{0x27, 0xfe01, 0x801}, // mul byte ptr [rdi]
	} {
		c := New(code{0xf6, tc.modRM, 0x0f, 5, 0xff}, 0, 0, 2)
		c.Regs[RAX], c.Regs[RCX], c.Regs[RDX], c.Regs[RDI] = 0xabcdef12345601ff, 0xfe02, 42, 4
		c.flags = 0x202 | (tc.flags ^ 0x801)
		if err := c.Run(); err != nil || c.Regs[RAX] != 0xabcdef1234560000|tc.ax || c.Regs[RDX] != 42 || c.flags&0x801 != tc.flags {
			t.Fatalf("mul byte %x: regs=%x flags=%x err=%v", tc.modRM, c.Regs, c.flags, err)
		}
	}
	c := New(code{0xf6, 0x27}, 0, 0, 1)
	c.Regs[RDI], c.Regs[RAX], c.flags = 2, 0x1234, 0xa03
	before := c.Regs
	if err := c.Run(); !errors.Is(err, io.EOF) || c.IP != 0 || c.Regs != before || c.flags != 0xa03 {
		t.Fatalf("mul byte fault: regs=%x flags=%x err=%v", c.Regs, c.flags, err)
	}
}

func TestUnsignedProduct(t *testing.T) {
	for _, tc := range []struct{ input, hi, lo, flags uint64 }{{1000, 0, 2000, 0}, {0xffffffff, 1, 0xfffffffe, 0x801}} {
		c := New(code{0xf7, 0xe2, 0x0f, 5}, 0, 0, 2)
		c.Regs[RAX], c.Regs[RDX], c.flags = tc.input|1<<48, 2|1<<48, 0xa03
		if err := c.Run(); err != nil || c.Regs[RAX] != tc.lo || c.Regs[RDX] != tc.hi || c.flags&0x801 != tc.flags {
			t.Fatalf("mul edx %+v: %x %x %v", tc, c.Regs, c.flags, err)
		}
	}
	for _, tc := range []struct{ input, hi, lo, ip uint64 }{{10, 0, 20, 7}, {1 << 63, 1, 0, 9}} {
		c := New(code{0x48, 0xf7, 0xe6, 0x70, 2, 0x0f, 5, 0x0f, 5}, 0, 0, 3)
		c.Regs[RAX], c.Regs[RSI] = tc.input, 2
		if err := c.Run(); err != nil || c.Regs[RAX] != tc.lo || c.Regs[RDX] != tc.hi || c.IP != tc.ip || c.flags&1 != tc.hi {
			t.Errorf("mul %+v: %+v, %v", tc, c, err)
		}
	}
}

func TestSetOverflowAfterMultiply(t *testing.T) {
	for _, tc := range []struct{ value, want uint64 }{{3, 0}, {1 << 63, 1}} {
		c := New(code{0x48, 0xf7, 0xe5, 0x0f, 0x90, 0xc1}, 0, 0, 2)
		c.Regs[RAX], c.Regs[RBP], c.Regs[RCX] = tc.value, 2, 0xabff
		if err := c.Run(); !errors.Is(err, ErrLimit) || c.Regs[RCX] != 0xab00|tc.want || c.flags&overflowFlag != tc.want<<11 {
			t.Errorf("seto after %#x * 2: rcx %#x flags %#x, %v", tc.value, c.Regs[RCX], c.flags, err)
		}
	}
}

func TestRegisterBitTest(t *testing.T) {
	for _, tc := range []struct{ idx, carry uint64 }{{0, 0}, {31, 1}, {63, 1}, {32, 0}} {
		c := New(code{0x44, 0x0f, 0xa3, 0xc6, 0x0f, 5}, 0, 0, 2)
		c.Regs[RSI], c.Regs[R8] = 0x180000000, tc.idx
		c.flags = 0x247
		if err := c.Run(); err != nil || c.flags != 0x246|tc.carry || c.Regs[RSI] != 0x180000000 {
			t.Errorf("bit %d: %+v, %v", tc.idx, c, err)
		}
	}
}

func TestRegisterBitSet(t *testing.T) {
	for _, tc := range []struct{ before, carry uint64 }{{3, 0}, {3 | 1<<44, 1}} {
		c := New(code{0x48, 0x0f, 0xba, 0xe8, 0x2c}, 0, 0, 1)
		c.Regs[RAX], c.flags = tc.before, 0x247^tc.carry
		if err := c.Run(); !errors.Is(err, ErrLimit) || c.Regs[RAX] != 3|1<<44 || c.flags != 0x246|tc.carry {
			t.Fatalf("bts: rax %#x flags %#x, %v", c.Regs[RAX], c.flags, err)
		}
	}
}

func TestBitScan(t *testing.T) {
	for _, value := range []uint64{0, 1, 0x48, 1 << 63} {
		c := New(code{0x48, 0x0f, 0xbc, 0xc2, 0x0f, 5}, 0, 0, 2)
		c.Regs[RDX] = value
		c.flags |= zeroFlag
		if err := c.Run(); err != nil || (c.flags&zeroFlag != 0) != (value == 0) {
			t.Fatalf("input %#x: %+v, %v", value, c, err)
		}
		if value != 0 && uint64(1)<<c.Regs[RAX] != value&-value {
			t.Errorf("input %#x index %d", value, c.Regs[RAX])
		}
	}
}

type readOnly struct{ code }

func (readOnly) Write(uint64, []byte) error { return io.ErrClosedPipe }

func TestMemoryBitRegisterOffset(t *testing.T) {
	for _, tc := range []struct {
		op       code
		index    uint64
		at       int
		old, new byte
		carry    uint64
	}{
		{code{0x48, 0x0f, 0xab, 0x0f}, 67, 24, 0, 8, 0},
		{code{0x48, 0x0f, 0xa3, 0x0f}, ^uint64(0), 15, 128, 128, 1},
		{code{0x0f, 0xb3, 0x0f}, 0xffffffe0, 12, 3, 2, 1},
		{code{0x66, 0x0f, 0xbb, 0x0f}, 0xffef, 13, 1, 129, 0},
	} {
		b := make(code, 32)
		copy(b, tc.op)
		b[tc.at] = tc.old
		c := New(b, 0, 0, 1)
		c.Regs[RDI], c.Regs[RCX], c.flags = 16, tc.index, 0x247^tc.carry
		if err := c.Run(); !errors.Is(err, ErrLimit) || b[tc.at] != tc.new || c.flags != 0x246|tc.carry {
			t.Errorf("op %x index %#x: %x flags %#x, %v", tc.op, tc.index, b, c.flags, err)
		}
	}
	mem := readOnly{make(code, 24)}
	copy(mem.code, code{0x48, 0x0f, 0xab, 0x0f})
	for index, want := range map[uint64]error{64: io.ErrClosedPipe, 128: io.EOF} {
		c := New(mem, 0, 0, 1)
		c.Regs[RDI], c.Regs[RCX], c.flags = 8, index, 0x247
		if err := c.Run(); !errors.Is(err, want) || c.IP != 0 || c.flags != 0x247 {
			t.Fatalf("fault at bit %d: ip=%d flags=%#x %v", index, c.IP, c.flags, err)
		}
	}
}

func TestMemoryBitTest(t *testing.T) {
	for _, tc := range []struct {
		index byte
		carry uint64
	}{{12, 1}, {13, 0}, {44, 1}} {
		mem := readOnly{code{0x0f, 0xba, 0x27, tc.index, 0, 0x10, 0, 0}}
		c := New(mem, 0, 0, 1)
		c.Regs[RDI], c.flags = 4, 0x247^tc.carry
		if err := c.Run(); !errors.Is(err, ErrLimit) || c.IP != 4 || c.flags != 0x246|tc.carry {
			t.Errorf("bit %d: flags %#x, ip %d, %v", tc.index, c.flags, c.IP, err)
		}
	}
	c := New(code{0x0f, 0xba, 0x27, 12, 0, 0x10}, 0, 0, 1)
	c.Regs[RDI] = 4
	if err := c.Run(); !errors.Is(err, io.EOF) || c.IP != 0 || c.flags != 0x202 {
		t.Fatalf("partial operand: flags %#x, ip %d, %v", c.flags, c.IP, err)
	}
}

func TestExchange(t *testing.T) {
	for _, tc := range []struct {
		op      code
		rax, bx uint64
	}{
		{code{0x86, 0xe0}, 0xffff3412, 0x9876543210}, // al, ah
		{code{0x66, 0x93}, 0xffff3210, 0x9876541234},
		{code{0x93}, 0x76543210, 0xffff1234},
		{code{0x48, 0x93}, 0x9876543210, 0xffff1234},
	} {
		c := New(tc.op, 0, 0, 1)
		c.Regs[RAX], c.Regs[RBX] = 0xffff1234, 0x9876543210
		if err := c.Run(); !errors.Is(err, ErrLimit) || c.Regs[RAX] != tc.rax || c.Regs[RBX] != tc.bx || c.flags != 0x202 {
			t.Errorf("xchg %x: %+v, %v", tc.op, c, err)
		}
	}
}

func TestExchangeMemory(t *testing.T) {
	for _, op := range []code{{0x87, 0x47, 4}, {0xf0, 0x87, 0x47, 4}} {
		b := make(code, 16)
		copy(b, op)
		binary.LittleEndian.PutUint64(b[8:], 0x1122334487654321)
		c := New(readOnly{b}, 0, 0, 1)
		c.Regs[RDI], c.Regs[RAX], c.flags = 4, ^uint64(0), 0x247
		before := c.Regs
		if err := c.Run(); !errors.Is(err, io.ErrClosedPipe) || c.Regs != before || c.flags != 0x247 || c.IP != 0 {
			t.Errorf("write fault %x: %+v, %v", op, c, err)
		}
		c = New(b, 0, 0, 1)
		c.Regs, c.flags = before, 0x247
		if err := c.Run(); !errors.Is(err, ErrLimit) || c.Regs[RAX] != 0x87654321 || binary.LittleEndian.Uint64(b[8:]) != 0x11223344ffffffff || c.flags != 0x247 {
			t.Errorf("xchg %x: %+v, %x, %v", op, c, b, err)
		}
	}
	b := code{0x48, 0x87, 0x00, 0, 7, 0, 0, 0, 0, 0, 0, 0}
	c := New(b, 0, 0, 1)
	c.Regs[RAX] = 4
	if err := c.Run(); !errors.Is(err, ErrLimit) || c.Regs[RAX] != 7 || binary.LittleEndian.Uint64(b[4:]) != 4 {
		t.Fatalf("xchg [rax], rax: %+v, %x, %v", c, b, err)
	}
}

func TestAHFlags(t *testing.T) {
	const base = 0x123456789abc00ef
	for ah := uint64(0); ah < 256; ah++ {
		c := New(code{0x9e, 0x9f}, 0, 0, 2)
		c.Regs[RAX], c.flags, c.backward = base|ah<<8, 0xad7, true
		want := 0xa02 | (ah & 0xd5)
		if err := c.Run(); !errors.Is(err, ErrLimit) || c.Flags() != want|0x400 || c.Regs[RAX] != base|(want&0xff)<<8 {
			t.Fatalf("sahf/lahf %#x: RAX=%#x flags=%#x %v", ah, c.Regs[RAX], c.Flags(), err)
		}
	}
}

func TestPopulationCount(t *testing.T) {
	for _, tc := range []struct {
		op          code
		want, flags uint64
	}{
		{code{0x66, 0xf3, 0x0f, 0xb8, 0xc3}, 0xffffffffffff0000, 0x242},
		{code{0xf3, 0x66, 0x0f, 0xb8, 0xc3}, 0xffffffffffff0000, 0x242},
		{code{0xf3, 0x0f, 0xb8, 0xc3}, 2, 0x202},
		{code{0xf3, 0x48, 0x0f, 0xb8, 0xc3}, 6, 0x202},
		{code{0xf3, 0x48, 0x0f, 0xb8, 0xc0}, 64, 0x202},
	} {
		c := New(tc.op, 0, 0, 1)
		c.Regs[RAX], c.Regs[RBX], c.flags = ^uint64(0), 0xf000000080010000, 0xad7
		if err := c.Run(); !errors.Is(err, ErrLimit) || c.Regs[RAX] != tc.want || c.flags != tc.flags {
			t.Errorf("popcnt %x: RAX=%#x flags=%#x %v", tc.op, c.Regs[RAX], c.flags, err)
		}
	}
	for _, tc := range []struct {
		op   code
		size int
		want uint64
	}{
		{code{0x66, 0xf3, 0x0f, 0xb8, 0x07}, 2, 0xffffffffffff0010},
		{code{0xf3, 0x0f, 0xb8, 0x07}, 4, 32},
		{code{0xf3, 0x48, 0x0f, 0xb8, 0x07}, 8, 64},
	} {
		b := append(tc.op, bytes.Repeat([]byte{0xff}, tc.size)...)
		c := New(b, 0, 0, 1)
		c.Regs[RDI], c.Regs[RAX], c.flags = uint64(len(tc.op)), ^uint64(0), 0xad7
		if err := c.Run(); !errors.Is(err, ErrLimit) || c.Regs[RAX] != tc.want || c.flags != 0x202 {
			t.Errorf("popcnt mem%d: RAX=%#x flags=%#x %v", tc.size, c.Regs[RAX], c.flags, err)
		}
		c = New(b[:len(b)-1], 0, 0, 1)
		c.Regs[RDI], c.Regs[RAX], c.flags = uint64(len(tc.op)), 11, 0xad7
		if err := c.Run(); !errors.Is(err, io.EOF) || c.Regs[RAX] != 11 || c.flags != 0xad7 || c.IP != 0 {
			t.Errorf("short popcnt mem%d: RAX=%#x flags=%#x IP=%d %v", tc.size, c.Regs[RAX], c.flags, c.IP, err)
		}
	}
}

func TestCompareExchange16Bytes(t *testing.T) {
	const lo, hi = 0x12345678abcdef01, 0xfedcba9876543210
	for _, op := range []code{{0x48, 0x0f, 0xc7, 0x0f}, {0xf0, 0x48, 0x0f, 0xc7, 0x0f}} {
		for _, mismatch := range []int{-1, RAX, RDX} {
			b := make(code, 32)
			copy(b, op)
			binary.LittleEndian.PutUint64(b[16:], lo)
			binary.LittleEndian.PutUint64(b[24:], hi)
			regs := Registers{RDI: 16, RAX: lo, RDX: hi, RBX: 0xabcdef0102030405, RCX: 0x9091929394959697}
			want, flags := regs, uint64(0xad7)
			low, high := regs[RBX], regs[RCX]
			if mismatch >= 0 {
				regs[mismatch] ^= 1 << 63
				low, high, flags = lo, hi, flags&^zeroFlag
			}
			before := bytes.Clone(b)
			for _, fault := range []struct {
				mem  Memory
				want error
			}{{readOnly{b}, io.ErrClosedPipe}, {b[:31], io.EOF}} {
				c := New(fault.mem, 0, 0, 1)
				c.Regs, c.flags = regs, flags^zeroFlag
				err := c.Run()
				if !errors.Is(err, fault.want) || c.IP != 0 || c.flags != flags^zeroFlag || c.Regs != regs || !bytes.Equal(b, before) {
					t.Fatalf("cmpxchg16b fault %x: %x %x %v", op, c.Regs, c.flags, err)
				}
			}
			c := New(b, 0, 0, 1)
			c.Regs, c.flags = regs, flags^zeroFlag
			if err := c.Run(); !errors.Is(err, ErrLimit) || c.Regs != want || c.flags != flags ||
				binary.LittleEndian.Uint64(b[16:]) != low || binary.LittleEndian.Uint64(b[24:]) != high {
				t.Fatalf("cmpxchg16b %x mismatch=%d: %x %x %x %v", op, mismatch, c.Regs, c.flags, b, err)
			}
		}
		c := New(append(op, make([]byte, 32)...), 0, 0, 1)
		c.Regs[RDI], c.flags = 15, 0xad7
		if err := c.Run(); err == nil || !strings.Contains(err.Error(), "unaligned") || c.IP != 0 || c.flags != 0xad7 {
			t.Fatalf("unaligned cmpxchg16b %x: %v", op, err)
		}
	}
	b := make(code, 32)
	copy(b, code{0xf0, 0x64, 0x48, 0x0f, 0xc7, 0x0f}) // lock cmpxchg16b %fs:(%rdi)
	c := New(b, 0, 0, 1)
	c.Regs[FSBase], c.Regs[RDI], c.Regs[RBX] = 1, 15, 7
	if err := c.Run(); !errors.Is(err, ErrLimit) || c.flags != 0x242 || binary.LittleEndian.Uint64(b[16:]) != 7 {
		t.Fatalf("FS-relative cmpxchg16b: %x %#x %v", b, c.flags, err)
	}
}

func TestCompareExchange8Bytes(t *testing.T) {
	const old = 0x12345678fedcba98
	for _, equal := range []bool{false, true} {
		for _, locked := range []bool{false, true} {
			b := code{0x0f, 0xc7, 0x0f, 0x0f, 5}
			if locked {
				b = append(code{0xf0}, b...)
			}
			b = binary.LittleEndian.AppendUint64(b, old)
			c := New(b, 0, 0, 2)
			c.Regs[RDI], c.Regs[RAX], c.Regs[RDX] = uint64(len(b)-8), 0xaaaaaaaafedcba98, 0xbbbbbbbb12345678
			c.Regs[RBX], c.Regs[RCX], c.flags = 0x1111111122222222, 0x3333333344444444, 0xad7
			want := c.Regs
			value, flags := uint64(0x4444444422222222), uint64(0xad7)
			if !equal {
				c.Regs[RDX]++
				want[RAX], want[RDX] = 0xfedcba98, 0x12345678
				value, flags = old, flags&^zeroFlag
			}
			check := New(readOnly{b}, 0, 0, 1)
			check.Regs, check.flags = c.Regs, c.flags
			if err := check.Run(); !errors.Is(err, io.ErrClosedPipe) || check.IP != 0 || check.Regs != c.Regs || check.flags != c.flags {
				t.Fatalf("read-only cmpxchg8b equal=%t: %v", equal, err)
			}
			if err := c.Run(); err != nil || c.flags != flags || c.Regs[RAX] != want[RAX] || c.Regs[RDX] != want[RDX] ||
				binary.LittleEndian.Uint64(b[len(b)-8:]) != value {
				t.Fatalf("cmpxchg8b equal=%t locked=%t: %x %x %x %v", equal, locked, c.Regs, c.flags, b, err)
			}
		}
	}
}

func TestConditionalMovesParityAndOverflow(t *testing.T) {
	for _, tc := range []struct {
		op     byte
		mask   uint64
		invert bool
	}{{0x40, overflowFlag, false}, {0x41, overflowFlag, true}, {0x4a, 4, false}, {0x4b, 4, true}} {
		for _, flag := range []uint64{0, tc.mask} {
			c := New(code{0x66, 0x0f, tc.op, 0xc2, 0x0f, 5}, 0, 0, 2)
			c.Regs[RAX], c.Regs[RDX], c.flags = 0xabcde123, 0x67890, 0x202|flag
			want := uint64(0xabcde123)
			if (flag != 0) != tc.invert {
				want = 0xabcd7890
			}
			if err := c.Run(); err != nil || c.Regs[RAX] != want || c.flags != 0x202|flag {
				t.Fatalf("cmov %x flags %x: %x %v", tc.op, flag, c.Regs[RAX], err)
			}
		}
	}
}

func TestCompareExchangeByte(t *testing.T) {
	for _, tc := range []struct {
		al, want byte
		flags    uint64
	}{{0x80, 0x42, 0x246}, {0x7f, 0x80, 0xa87}} {
		b := code{0xf0, 0x41, 0x0f, 0xb0, 0x54, 0x24, 4, 0x0f, 5, 0x80, 0x43}
		const upper = 0xabcdef0123456700
		regs := Registers{R12: 5, RAX: upper | uint64(tc.al), RDX: 0x142}
		c := New(readOnly{b}, 0, 0, 1)
		c.Regs = regs
		if err := c.Run(); !errors.Is(err, io.ErrClosedPipe) || c.Regs != regs || c.flags != 0x202 || c.IP != 0 {
			t.Fatalf("read-only cmpxchgb: %x %v", c.Regs, err)
		}
		c = New(b, 0, 0, 2)
		c.Regs = regs
		if err := c.Run(); err != nil || c.flags != tc.flags || b[9] != tc.want || b[10] != 0x43 || c.Regs[RAX] != upper|0x80 {
			t.Errorf("cmpxchgb al=%x: data=%x rax=%x flags=%x err=%v", tc.al, b[9:], c.Regs[RAX], c.flags, err)
		}
	}
}

func TestCompareExchange(t *testing.T) {
	for _, equal := range []bool{false, true} {
		b := code{0xf0, 0x0f, 0xb1, 0x0f, 0x0f, 5, 7, 0, 0, 0}
		c := New(b, 0, 0, 2)
		c.Regs[RDI], c.Regs[RCX] = 6, 9
		want := byte(7)
		if equal {
			c.Regs[RAX] = 7
			want = 9
		}
		if err := c.Run(); err != nil || (c.flags&zeroFlag != 0) != equal || b[6] != want || c.Regs[RAX] != 7 {
			t.Errorf("equal %v: %+v %x, %v", equal, c, b, err)
		}
		c = New(readOnly{b}, 0, 0, 1)
		c.Regs[RDI] = 6
		if equal {
			c.Regs[RAX] = uint64(b[6])
		}
		before := c.Regs
		if err := c.Run(); !errors.Is(err, io.ErrClosedPipe) || c.Regs != before || c.IP != 0 || c.flags != 0x202 {
			t.Errorf("read-only equal %v: %+v, %v", equal, c, err)
		}
	}
}

func TestSubtractWithBorrow(t *testing.T) {
	c := New(code{0x19, 0xc0, 0x0f, 5}, 0, 0, 2)
	c.Regs[RAX] = 0xffffffff
	c.flags |= 1
	if err := c.Run(); err != nil || c.Regs[RAX] != 0xffffffff || c.flags != 0x297 {
		t.Fatalf("sbb: %+v, %v", c, err)
	}
}

func TestMemoryUpdate(t *testing.T) {
	b := code{0x48, 0xff, 0x0f, 0x0f, 5, 1, 0, 0, 0, 0, 0, 0, 0}
	c := New(readOnly{b}, 0, 0, 2)
	c.Regs[RDI] = 5
	if err := c.Run(); !errors.Is(err, io.ErrClosedPipe) || c.IP != 0 || c.flags != 0x202 || b[5] != 1 {
		t.Fatalf("read-only decrement: %+v, %v", c, err)
	}
	c = New(b, 0, 0, 2)
	c.Regs[RDI] = 5
	if err := c.Run(); err != nil || c.flags != 0x246 || binary.LittleEndian.Uint64(b[5:]) != 0 {
		t.Fatalf("decrement: %+v, %v", c, err)
	}
}

func TestLockedAND(t *testing.T) {
	b := code{0xf0, 0x20, 0x0a, 0x0f, 5, 0xf3, 0xff}
	c := New(b, 0, 0, 2)
	c.Regs[RDX], c.Regs[RCX] = 5, 15
	if err := c.Run(); err != nil || b[5] != 3 || b[6] != 0xff || c.flags != 0x206 {
		t.Fatalf("locked AND: %x flags=%x %v", b, c.flags, err)
	}
	c = New(code{0xf0, 0x20, 0xca}, 0, 0, 1)
	if err := c.Run(); err == nil || c.IP != 0 {
		t.Fatalf("accepted LOCK with register destination: %v", err)
	}
}

func TestLockedXOR(t *testing.T) {
	b := make(code, 32)
	copy(b, code{0xf0, 0x48, 0x31, 0x43, 0x18, 0x0f, 5})
	binary.LittleEndian.PutUint64(b[24:], 0x8000000000000001)
	c := New(b, 0, 0, 2)
	c.Regs[RAX], c.flags = 0x8000000000000002, 0xa03
	if err := c.Run(); err != nil || binary.LittleEndian.Uint64(b[24:]) != 3 || c.flags != 0x206 || c.Regs[RAX] != 0x8000000000000002 {
		t.Fatalf("locked xor: %x, flags=%#x, %v", b, c.flags, err)
	}
	c = New(readOnly{b}, 0, 0, 1)
	c.Regs[RAX] = 3
	if err := c.Run(); !errors.Is(err, io.ErrClosedPipe) || c.IP != 0 || c.flags != 0x202 || b[24] != 3 {
		t.Fatalf("failed xor: %x, flags=%#x, %v", b, c.flags, err)
	}
	c = New(code{0xf0, 0x31, 0xc0}, 0, 0, 1)
	if err := c.Run(); err == nil || c.IP != 0 {
		t.Fatalf("accepted lock xor to register: %v", err)
	}
}

func TestLockedOR(t *testing.T) {
	b := code{0xf0, 0x44, 0x09, 0x07, 0x0f, 5, 2, 0, 0, 0}
	c := New(b, 0, 0, 2)
	c.Regs[RDI], c.Regs[R8] = 6, 1
	if err := c.Run(); err != nil || binary.LittleEndian.Uint32(b[6:]) != 3 || c.flags != 0x206 {
		t.Fatalf("locked OR: %x, %+v, %v", b, c, err)
	}
	c = New(readOnly{b}, 0, 0, 1)
	c.Regs[RDI], c.Regs[R8] = 6, 4
	if err := c.Run(); !errors.Is(err, io.ErrClosedPipe) || b[6] != 3 || c.flags != 0x202 || c.IP != 0 {
		t.Fatalf("read-only OR: %x, %+v, %v", b, c, err)
	}
}

func TestDoubleShift(t *testing.T) {
	for _, tc := range []struct {
		op, count   byte
		want, flags uint64
	}{
		{0xa4, 1, 3, 0xa07}, {0xac, 1, 0xc0000000, 0x287}, {0xa4, 32, 0x80000001, 0x202},
	} {
		c := New(code{0x0f, tc.op, 0xc8, tc.count, 0x0f, 5}, 0, 0, 2)
		c.Regs[RAX], c.Regs[RCX] = 0xdeadbeef80000001, 0x80000001
		if err := c.Run(); err != nil || c.Regs[RAX] != tc.want || c.flags != tc.flags {
			t.Errorf("%+v: %#x flags %#x %v", tc, c.Regs[RAX], c.flags, err)
		}
	}
	c := New(code{0x48, 0x0f, 0xa4, 0xd0, 8, 0x0f, 5}, 0, 0, 2)
	c.Regs[RAX], c.Regs[RDX] = 0x1122334455667788, 0xaa00000000000000
	if err := c.Run(); err != nil || c.Regs[RAX] != 0x22334455667788aa {
		t.Fatalf("shld: %x %v", c.Regs, err)
	}
}

func TestBitComplement(t *testing.T) {
	for _, tc := range []struct{ in, index, want, carry uint64 }{
		{1 << 63, 63, 0, 1}, {2, 64, 3, 0}, {7, 65, 5, 1},
	} {
		c := New(code{0x48, 0x0f, 0xbb, 0xc3, 0x0f, 5}, 0, 0, 2)
		c.Regs[RBX], c.Regs[RAX] = tc.in, tc.index
		if err := c.Run(); err != nil || c.Regs[RBX] != tc.want || c.flags&1 != tc.carry {
			t.Errorf("btc %+v: %x flags %x, %v", tc, c.Regs[RBX], c.flags, err)
		}
	}
}

func TestLockedBitSet(t *testing.T) {
	b := make(code, 24)
	copy(b, code{0xf0, 0x0f, 0xba, 0x6b, 4, 29, 0x0f, 5})
	binary.LittleEndian.PutUint64(b[16:], 0x123400000007)
	for _, carry := range []uint64{0, 1} {
		c := New(b, 0, 0, 2)
		c.Regs[RBX], c.flags = 12, 0x247^carry
		if err := c.Run(); err != nil || binary.LittleEndian.Uint64(b[16:]) != 0x123420000007 || c.flags != 0x246|carry {
			t.Fatalf("locked bts: %x, %#x, %v", b, c.flags, err)
		}
	}
	c := New(readOnly{b}, 0, 0, 1)
	c.Regs[RBX] = 12
	if err := c.Run(); !errors.Is(err, io.ErrClosedPipe) || c.flags != 0x202 || c.IP != 0 {
		t.Fatalf("read-only bts: %#x, %v", c.flags, err)
	}
}

func TestBitReset(t *testing.T) {
	b := make(code, 32)
	copy(b, code{0xf0, 0x48, 0x0f, 0xba, 0x37, 32, 0x0f, 5})
	c := New(b, 0, 0, 2)
	c.Regs[RDI] = 16
	binary.LittleEndian.PutUint64(b[16:], 1<<32|7)
	if err := c.Run(); err != nil || binary.LittleEndian.Uint64(b[16:]) != 7 || c.flags != 0x203 {
		t.Fatalf("btr memory: %x, %#x, %v", b, c.flags, err)
	}
	c = New(readOnly{b}, 0, 0, 1)
	c.Regs[RDI], c.flags = 16, 0x203
	if err := c.Run(); !errors.Is(err, io.ErrClosedPipe) || c.flags != 0x203 || c.IP != 0 {
		t.Fatalf("read-only btr: %#x, %v", c.flags, err)
	}
	c = New(code{0x0f, 0xb3, 0xc8, 0x0f, 5}, 0, 0, 2)
	c.Regs[RAX], c.Regs[RCX] = 0xffffffff00000003, 33
	if err := c.Run(); err != nil || c.Regs[RAX] != 1 || c.flags != 0x203 {
		t.Fatalf("btr register: %x %v", c.Regs, err)
	}
}

func TestRotateThroughCarry(t *testing.T) {
	for _, tc := range []struct{ value, flags, result, want uint64 }{
		{2, 0x247, 1<<63 | 1, 0xa46},
		{1<<63 | 1, 0x246, 1 << 62, 0xa47},
		{1 << 63, 0xa47, 3 << 62, 0x246},
	} {
		c := New(code{0x48, 0xd1, 0xda, 0x0f, 5}, 0, 0, 2)
		c.flags, c.Regs[RDX] = tc.flags, tc.value
		if err := c.Run(); err != nil || c.Regs[RDX] != tc.result || c.flags != tc.want {
			t.Fatalf("rcr %+v: %x %x %v", tc, c.Regs[RDX], c.flags, err)
		}
	}
}

func TestRotateAndScan(t *testing.T) {
	for _, tc := range []struct {
		insn            code
		in, want, flags uint64
	}{
		{code{0xd1, 0xc8}, 1, 1 << 31, 0xa47},
		{code{0x48, 0xd1, 0xc0}, 1 << 63, 1, 0xa47},
		{code{0xc1, 0xc8, 32}, ^uint64(0), 0xffffffff, 0x246},
		{code{0x66, 0xc1, 0xc0, 4}, 0xdead8001, 0xdead0018, 0x246},
		{code{0x48, 0x0f, 0xbd, 0xc0}, 1<<63 | 1, 63, 0x206},
		{code{0x0f, 0xbd, 0xc0}, 0, 0, 0x246},
	} {
		c := New(append(tc.insn, 0x0f, 5), 0, 0, 2)
		c.Regs[RAX], c.flags = tc.in, 0x246
		if err := c.Run(); err != nil || c.Regs[RAX] != tc.want || c.Regs[R11] != tc.flags {
			t.Errorf("%x: rax %x flags %x: %v", tc.insn, c.Regs[RAX], c.Regs[R11], err)
		}
	}
}

func TestBackwardCopy(t *testing.T) {
	b := make(code, 32)
	copy(b, code{0xfd, 0x31, 0xc0, 0xf3, 0xa5, 0x0f, 5, 0xfc, 0x0f, 5})
	copy(b[16:], "abcdefghXXXX")
	c := New(b, 0, 0, 7)
	c.Regs[RSI], c.Regs[RDI], c.Regs[RCX] = 20, 24, 2
	if err := c.Run(); err != nil || string(b[16:28]) != "abcdabcdefgh" || c.Regs[R11]&(1<<10) == 0 || c.Regs[RSI] != 12 || c.Regs[RDI] != 16 {
		t.Fatalf("reverse copy %q: %x %v", b[16:], c.Regs, err)
	}
	if err := c.Run(); err != nil || c.Regs[R11]&(1<<10) != 0 {
		t.Fatalf("cld: %v", err)
	}
}

func TestLockedArithmetic(t *testing.T) {
	b := make(code, 48)
	copy(b, code{
		0xf0, 0xff, 0x07, 0xf0, 0xff, 0x0f, // inc, dec
		0xf0, 0x01, 0x07, 0xf0, 0x29, 0x07, // add, sub
		0xf0, 0x0f, 0xc1, 0x07, 0x0f, 5, // xadd
	})
	binary.LittleEndian.PutUint32(b[32:], 0xffffffff)
	c := New(b, 0, 0, 6)
	c.Regs[RAX], c.Regs[RDI] = 1, 32
	if err := c.Run(); err != nil || c.Regs[RAX] != 0xffffffff || c.flags != 0x257 || binary.LittleEndian.Uint32(b[32:]) != 0 {
		t.Fatalf("locked arithmetic %x: %x %v", b, c.Regs, err)
	}
	c = New(readOnly{b}, 12, 0, 1)
	c.Regs[RAX], c.Regs[RDI] = 1, 32
	if err := c.Run(); !errors.Is(err, io.ErrClosedPipe) || c.flags != 0x202 || c.Regs[RAX] != 1 {
		t.Fatalf("failed xadd: %x %v", c.Regs, err)
	}
}

func TestWideProduct(t *testing.T) {
	c := New(code{0x0f, 0x18, 0x08, 0x48, 0xf7, 0xe9, 0x0f, 5}, 0, 0, 3)
	c.Regs[RAX], c.Regs[RCX] = 1<<63, 3
	if err := c.Run(); err != nil || c.Regs[RAX] != 1<<63 || c.Regs[RDX] != ^uint64(1) || c.flags&0x801 != 0x801 {
		t.Fatalf("wide product: %x, %v", c.Regs, err)
	}
}

func TestMultiply(t *testing.T) {
	for _, tc := range []struct {
		insn       code
		a, b, want uint64
		overflow   bool
	}{
		{code{0x48, 0x6b, 0xc2, 0xfd}, 0, 7, ^uint64(20), false},
		{code{0x48, 0x0f, 0xaf, 0xc2}, 1 << 63, ^uint64(0), 1 << 63, true},
		{code{0x48, 0x0f, 0xaf, 0xc2}, ^uint64(0), ^uint64(0), 1, false},
		{code{0x0f, 0xaf, 0xc2}, 0x7fffffff, 2, 0xfffffffe, true},
	} {
		c := New(append(tc.insn, 0x0f, 5), 0, 0, 2)
		c.Regs[RAX], c.Regs[RDX] = tc.a, tc.b
		if err := c.Run(); err != nil || c.Regs[RAX] != tc.want || (c.flags&1 != 0) != tc.overflow || (c.flags&overflowFlag != 0) != tc.overflow {
			t.Errorf("%x: %+v, %v", tc.insn, c, err)
		}
	}
}

func TestStringCopyFault(t *testing.T) {
	if err := New(code{0x64, 0xa4}, 0, 0, 1).Run(); err == nil || !strings.Contains(err.Error(), "unsupported prefix") {
		t.Fatalf("FS MOVSB: %v", err)
	}
	b := make(code, 28)
	copy(b, code{0xf3, 0x48, 0xa5})
	binary.LittleEndian.PutUint64(b[4:], 42)
	c := New(b, 0, 0, 3)
	c.Regs[RSI], c.Regs[RDI], c.Regs[RCX] = 4, 16, 2
	if err := c.Run(); !errors.Is(err, io.EOF) || c.IP != 0 || c.Regs[RSI] != 12 || c.Regs[RDI] != 24 || c.Regs[RCX] != 1 || binary.LittleEndian.Uint64(b[16:]) != 42 {
		t.Fatalf("copy: %+v, %v", c, err)
	}
}
