package cpu

import (
	"strings"
	"testing"

	"github.com/Sanjeever/lxnt/internal/loader"
)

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
