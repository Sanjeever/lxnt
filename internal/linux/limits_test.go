package linux

import (
	"encoding/binary"
	"io"
	"testing"
	"time"
)

func TestFileLimits(t *testing.T) {
	mem := make(data, 64)
	task := NewTask(mem, io.Discard, io.Discard)
	change := func(soft, hard uint64) int64 {
		binary.LittleEndian.PutUint64(mem[8:], soft)
		binary.LittleEndian.PutUint64(mem[16:], hard)
		return task.prlimit(1, 7, 8, 8)
	}
	if task.dup2(1, 7) != 7 || change(4, 8) != 0 || binary.LittleEndian.Uint64(mem[8:]) != maxFDs ||
		binary.LittleEndian.Uint64(mem[16:]) != maxFDs || task.nofile != (fileLimits{4, 8}) {
		t.Fatal("limits or aliasing")
	}
	if task.dup2(1, 4) != ebadf || task.dup2(7, 7) != 7 || task.fcntl(7, 0, 4) != einval ||
		task.pipe(0) != emfile || task.descriptor(3) != closedFD || task.poll(0, 5, 0) != einval {
		t.Fatal("soft limit or pipe rollback")
	}
	if change(3, 9) != eperm || change(5, 4) != einval || change(3, 1<<32) != eperm ||
		task.prlimit(0, 7, 49, 0) != efault || task.nofile != (fileLimits{4, 8}) {
		t.Fatal("invalid change affected limits")
	}
	task.RunChild = func(child *Task) (uint8, error) {
		if child.nofile != task.nofile {
			t.Fatal("did not inherit file limits")
		}
		child.nofile.soft = 0
		return 0, nil
	}
	if _, err := task.fork(); err != nil || task.nofile.soft != 4 {
		t.Fatalf("fork: %v", err)
	}
	binary.LittleEndian.PutUint64(mem[8:], 3)
	binary.LittleEndian.PutUint64(mem[16:], 8)
	if task.prlimit(0, 7, 8, 49) != efault || task.nofile.soft != 3 {
		t.Fatal("failed writeback undid limit change")
	}
}

func TestMonotonicClock(t *testing.T) {
	mem := make(data, 16)
	task := NewTask(mem, io.Discard, io.Discard)
	task.rootCreated = time.Now().Add(-2 * time.Second)
	before := time.Since(task.rootCreated)
	if task.clockGettime(1, 0) != 0 || task.clockGettime(1, 1) != efault {
		t.Fatal("CLOCK_MONOTONIC result")
	}
	ns := time.Duration(binary.LittleEndian.Uint64(mem[8:]))
	got := time.Duration(binary.LittleEndian.Uint64(mem))*time.Second + ns
	if ns < 0 || ns >= time.Second || got < before || got > time.Since(task.rootCreated) {
		t.Fatalf("monotonic elapsed %v, ns %d", got, ns)
	}
}
