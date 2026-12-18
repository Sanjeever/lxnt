package linux

import (
	"encoding/binary"
	"io"
	"testing"
)

func TestThreadScheduling(t *testing.T) {
	mem := make(data, 128)
	task := NewTask(mem, io.Discard, io.Discard)
	task.blocked = 17
	task.SpawnThread = func(id int32, sp, tls uint64) {
		if id != 2 || sp != 120 || tls != 48 {
			t.Fatalf("clone %d %#x %#x", id, sp, tls)
		}
	}
	args := [6]uint64{0x7d0f00, 120, 8, 8, 48}
	if task.clone(args) != 2 || binary.LittleEndian.Uint32(mem[8:]) != 2 || !task.Threaded() {
		t.Fatal("parent TID")
	}
	if next, err := task.NextThread(); err != nil || next != 2 || task.pid != 1 || task.blocked != 17 {
		t.Fatal("schedule worker")
	}
	task.blocked = 0
	if task.futex([6]uint64{16, 128}) != 0 {
		t.Fatal("wait")
	}
	if next, err := task.NextThread(); err != nil || next != 1 || task.blocked != 17 ||
		task.futex([6]uint64{16, 1, 1}) != 0 || task.futex([6]uint64{16, 129, 1}) != 1 {
		t.Fatal("private wake or signal mask")
	}
	if task.futex([6]uint64{8, 0, 2}) != 0 {
		t.Fatal("join")
	}
	if next, err := task.NextThread(); err != nil || next != 2 || task.exitThread() != nil || !task.ThreadExited() {
		t.Fatal("worker exit")
	}
	if next, err := task.NextThread(); err != nil || next != 1 || task.Threaded() || binary.LittleEndian.Uint32(mem[8:]) != 0 {
		t.Fatal("clear_child_tid wake")
	}
}

func TestCloneWithoutTIDPointers(t *testing.T) {
	mem := make(data, 128)
	task := NewTask(mem, io.Discard, io.Discard)
	task.altStack = alternateStack{base: 4096, size: 8192}
	task.SpawnThread = func(id int32, stack, tls uint64) {
		if id != 2 || stack != 120 || tls != 48 {
			t.Fatalf("clone %d %d %d", id, stack, tls)
		}
	}
	if task.clone([6]uint64{0xd0f00, 120, 129, 129, 48}) != 2 {
		t.Fatal("clone required unused TID pointers")
	}
	if next, err := task.NextThread(); err != nil || next != 2 || task.altStack.size != 0 || task.exitThread() != nil {
		t.Fatal("child inherited alternate stack or accessed unused clear_child_tid")
	}
	if next, err := task.NextThread(); err != nil || next != 1 || task.altStack.size != 8192 {
		t.Fatal("lost parent stack")
	}
}

func TestThreadFailures(t *testing.T) {
	task := NewTask(make(data, 32), io.Discard, io.Discard)
	task.SpawnThread = func(int32, uint64, uint64) { t.Fatal("unexpected worker") }
	if task.clone([6]uint64{17}) != enosys || task.clone([6]uint64{0x7d0f00, 24, 31}) != efault ||
		task.clone([6]uint64{0x7d0f00, 24, 8, 8, 1 << 47}) != eperm || task.Threaded() || task.lastID != 1 {
		t.Fatal("unsupported or invalid clone")
	}
	if task.futex([6]uint64{2}) != einval || task.futex([6]uint64{32}) != efault ||
		task.futex([6]uint64{4, 0, 1}) != eagain || task.futex([6]uint64{4, 0, 0, 8}) != enosys || task.waiting {
		t.Fatal("invalid futex wait")
	}
	if task.futex([6]uint64{4}) != 0 {
		t.Fatal("wait")
	}
	if _, err := task.NextThread(); err == nil {
		t.Fatal("resumed without a wake")
	}
}
