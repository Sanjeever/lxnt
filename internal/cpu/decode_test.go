package cpu

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/Sanjeever/lxnt/internal/loader"
)

func TestDecodeStorePrefixes(t *testing.T) {
	b := make(code, 64)
	copy(b, code{0xf3, 0xaa, 0xaa, 0x48, 0xab, 0x0f, 5}) // rep stosb; stosb; stosq; syscall
	c := New(b, 0, 0, 11)
	c.decoder.seen = decodeSlots - 1
	for _, dst := range []uint64{32, 48} {
		c.IP = 0
		c.Regs[RAX], c.Regs[RCX], c.Regs[RDI] = 0x0102030405060708, 2, dst
		err := c.Run()
		want := []byte{8, 8, 8, 8, 7, 6, 5, 4, 3, 2, 1}
		if err != nil || c.Regs[RDI] != dst+11 || !bytes.Equal(b[dst:dst+11], want) {
			t.Fatalf("stores at %d: rdi=%d data=%x err=%v", dst, c.Regs[RDI], b[dst:dst+11], err)
		}
	}
	// 在相同地址将 REX.W 换成非法 LOCK，不能沿用已缓存的 STOSQ。
	b[3] = 0xf0
	c.IP = 3
	if err := c.Run(); err == nil || !strings.Contains(err.Error(), "unsupported prefix at 0x3") || c.IP != 3 || c.Remaining() != 0 {
		t.Fatalf("lock stosd: ip=%d remaining=%d err=%v", c.IP, c.Remaining(), err)
	}
}

func TestDecodeBitAddress(t *testing.T) {
	b := make(code, 80)
	copy(b, code{0x48, 0x0f, 0xab, 0x0f, 0x0f, 5}) // bts [rdi],rcx; syscall
	c := New(b, 0, 0, 6)
	c.decoder.seen = decodeSlots - 1
	// 连续命中时，基址和位偏移都取本次的寄存器值。
	for i, index := range []uint64{1, 66, ^uint64(0)} {
		c.IP = 0
		c.Regs[RDI], c.Regs[RCX] = uint64(24+24*i), index
		if err := c.Run(); err != nil {
			t.Fatal(err)
		}
	}
	if b[24] != 2 || b[56] != 4 || b[71] != 128 {
		t.Fatalf("bit sets: %x", b[24:])
	}
}

func BenchmarkDecodeLoop(b *testing.B) {
	// 每轮读取一页，混合无前缀、单 REX 和带必需前缀的向量指令。
	program := code{
		0x8b, 0x06, // mov eax,[rsi]
		0x41, 0x01, 0xc0, // add r8d,eax
		0xf3, 0x0f, 0x6f, 0x06, // movdqu xmm0,[rsi]
		0x66, 0x0f, 0xfe, 0xc8, // paddd xmm1,xmm0
		0x48, 0x83, 0xc6, 0x10, // add rsi,16
		0x48, 0x39, 0xfe, // cmp rsi,rdi
		0x75, 0xea, // jne loop
		0x0f, 5, // syscall
	}
	m := new(loader.Memory)
	ip, ok := m.MapFile(0, 4096, true, false, true, false, program)
	if !ok {
		b.Fatal("map code")
	}
	data := make([]byte, 4096)
	for i := 0; i < len(data); i += 16 {
		data[i] = 1
	}
	base, ok := m.MapFile(0, 4096, true, false, false, false, data)
	if !ok {
		b.Fatal("map data")
	}
	const steps = 7*256 + 1
	c := New(m, ip, 0, uint64(b.N+1)*steps)
	c.decoder.seen = decodeSlots - 1
	c.Regs[RSI], c.Regs[RDI] = base, base+4096
	if err := c.Run(); err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for range b.N {
		c.IP, c.Regs[RSI] = ip, base
		if err := c.Run(); err != nil {
			b.Fatal(err)
		}
	}
	b.StopTimer()
	want := uint32(b.N+1) * 256
	if c.Remaining() != 0 || c.Regs[R8] != uint64(want) || binary.LittleEndian.Uint32(c.xmm[1][:]) != want {
		b.Fatalf("remaining=%d r8=%d xmm1=%x want=%d", c.Remaining(), c.Regs[R8], c.xmm[1], want)
	}
	b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N)/steps, "ns/inst")
}

func TestDecodeAfterCodeChange(t *testing.T) {
	b := make(code, 32)
	copy(b, code{0xb8, 1, 0, 0, 0, 0x0f, 5}) // mov eax, 1; syscall
	c := New(b, 0, 0, 2*decodeSlots+6)
	for range decodeSlots {
		c.IP = 0
		if err := c.Run(); err != nil || c.Regs[RAX] != 1 {
			t.Fatalf("warm loop: %d %v", c.Regs[RAX], err)
		}
	}
	if c.decoder.slots == nil {
		t.Fatal("missing decode table")
	}
	b[1] = 2
	c.IP = 0
	if err := c.Run(); err != nil || c.Regs[RAX] != 2 {
		t.Fatalf("modified immediate: %d %v", c.Regs[RAX], err)
	}
	other := append(code(nil), b...)
	other[1] = 3
	child := c.Fork(other)
	child.IP = 0
	if err := child.Run(); err != nil || child.Regs[RAX] != 3 {
		t.Fatalf("child mapping: %d %v", child.Regs[RAX], err)
	}
	c.Replace(b, 0, 0)
	if err := c.Run(); err != nil || c.Regs[RAX] != 2 || c.Remaining() != 0 {
		t.Fatalf("exec: %d %d %v", c.Regs[RAX], c.Remaining(), err)
	}
}

func TestDecodeRegisterLoopBudget(t *testing.T) {
	b := make(code, 32)
	copy(b, code{
		0x48, 0x89, 0xd8, // mov rax,rbx
		0x48, 0x01, 0xd0, // add rax,rdx
		0x49, 0x83, 0xd0, 0, // adc r8,0
		0x4d, 0x89, 0xc1, // mov r9,r8
		0xeb, 0xf1, // jmp loop
	})
	c := New(b, 0, 0, 4096+2)
	c.decoder.seen = decodeSlots - 1
	c.Regs[RBX], c.Regs[RDX] = ^uint64(0), 1
	// 819 轮后，本时间片只够执行下一轮的 MOV，总预算则在 ADC 后耗尽。
	if err := c.RunSlice(); err != ErrYield || c.IP != 3 || c.Remaining() != 2 ||
		c.Regs[RAX] != ^uint64(0) || c.Regs[R8] != 819 || c.Regs[R9] != 819 {
		t.Fatalf("yield: ip=%d remaining=%d regs=%x err=%v", c.IP, c.Remaining(), c.Regs, err)
	}
	if err := c.RunSlice(); !errors.Is(err, ErrLimit) || c.IP != 10 || c.Remaining() != 0 ||
		c.Regs[RAX] != 0 || c.Regs[R8] != 820 || c.Regs[R9] != 819 {
		t.Fatalf("limit: ip=%d remaining=%d regs=%x err=%v", c.IP, c.Remaining(), c.Regs, err)
	}
}

func TestDecodeRegisterLoopReadFault(t *testing.T) {
	b := make(code, 32)
	copy(b, code{
		0x48, 0x89, 0xd8, // mov rax,rbx
		0x48, 0x01, 0xd0, // add rax,rdx
		0x49, 0x83, 0xd0, 0, // adc r8,0
		0x4c, 0x03, 0x0f, // add r9,[rdi]
		0x0f, 5, // syscall
	})
	c := New(b, 0, 0, 4*5+4+5)
	c.decoder.seen = decodeSlots - 1
	c.Regs[RBX], c.Regs[RDX], c.Regs[RDI] = ^uint64(0), 1, 24
	b[24] = 3
	for range 4 {
		c.IP = 0
		if err := c.Run(); err != nil {
			t.Fatal(err)
		}
	}
	// 先在命中时触发读故障，再改写窗口后段的立即数，检查两次 ADC 的结果和标志。
	c.IP, c.Regs[RDI] = 0, 25
	if err := c.Run(); !errors.Is(err, io.EOF) || c.IP != 10 || c.Remaining() != 5 ||
		c.Regs[R8] != 5 || c.Regs[R9] != 12 || c.Flags() != 0x206 {
		t.Fatalf("cached read fault: ip=%d remaining=%d regs=%x flags=%#x err=%v", c.IP, c.Remaining(), c.Regs, c.Flags(), err)
	}
	b[9] = 0xfe // adc r8,-2
	c.IP, c.Regs[R8] = 0, 4
	if err := c.Run(); !errors.Is(err, io.EOF) || c.IP != 10 || c.Remaining() != 1 ||
		c.Regs[R8] != 3 || c.Regs[R9] != 12 || c.Flags() != 0x217 {
		t.Fatalf("read fault: ip=%d remaining=%d regs=%x flags=%#x err=%v", c.IP, c.Remaining(), c.Regs, c.Flags(), err)
	}
}

func TestDecodeRegisterWindowEnd(t *testing.T) {
	b := make(code, 40)
	copy(b, code{
		0x48, 0xb8, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, // mov rax,-1
		0x48, 0x01, 0xd8, // add rax,rbx
		0x49, 0x83, 0xd0, 1, // adc r8,1
		0x0f, 5, // syscall
	})
	c := New(b, 0, 0, 12)
	c.decoder.seen = decodeSlots - 1
	c.Regs[RBX] = 1
	for _, imm := range []byte{1, 1, 7} {
		// ADC 只有前两个字节落在首条指令的 15 字节窗口内。
		b[16] = imm
		c.IP, c.Regs[R8] = 0, 0
		if err := c.Run(); err != nil || c.Regs[R8] != uint64(imm)+1 {
			t.Fatalf("adc %d: r8=%d err=%v", imm, c.Regs[R8], err)
		}
	}
}

func TestDecodeRegisterLoopAfterFork(t *testing.T) {
	b := make(code, 32)
	copy(b, code{
		0x48, 0x89, 0xd8, // mov rax,rbx
		0x48, 0x83, 0xc0, 1, // add rax,1
		0x0f, 5, // syscall
	})
	c := New(b, 0, 0, 8)
	c.decoder.seen = decodeSlots - 1
	c.Regs[RBX] = 8
	if err := c.Run(); err != nil || c.Regs[RAX] != 9 {
		t.Fatalf("first run: rax=%d err=%v", c.Regs[RAX], err)
	}
	// 子进程只替换第二条指令的缓存，父进程仍能命中第一条指令。
	other := append(code(nil), b...)
	other[6] = 2
	child := c.Fork(other)
	child.IP = 3
	if err := child.Run(); err != nil || child.Regs[RAX] != 11 {
		t.Fatalf("child: rax=%d err=%v", child.Regs[RAX], err)
	}
	c.IP = 0
	if err := c.Run(); err != nil || c.Regs[RAX] != 9 || c.Remaining() != 0 {
		t.Fatalf("parent: rax=%d remaining=%d err=%v", c.Regs[RAX], c.Remaining(), err)
	}
}

func TestDecodeRegisterLoopAcrossProtectedPage(t *testing.T) {
	m := new(loader.Memory)
	b := make([]byte, 8192)
	copy(b[4093:], code{
		0x48, 0x89, 0xd8, // mov rax,rbx
		0x48, 0x01, 0xd0, // add rax,rdx
		0x0f, 5, // syscall
	})
	base, ok := m.MapFile(0, 8192, true, false, true, false, b)
	if !ok {
		t.Fatal("map")
	}
	c := New(m, base+4093, 0, 8)
	c.decoder.seen = decodeSlots - 1
	c.Regs[RBX], c.Regs[RDX] = 3, 4
	for range 2 {
		c.IP = base + 4093
		if err := c.Run(); err != nil || c.Regs[RAX] != 7 {
			t.Fatalf("warm loop: rax=%d err=%v", c.Regs[RAX], err)
		}
	}
	if !m.Protect(base+4096, 4096, true, false) {
		t.Fatal("protect")
	}
	c.IP = base + 4093
	if err := c.Run(); err == nil || !strings.Contains(err.Error(), "fetch at") ||
		c.IP != base+4096 || c.Regs[RAX] != 3 || c.Remaining() != 0 {
		t.Fatalf("revoked execute: ip=%#x rax=%d remaining=%d err=%v", c.IP, c.Regs[RAX], c.Remaining(), err)
	}
}

func TestDecodeAfterCachedJump(t *testing.T) {
	b := make(code, 32)
	copy(b, code{0xeb, 28}) // jmp 30
	copy(b[30:], code{0x0f, 5})
	c := New(b, 0, 0, 4)
	c.decoder.seen = decodeSlots - 1
	if err := c.Run(); err != nil || c.IP != 32 {
		t.Fatalf("first jump: ip=%d err=%v", c.IP, err)
	}
	// 命中跳转指令后，末尾被截断的指令不能沿用上次成功解码的结果。
	c.IP = 0
	b[30] = 0xb8 // mov eax, imm32
	if err := c.Run(); err == nil || !strings.Contains(err.Error(), "fetch at") || c.IP != 30 || c.Remaining() != 0 {
		t.Fatalf("short fetch: ip=%d remaining=%d err=%v", c.IP, c.Remaining(), err)
	}
}

func TestDecodeAcrossProtectedPage(t *testing.T) {
	m := new(loader.Memory)
	b := make([]byte, 8192)
	copy(b[4095:], []byte{0x0f, 5})
	base, ok := m.MapFile(0, 8192, true, false, true, false, b)
	if !ok {
		t.Fatal("map")
	}
	ip := base + 4095
	c := New(m, ip, 0, 3)
	c.decoder.seen = decodeSlots - 1
	if err := c.Run(); err != nil || c.IP != ip+2 {
		t.Fatalf("cross-page syscall: %v", err)
	}
	if !m.Protect(base+4096, 4096, true, false) {
		t.Fatal("protect next page")
	}
	c.IP = ip
	if err := c.Run(); err == nil || !strings.Contains(err.Error(), "fetch at") || c.IP != ip {
		t.Fatalf("truncated syscall: %v", err)
	}
	if !m.Protect(base, 4096, true, false) {
		t.Fatal("protect first page")
	}
	if err := c.Run(); err == nil || !strings.Contains(err.Error(), "fetch at") || c.IP != ip {
		t.Fatalf("revoked execute permission: %v", err)
	}
}
