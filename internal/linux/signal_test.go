package linux

import (
	"encoding/binary"
	"io"
	"testing"

	"github.com/Sanjeever/lxnt/internal/cpu"
)

func TestSignalAction(t *testing.T) {
	mem := make(data, 80)
	task := NewTask(mem, io.Discard, io.Discard)
	check := func(sig, set, old, size uint64, want int64) {
		t.Helper()
		r := cpu.Registers{cpu.RAX: 13, cpu.RDI: sig, cpu.RSI: set, cpu.RDX: old, cpu.R10: size}
		if _, exit, err := task.Handle(&r); err != nil || exit || int64(r[cpu.RAX]) != want {
			t.Fatalf("rt_sigaction(%d): %d, %v", sig, int64(r[cpu.RAX]), err)
		}
	}
	le := binary.LittleEndian
	le.PutUint64(mem[8:], 0x1234)
	le.PutUint64(mem[16:], 0x14000004)
	le.PutUint64(mem[24:], 0x5678)
	le.PutUint64(mem[32:], ^uint64(0))
	check(1, 8, 8, 8, 0)
	if le.Uint64(mem[8:]) != 0 {
		t.Fatal("expected default action")
	}
	check(1, 49, 0, 8, efault)
	check(1, 0, 40, 8, 0)
	if le.Uint64(mem[40:]) != 0x1234 || le.Uint64(mem[48:]) != 0x14000004 ||
		le.Uint64(mem[56:]) != 0x5678 || le.Uint64(mem[64:]) != ^uint64(unblockable) {
		t.Fatalf("saved disposition %x", mem[40:72])
	}
	for _, sig := range []uint64{0, 9, 19, 65} {
		check(sig, 8, 0, 8, einval)
	}
	check(9, 0, 8, 8, 0)
	check(64, 8, 0, 16, einval)
	check(1, 8, 49, 8, efault)
	check(1, 0, 40, 8, 0)
	if le.Uint64(mem[40:]) != 0 {
		t.Fatal("failed old action copy reverted new action")
	}
}

func TestSignalMask(t *testing.T) {
	mem := make(data, 32)
	task := NewTask(mem, io.Discard, io.Discard)
	binary.LittleEndian.PutUint64(mem[8:], ^uint64(0))
	binary.LittleEndian.PutUint64(mem[16:], 3)
	const allowed = ^uint64(0x40100)
	for _, tc := range []struct {
		how            uint32
		set, old, size uint64
		result         int64
		want           uint64
	}{
		{0, 8, 0, 8, 0, allowed},
		{1, 16, 24, 8, 0, allowed &^ 3},
		{3, 16, 0, 8, -22, allowed &^ 3},
		{2, 32, 0, 8, -14, allowed &^ 3},
		{2, 16, 32, 8, -14, 3},
		{2, 8, 0, 16, -22, 3},
		{99, 0, 24, 8, 0, 3},
		{2, 8, 8, 8, 0, allowed},
	} {
		old := task.blocked
		if got := task.sigprocmask(tc.how, tc.set, tc.old, tc.size); got != tc.result || task.blocked != tc.want {
			t.Fatalf("%+v: result %d, blocked %#x", tc, got, task.blocked)
		}
		if tc.old != 0 && tc.result == 0 && binary.LittleEndian.Uint64(mem[tc.old:]) != old {
			t.Errorf("old mask for %+v", tc)
		}
	}
}
