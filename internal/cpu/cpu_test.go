package cpu

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Sanjeever/lxnt/internal/loader"
)

type code []byte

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

func TestLimitAndFaults(t *testing.T) {
	if err := New(code{0xeb, 0xfe}, 0, 0, 100).Run(); !errors.Is(err, ErrLimit) {
		t.Fatalf("loop: %v", err)
	}
	for _, b := range []code{{0x0f}, {0xe9, 1, 0, 0, 0}, {0x48, 0x8d}} {
		if err := New(b, 0, 0, 5).Run(); !errors.Is(err, io.EOF) {
			t.Errorf("fetch %x: %v", b, err)
		}
	}
	for _, b := range []code{{0xf4}, {0xff, 0xe0}, {0x8b, 0x00}, {0xf0, 0x0f, 0x05}} {
		if err := New(b, 0, 0, 5).Run(); err == nil || !strings.Contains(err.Error(), "unsupported") {
			t.Errorf("instruction %x: %v", b, err)
		}
	}
}

func TestReferenceStops(t *testing.T) {
	dir := os.Getenv("LXNT_REFERENCE")
	if dir == "" {
		t.Skip("set LXNT_REFERENCE to the Linux artifact directory")
	}
	f, err := os.Open(filepath.Join(dir, "hello"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := loader.Read(f)
	if err != nil {
		t.Fatal(err)
	}
	m, err := img.Map("hello")
	if err != nil {
		t.Fatal(err)
	}
	for _, short := range []bool{false, true} {
		c := New(m, img.Entry, m.StackPointer, 50)
		status := uint64(42)
		for i, want := range []string{"LXNT\n", "ok\n"} {
			if err := c.Run(); err != nil {
				t.Fatal(err)
			}
			b := make([]byte, len(want))
			if c.Regs[RAX] != 1 || c.Regs[RDI] != uint64(i+1) || c.Regs[RDX] != uint64(len(b)) || m.Read(c.Regs[RSI], b) != nil || string(b) != want {
				t.Fatalf("write %d: %+v, %q", i, c, b)
			}
			c.Regs[RAX] = uint64(len(b))
			if short {
				c.Regs[RAX]--
				status = 1
				break
			}
		}
		if err := c.Run(); err != nil || c.Regs[RAX] != 60 || c.Regs[RDI] != status {
			t.Fatalf("exit: %+v, %v", c, err)
		}
	}
}
