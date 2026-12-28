package linux

import (
	"encoding/binary"
	"io"
	"math"
	"testing"
	"time"

	"github.com/Sanjeever/lxnt/internal/cpu"
)

func timedFutexRegisters() cpu.Registers {
	return cpu.Registers{cpu.RAX: sysFutex, cpu.RDI: 4, cpu.RSI: 0x89, cpu.R10: 8, cpu.R9: 0xffffffff}
}

func TestPrivateFutexTimeout(t *testing.T) {
	mem := make(data, 24)
	task := NewTask(mem, io.Discard, io.Discard)
	// 来宾单调时钟已超过 30 秒，剩余等待仍只有几毫秒。
	task.rootCreated = time.Now().Add(-45 * time.Second)
	binary.LittleEndian.PutUint64(mem[8:], 45)
	binary.LittleEndian.PutUint64(mem[16:], 5000000)
	r := timedFutexRegisters()
	if _, _, err := task.Handle(&r); err != nil {
		t.Fatal(err)
	}
	if id, err := task.NextThread(); err != nil || id != 1 || int64(r[cpu.RAX]) != -110 ||
		time.Since(task.rootCreated) < 45*time.Second+5*time.Millisecond || task.futex([6]uint64{4, 129, 1}) != 0 {
		t.Fatalf("timeout: tid=%d result=%d err=%v", id, int64(r[cpu.RAX]), err)
	}
}

func TestPrivateFutexRealtime(t *testing.T) {
	mem := make(data, 24)
	task := NewTask(mem, io.Discard, io.Discard)
	wait := [6]uint64{4, 0x189, 0, 8, 0, 0xffffffff}
	putTimespec(mem[8:], time.Now().Add(-time.Second))
	if got := task.futex(wait); got != etimedout || task.waiting {
		t.Fatalf("expired wall clock deadline: %d", got)
	}
	putTimespec(mem[8:], time.Now().Add(time.Minute))
	if got := task.futex(wait); got != enosys || task.waiting {
		t.Fatalf("unbounded wait: %d", got)
	}
	deadline := time.Now().Add(5 * time.Millisecond)
	putTimespec(mem[8:], deadline)
	r := timedFutexRegisters()
	r[cpu.RSI] = 0x189
	if _, _, err := task.Handle(&r); err != nil {
		t.Fatal(err)
	}
	if id, err := task.NextThread(); err != nil || id != 1 || int64(r[cpu.RAX]) != etimedout || time.Now().Before(deadline) {
		t.Fatalf("realtime timeout: tid=%d result=%d err=%v", id, int64(r[cpu.RAX]), err)
	}
}

func TestPrivateFutexDeadlineValidation(t *testing.T) {
	mem := make(data, 24)
	task := NewTask(mem, io.Discard, io.Discard)
	wait := [6]uint64{4, 0x89, 0, 8, 0, 0xffffffff}
	for _, tc := range []struct {
		sec, ns uint64
		want    int64
	}{
		{0, 0, -110}, {math.MaxUint64, 0, einval}, {0, 1e9, einval},
		{0, math.MaxUint64, einval}, {math.MaxInt64, 0, enosys}, {60, 0, enosys},
	} {
		binary.LittleEndian.PutUint64(mem[8:], tc.sec)
		binary.LittleEndian.PutUint64(mem[16:], tc.ns)
		if got := task.futex(wait); got != tc.want || task.waiting {
			t.Errorf("deadline %+v: got %d waiting=%v", tc, got, task.waiting)
		}
	}
	clear(mem)
	for _, tc := range []struct {
		index int
		value uint64
		want  int64
	}{
		{0, 24, efault}, {0, 5, einval}, {2, 1, eagain}, {3, 9, efault},
		{5, 0, einval}, {5, 1, enosys}, {1, 9, enosys}, {1, 0x189, etimedout}, {1, 0x109, enosys}, {1, 128, enosys},
	} {
		args := wait
		args[tc.index] = tc.value
		if got := task.futex(args); got != tc.want || task.waiting {
			t.Errorf("futex(%x): got %d, want %d", args, got, tc.want)
		}
	}
}

func TestPrivateFutexDeadlineWake(t *testing.T) {
	mem := make(data, 24)
	task := NewTask(mem, io.Discard, io.Discard)
	task.SpawnThread = func(int32, uint64, uint64) {}
	if task.clone([6]uint64{0xd0f00, 24}) != 2 {
		t.Fatal("clone")
	}
	mem[8] = 10
	r := timedFutexRegisters()
	if _, _, err := task.Handle(&r); err != nil || !task.waiting {
		t.Fatalf("timed wait: %v", err)
	}
	if id, err := task.NextThread(); id != 2 || err != nil || task.futex([6]uint64{4, 1, 1}) != 0 ||
		task.futex([6]uint64{4, 129, 1}) != 1 || task.futex([6]uint64{4, 129, 1}) != 0 {
		t.Fatalf("wake: tid=%d err=%v", id, err)
	}
	if id, until, err := task.PollThread(); id != 1 || !until.IsZero() || err != nil || r[cpu.RAX] != 0 {
		t.Fatalf("resume: tid=%d until=%v err=%v", id, until, err)
	}
}

func TestPrivateFutexDeadlineSignal(t *testing.T) {
	mem := make(data, 24)
	task := NewTask(mem, io.Discard, io.Discard)
	task.actions[9].handler = 256
	task.alarm = task.rootCreated.Add(5 * time.Second)
	mem[8] = 10
	r := timedFutexRegisters()
	if _, _, err := task.Handle(&r); err != nil || !task.waiting {
		t.Fatalf("timed wait: %v", err)
	}
	if id, until, err := task.PollThread(); id != 0 || until != task.alarm || err != nil {
		t.Fatalf("earlier alarm: tid=%d until=%v err=%v", id, until, err)
	}
	task.QueueSignal(10)
	if id, err := task.NextThread(); id != 1 || err != nil || int64(r[cpu.RAX]) != -4 || task.futex([6]uint64{4, 129, 1}) != 0 {
		t.Fatalf("interruption: tid=%d result=%d err=%v", id, int64(r[cpu.RAX]), err)
	}
}

func TestPrivateFutexDeadlineOrder(t *testing.T) {
	mem := make(data, 24)
	task := NewTask(mem, io.Discard, io.Discard)
	task.SpawnThread = func(int32, uint64, uint64) {}
	if task.clone([6]uint64{0xd0f00, 24}) != 2 {
		t.Fatal("clone")
	}
	r1, r2 := timedFutexRegisters(), timedFutexRegisters()
	mem[8] = 20
	if _, _, err := task.Handle(&r1); err != nil || !task.waiting {
		t.Fatalf("first wait: %v", err)
	}
	if id, err := task.NextThread(); id != 2 || err != nil {
		t.Fatalf("worker: tid=%d err=%v", id, err)
	}
	mem[8] = 10
	if _, _, err := task.Handle(&r2); err != nil || !task.waiting {
		t.Fatalf("second wait: %v", err)
	}
	if id, until, err := task.PollThread(); id != 0 || until != task.rootCreated.Add(10*time.Second) || err != nil {
		t.Fatalf("earliest deadline: tid=%d until=%v err=%v", id, until, err)
	}
	// 第二个等待者先到期，恢复后可唤醒第一个等待者。
	task.threads[1].waitUntil = time.Now().Add(-time.Millisecond)
	if id, _, err := task.PollThread(); id != 2 || err != nil || int64(r2[cpu.RAX]) != -110 ||
		task.futex([6]uint64{4, 129, 1}) != 1 || r1[cpu.RAX] != 0 {
		t.Fatalf("timeout order: tid=%d results=%d,%d err=%v", id, int64(r1[cpu.RAX]), int64(r2[cpu.RAX]), err)
	}
}

func TestPrivateFutexLateWake(t *testing.T) {
	mem := make(data, 24)
	task := NewTask(mem, io.Discard, io.Discard)
	task.SpawnThread = func(int32, uint64, uint64) {}
	if task.clone([6]uint64{0xd0f00, 24}) != 2 {
		t.Fatal("clone")
	}
	r := timedFutexRegisters()
	mem[8] = 10
	if _, _, err := task.Handle(&r); err != nil || !task.waiting {
		t.Fatalf("timed wait: %v", err)
	}
	if id, err := task.NextThread(); id != 2 || err != nil {
		t.Fatalf("worker: tid=%d err=%v", id, err)
	}
	// 模拟唤醒者在时间片内越过等待者的截止时间。
	task.threads[0].waitUntil = time.Now().Add(-time.Millisecond)
	if n := task.futex([6]uint64{4, 129, 1}); n != 0 || int64(r[cpu.RAX]) != -110 {
		t.Fatalf("late wake: n=%d result=%d", n, int64(r[cpu.RAX]))
	}
}

func TestPrivateFutexDeadlineCancellation(t *testing.T) {
	mem := make(data, 24)
	task := NewTask(mem, io.Discard, io.Discard)
	stop := make(chan struct{})
	task.Stop = stop
	mem[8] = 60
	r := timedFutexRegisters()
	if _, _, err := task.Handle(&r); err != nil || !task.waiting {
		t.Fatalf("cancellable wait: %v", err)
	}
	close(stop)
	if _, err := task.NextThread(); err != ErrStopped {
		t.Fatalf("cancellation: %v", err)
	}
}
