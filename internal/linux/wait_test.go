package linux

import (
	"encoding/binary"
	"io"
	"testing"
	"time"

	"github.com/Sanjeever/lxnt/internal/cpu"
)

func TestChildEpollAndParentWait(t *testing.T) {
	mem := make(data, 96)
	parent := NewTask(mem, io.Discard, io.Discard)
	mem[8] = 1
	if parent.pipe(0) != 0 || parent.epollCreate(0) != 5 || parent.epollCtl(5, epollAdd, 3, 8) != 0 {
		t.Fatal("set up pipe and epoll")
	}
	var child *Task
	parent.RunChild = func(task *Task) (uint8, error) {
		child = task
		child.Memory = make(data, 96)
		return 0, ErrChildRunning
	}
	if pid, err := parent.fork(); err != nil || pid != 2 || parent.wait4(2, 0, 1, 0) != 0 {
		t.Fatalf("running child: %d %v", pid, err)
	}
	poll := cpu.Registers{cpu.RAX: sysEpollWait, cpu.RDI: 5, cpu.RSI: 32, cpu.RDX: 1, cpu.R10: ^uint64(0)}
	if _, _, err := child.Handle(&poll); err != nil || child.pollWait == nil {
		t.Fatalf("child did not block: %v", err)
	}
	if id, until, err := child.PollThread(); id != 0 || !until.IsZero() || err != nil {
		t.Fatalf("unexpected wake: %d %v %v", id, until, err)
	}
	if n, err := parent.write(4, 8, 1); n != 1 || err != nil {
		t.Fatal("parent write")
	}
	wait := cpu.Registers{cpu.RAX: sysWait4, cpu.RDI: 2, cpu.RSI: 64}
	if _, _, err := parent.Handle(&wait); err != nil || parent.childWait == nil {
		t.Fatalf("parent did not block: %v", err)
	}
	if id, _, err := child.PollThread(); id != 2 || err != nil || poll[cpu.RAX] != 1 || child.Memory.(data)[32] != 1 {
		t.Fatalf("child wake: %d %v", id, err)
	}
	parent.FinishChild(child, 37)
	if id, _, err := parent.PollThread(); id != 1 || err != nil || wait[cpu.RAX] != 2 ||
		binary.LittleEndian.Uint32(mem[64:]) != 37<<8 || parent.wait4(-1, 0, 0, 0) != echild {
		t.Fatalf("parent wake: %d %v", id, err)
	}
}

func TestEpollTimeout(t *testing.T) {
	task := NewTask(make(data, 64), io.Discard, io.Discard)
	task.epollCreate(0)
	r := cpu.Registers{cpu.RAX: sysEpollPwait, cpu.RDI: 3, cpu.RSI: 16, cpu.RDX: 1, cpu.R10: 5}
	start := time.Now()
	if _, _, err := task.Handle(&r); err != nil || task.pollWait == nil {
		t.Fatalf("wait: %v", err)
	}
	if id, err := task.NextThread(); err != nil || id != 1 || r[cpu.RAX] != 0 || time.Since(start) < 5*time.Millisecond {
		t.Fatalf("early timeout: %x %v", r, err)
	}
}

func TestLongServiceEpollWait(t *testing.T) {
	mem := make(data, 64)
	task := NewTask(mem, io.Discard, io.Discard)
	mem[8] = 1
	if task.pipe(0) != 0 || task.epollCreate(0) != 5 || task.epollCtl(5, epollAdd, 3, 8) != 0 {
		t.Fatal("set up pipe and epoll")
	}
	wait := func(timeout uint64) *cpu.Registers {
		t.Helper()
		r := &cpu.Registers{cpu.RAX: sysEpollWait, cpu.RDI: 5, cpu.RSI: 32, cpu.RDX: 1, cpu.R10: timeout}
		if _, _, err := task.Handle(r); err != nil {
			t.Fatal(err)
		}
		return r
	}
	if r := wait(30001); int64(r[cpu.RAX]) != enosys {
		t.Fatal("long wait without a stop channel")
	}
	stop := make(chan struct{})
	task.Stop = stop
	start := time.Now()
	r := wait(300000)
	id, until, err := task.PollThread()
	if err != nil || id != 0 || until.Before(start.Add(5*time.Minute)) || until.After(time.Now().Add(5*time.Minute)) {
		t.Fatalf("long wait: %d %v %v", id, until, err)
	}
	if n, err := task.write(4, 0, 1); n != 1 || err != nil {
		t.Fatal("write to watched pipe")
	}
	if id, _, err := task.PollThread(); err != nil || id != 1 || r[cpu.RAX] != 1 || mem[32] != 1 {
		t.Fatalf("pipe wake: %d %d %v", id, r[cpu.RAX], err)
	}
	if n, err := task.read(3, 0, 1); n != 1 || err != nil {
		t.Fatal("drain watched pipe")
	}
	wait(1<<31 - 1)
	if id, until, err := task.PollThread(); err != nil || id != 0 || until.IsZero() {
		t.Fatalf("maximum timeout: %d %v %v", id, until, err)
	}
	close(stop)
	if _, err := task.NextThread(); err != ErrStopped {
		t.Fatalf("stop: %v", err)
	}
}

func TestStopEpollWait(t *testing.T) {
	task := NewTask(make(data, 64), io.Discard, io.Discard)
	stop := make(chan struct{})
	task.Stop = stop
	task.epollCreate(0)
	r := cpu.Registers{cpu.RAX: sysEpollWait, cpu.RDI: 3, cpu.RSI: 16, cpu.RDX: 1, cpu.R10: 1000}
	if _, _, err := task.Handle(&r); err != nil || task.pollWait == nil {
		t.Fatalf("wait: %v", err)
	}
	close(stop)
	if _, err := task.NextThread(); err != ErrStopped {
		t.Fatalf("stop: %v", err)
	}
}

func TestEpollWorkerWake(t *testing.T) {
	mem := make(data, 128)
	task := NewTask(mem, io.Discard, io.Discard)
	task.SpawnThread = func(int32, uint64, uint64) {}
	mem[16] = 1
	if task.epollCreate(0) != 3 || task.pipe(0) != 0 || task.epollCtl(3, epollAdd, 4, 16) != 0 ||
		task.clone([6]uint64{0x7d0f00, 120, 32, 32, 48}) != 2 {
		t.Fatal("setup")
	}
	r := cpu.Registers{cpu.RAX: sysEpollWait, cpu.RDI: 3, cpu.RSI: 64, cpu.RDX: 1, cpu.R10: 500}
	if _, _, err := task.Handle(&r); err != nil {
		t.Fatal(err)
	}
	if id, err := task.NextThread(); err != nil || id != 2 {
		t.Fatal("worker did not run")
	}
	if n, err := task.write(5, 32, 4); n != 4 || err != nil {
		t.Fatal("worker pipe write")
	}
	if id, err := task.NextThread(); err != nil || id != 1 || r[cpu.RAX] != 1 || mem[64] != 1 {
		t.Fatal("waiting thread did not see worker event")
	}
}
