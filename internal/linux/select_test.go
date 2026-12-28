package linux

import (
	"encoding/binary"
	"io"
	"testing"
	"time"

	"github.com/Sanjeever/lxnt/internal/cpu"
)

func TestSelectStreams(t *testing.T) {
	mem := make(data, 128)
	task := NewTask(mem, io.Discard, io.Discard)
	if task.socketpair(afUnix, sockStream, 0, 0) != 0 || task.dup2(3, 67) != 67 {
		t.Fatal("socketpair")
	}
	// 同一打开文件在两个字中出现，分别报告读写就绪。
	mem[16], mem[24], mem[32], mem[40], mem[48] = 8, 8, 8, 8, 8
	r := cpu.Registers{cpu.RAX: 23, cpu.RDI: 68, cpu.RSI: 16, cpu.RDX: 32, cpu.R10: 48, cpu.R8: 64}
	if _, _, err := task.Handle(&r); err != nil || r[cpu.RAX] != 2 || mem[16] != 0 || mem[24] != 0 ||
		mem[32] != 8 || mem[40] != 8 || mem[48] != 0 {
		t.Fatalf("write readiness: %d %x %v", int64(r[cpu.RAX]), mem[16:64], err)
	}
	mem[16], mem[24], mem[32], mem[40], mem[64] = 8, 8, 0, 0, 5
	r[cpu.RAX] = 23
	if _, _, err := task.Handle(&r); err != nil {
		t.Fatal(err)
	}
	if id, until, err := task.PollThread(); id != 0 || until.IsZero() || err != nil || mem[16] != 8 {
		t.Fatalf("blocked select: %d %v %v", id, until, err)
	}
	if n, err := task.write(4, 0, 1); n != 1 || err != nil {
		t.Fatal("write peer")
	}
	if id, _, err := task.PollThread(); err != nil || id != 1 || r[cpu.RAX] != 2 ||
		mem[16] != 8 || mem[24] != 8 || mem[64] < 3 || mem[64] > 5 {
		t.Fatalf("read readiness: %d %x %v", int64(r[cpu.RAX]), mem[16:80], err)
	}
	mem[32] = 8
	r[cpu.RAX] = 23
	if _, _, err := task.Handle(&r); err != nil || r[cpu.RAX] != 3 {
		t.Fatal("expected three ready bits")
	}
}

func TestSelectTimeoutAndErrors(t *testing.T) {
	mem := make(data, 96)
	task := NewTask(mem, io.Discard, io.Discard)
	if task.pipe(0) != 0 {
		t.Fatal("pipe")
	}
	call := func(n, read, timeout uint64, want int64) {
		t.Helper()
		r := cpu.Registers{cpu.RAX: 23, cpu.RDI: n, cpu.RSI: read, cpu.R8: timeout}
		if _, _, err := task.Handle(&r); err != nil {
			t.Fatal(err)
		}
		if _, err := task.NextThread(); err != nil || int64(r[cpu.RAX]) != want {
			t.Fatalf("select(%d): %d %v, want %d", n, int64(r[cpu.RAX]), err, want)
		}
	}
	mem[16] = 32
	call(6, 16, 32, ebadf)
	call(5, 90, 32, efault)
	call(5, 16, 88, efault)
	call(^uint64(0), 0, 32, einval)
	mem[16] = 8
	binary.LittleEndian.PutUint64(mem[40:], 2000)
	start := time.Now()
	call(5, 16, 32, 0)
	if time.Since(start) < 2*time.Millisecond || mem[16] != 0 || binary.LittleEndian.Uint64(mem[40:]) != 0 {
		t.Fatal("early timeout or stale output")
	}
	task.close(4)
	mem[16] = 8
	call(5, 16, 0, 1)
}

func TestSelectSignal(t *testing.T) {
	mem := make(data, 64)
	task := NewTask(mem, io.Discard, io.Discard)
	task.actions[13] = signalAction{handler: 256}
	mem[32] = 10
	r := cpu.Registers{cpu.RAX: 23, cpu.R8: 32}
	if _, _, err := task.Handle(&r); err != nil {
		t.Fatal(err)
	}
	task.QueueSignal(14)
	if id, _, err := task.PollThread(); err != nil || id != 1 || int64(r[cpu.RAX]) != -4 || mem[32] < 8 || mem[32] > 10 {
		t.Fatalf("interrupted select: %v %d %x", err, int64(r[cpu.RAX]), mem[32:48])
	}
}

func TestPselect6Idle(t *testing.T) {
	mem := make(data, 64)
	task := NewTask(mem, io.Discard, io.Discard)
	mem[16] = 1
	r := cpu.Registers{cpu.RAX: 270, cpu.R8: 16}
	start := time.Now()
	if _, _, err := task.Handle(&r); err != nil {
		t.Fatal(err)
	}
	id, until, err := task.PollThread()
	if err != nil || id != 0 || until.Before(start.Add(time.Second)) {
		t.Fatalf("idle pselect6: tid=%d until=%v result=%d err=%v", id, until, int64(r[cpu.RAX]), err)
	}
	// Windows 上两次连续取时可能落在同一时钟刻度。让等待实际消耗时间后再中断。
	time.Sleep(time.Millisecond)
	task.actions[13] = signalAction{handler: 256, flags: 0x10000000}
	task.QueueSignal(14)
	before := time.Until(until)
	id, _, err = task.PollThread()
	after := time.Until(until)
	left := time.Duration(binary.LittleEndian.Uint64(mem[24:]))
	if err != nil || id != 1 || int64(r[cpu.RAX]) != -4 || binary.LittleEndian.Uint64(mem[16:]) != 0 ||
		left < time.Millisecond || left >= time.Second || left < after || left > before {
		t.Fatalf("interrupted pselect6: %v %d %x", err, int64(r[cpu.RAX]), mem[16:32])
	}
}

func TestPselect6Timeout(t *testing.T) {
	mem := make(data, 64)
	task := NewTask(mem, io.Discard, io.Discard)
	call := func(ns, mask uint64, want int64) {
		t.Helper()
		binary.LittleEndian.PutUint64(mem[24:], ns)
		r := cpu.Registers{cpu.RAX: 270, cpu.R8: 16, cpu.R9: mask}
		if _, _, err := task.Handle(&r); err != nil {
			t.Fatal(err)
		}
		if _, err := task.NextThread(); err != nil || int64(r[cpu.RAX]) != want {
			t.Fatalf("pselect6(%d, %d): %d %v, want %d", ns, mask, int64(r[cpu.RAX]), err, want)
		}
	}
	call(1e9, 0, einval)
	call(^uint64(0), 0, einval)
	call(0, 56, efault)
	mem[32], mem[40] = 48, 8
	call(0, 32, enosys)
	mem[32] = 0
	start := time.Now()
	call(2000000, 32, 0)
	if time.Since(start) < 2*time.Millisecond || binary.LittleEndian.Uint64(mem[24:]) != 0 {
		t.Fatal("early wake or missing timespec writeback")
	}
}

func TestPselect6ChildWakeAndStop(t *testing.T) {
	mem := make(data, 64)
	task := NewTask(mem, io.Discard, io.Discard)
	if task.pipe(0) != 0 {
		t.Fatal("pipe")
	}
	var child *Task
	task.RunChild = func(c *Task) (uint8, error) {
		child = c
		child.Memory = make(data, 64)
		return 0, ErrChildRunning
	}
	if pid, err := task.fork(); err != nil || pid != 2 {
		t.Fatalf("fork: %d %v", pid, err)
	}
	mem[16] = 8
	r := cpu.Registers{cpu.RAX: 270, cpu.RDI: 4, cpu.RSI: 16}
	if _, _, err := task.Handle(&r); err != nil {
		t.Fatal(err)
	}
	if id, until, err := task.PollThread(); err != nil || id != 0 || !until.IsZero() {
		t.Fatalf("parent wait: %d %v %v", id, until, err)
	}
	if n, err := child.write(4, 0, 1); err != nil || n != 1 {
		t.Fatalf("child write: %d %v", n, err)
	}
	if id, _, err := task.PollThread(); err != nil || id != 1 || r[cpu.RAX] != 1 || mem[16] != 8 {
		t.Fatalf("parent wake: %d %d %x %v", id, r[cpu.RAX], mem[16], err)
	}
	stop := make(chan struct{})
	task.Stop = stop
	r = cpu.Registers{cpu.RAX: 270}
	if _, _, err := task.Handle(&r); err != nil {
		t.Fatal(err)
	}
	close(stop)
	if _, err := task.NextThread(); err != ErrStopped {
		t.Fatalf("stop: %v", err)
	}
}
