package linux

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Sanjeever/lxnt/internal/cpu"
	"github.com/Sanjeever/lxnt/internal/loader"
)

func TestRegisters(t *testing.T) {
	r := cpu.Registers{
		cpu.RAX: 0x100000001, cpu.RCX: 99, cpu.RDI: 1, cpu.RSI: 2, cpu.RDX: 3,
		cpu.R10: 4, cpu.R8: 5, cpu.R9: 1 << 63,
	}
	if got := decode(&r); got != (call{1, [6]uint64{1, 2, 3, 4, 5, 1 << 63}}) {
		t.Fatalf("decoded %+v", got)
	}
	want := r
	for _, result := range []int64{-38, 0, 5, 1 << 33} {
		complete(&r, result)
		want[cpu.RAX] = uint64(result)
		if r != want {
			t.Fatalf("result %d: registers %x", result, r)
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
		c := cpu.New(m, img.Entry, m.StackPointer, 50)
		status := uint64(42)
		for i, want := range []string{"LXNT\n", "ok\n"} {
			if err := c.Run(); err != nil {
				t.Fatal(err)
			}
			b := make([]byte, len(want))
			sys := decode(&c.Regs)
			if sys.number != 1 || sys.args[0] != uint64(i+1) || sys.args[2] != uint64(len(b)) || m.Read(sys.args[1], b) != nil || string(b) != want {
				t.Fatalf("write %d: %+v, %q", i, c, b)
			}
			if short {
				complete(&c.Regs, int64(len(b)-1))
				status = 1
				break
			}
			complete(&c.Regs, int64(len(b)))
		}
		if err := c.Run(); err != nil {
			t.Fatal(err)
		}
		if sys := decode(&c.Regs); sys.number != 60 || sys.args[0] != status {
			t.Fatalf("exit: %+v", sys)
		}
	}
}
