package linux

import (
	"io"
	"testing"
	"time"

	"github.com/Sanjeever/lxnt/internal/cpu"
)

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
