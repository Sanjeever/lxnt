package linux

import (
	"io"
	"testing"

	"github.com/Sanjeever/lxnt/internal/cpu"
	"github.com/Sanjeever/lxnt/internal/loader"
)

func TestSharedSegmentLimits(t *testing.T) {
	task := NewTask(new(loader.Memory), io.Discard, io.Discard)
	if task.shmget(0, 0, 0600) != einval || task.shmget(0, 4097, 0600) != einval || task.shmget(0, 1, 0666) != enosys {
		t.Fatal("accepted unsupported segment")
	}
	for range 16 {
		if task.shmget(0, 4096, 0600) < 0 {
			t.Fatal("private allocation")
		}
	}
	if task.shmget(0, 1, 0600) != enospc || task.shmctl(1, 0) != 0 || task.shmget(0, 1, 0600) < 0 {
		t.Fatal("segment limit or reclamation")
	}
	other := NewTask(new(loader.Memory), io.Discard, io.Discard)
	if other.shmat(2, 0, 0) != einval {
		t.Fatal("shared segment escaped its process tree")
	}
}

func TestSharedSegment(t *testing.T) {
	m := new(loader.Memory)
	task := NewTask(m, io.Discard, io.Discard)
	call := func(nr, a, b, c uint64) int64 {
		t.Helper()
		r := cpu.Registers{cpu.RAX: nr, cpu.RDI: a, cpu.RSI: b, cpu.RDX: c}
		if _, _, err := task.Handle(&r); err != nil {
			t.Fatal(err)
		}
		return int64(r[cpu.RAX])
	}
	const key = 1234
	id := call(29, key, 48, 03600)
	if id < 0 {
		t.Fatalf("shmget = %d", id)
	}
	if call(29, key, 48, 03600) != eexist || call(29, key, 49, 0600) != einval || call(29, key, 0, 0600) != id {
		t.Fatal("segment key and size")
	}
	addr := uint64(call(30, uint64(id), 0, 0))
	if int64(addr) < 0 || m.Write(addr, []byte("ok")) != nil {
		t.Fatal("attach")
	}
	var child *Task
	task.RunChild = func(c *Task) (uint8, error) { child = c; c.Memory = m.Fork(); return 0, ErrChildRunning }
	if _, err := task.fork(); err != nil {
		t.Fatal(err)
	}
	if err := child.Memory.Write(addr, []byte("ab")); err != nil {
		t.Fatal(err)
	}
	other := uint64(call(30, uint64(id), 0, 0))
	var buf [2]byte
	if addr == other || m.Read(other, buf[:]) != nil || string(buf[:]) != "ab" {
		t.Fatal("shared writes not visible")
	}
	task.uid++
	if call(30, uint64(id), 0, 0) != eacces || call(31, uint64(id), 0, 0) != eperm {
		t.Fatal("foreign user accessed segment")
	}
	task.uid--
	if call(31, uint64(id), 0, 0) != 0 || call(29, key, 0, 0600) != enoent || m.Read(other, buf[:]) != nil {
		t.Fatal("removal while attached")
	}
	if call(67, addr+1, 0, 0) != einval || call(67, addr, 0, 0) != 0 || m.Read(addr, buf[:]) == nil || child.Memory.Read(addr, buf[:]) != nil {
		t.Fatal("independent detach")
	}
	if call(67, other, 0, 0) != 0 {
		t.Fatal("second detach")
	}
	task.FinishChild(child, 0)
	if call(30, uint64(id), 0, 0) != einval {
		t.Fatal("stale segment ID")
	}
	next := call(29, key, 48, 03600)
	if next < 0 || next == id {
		t.Fatal("reuse key")
	}
	addr = uint64(call(30, uint64(next), 0, 0))
	if _, ok := m.MapAnonymous(addr, 4096, true, true, true); !ok || call(67, addr, 0, 0) != einval || m.Read(addr, buf[:]) != nil {
		t.Fatal("detach removed replacement mapping")
	}
}
