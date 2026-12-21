package linux

import (
	"encoding/binary"
	"io"
	"testing"
	"time"

	"github.com/Sanjeever/lxnt/internal/cpu"
)

func TestClockNanosleep(t *testing.T) {
	mem := make(data, 64)
	task := NewTask(mem, io.Discard, io.Discard)
	le := binary.LittleEndian
	sleep := func(clock, flags, addr, remain uint64) *cpu.Registers {
		t.Helper()
		r := &cpu.Registers{cpu.RAX: 230, cpu.RDI: clock, cpu.RSI: flags, cpu.RDX: addr, cpu.R10: remain}
		if _, _, err := task.Handle(r); err != nil {
			t.Fatal(err)
		}
		return r
	}
	for _, tc := range []struct {
		sec, ns, addr uint64
		want          int64
	}{{0, 0, 16, 0}, {0, 1e9, 16, einval}, {^uint64(0), 0, 16, einval}, {30, 1, 16, enosys}, {0, 0, 60, efault}} {
		le.PutUint64(mem[16:], tc.sec)
		le.PutUint64(mem[24:], tc.ns)
		if got := int64(sleep(0, 0, tc.addr, 0)[cpu.RAX]); got != tc.want {
			t.Fatalf("sleep %+v: %d", tc, got)
		}
	}
	le.PutUint64(mem[24:], 2e6)
	start := time.Now()
	r := sleep(0, 0, 16, 60)
	if id, err := task.NextThread(); id != 1 || err != nil || r[cpu.RAX] != 0 || time.Since(start) < 2*time.Millisecond {
		t.Fatalf("sleep returned early: %d %v %d", id, err, r[cpu.RAX])
	}
	if int64(sleep(1, 1, 16, 0)[cpu.RAX]) != enosys {
		t.Fatal("accepted absolute sleep")
	}
	task.actions[13] = signalAction{handler: 256, flags: 0x10000000}
	le.PutUint64(mem[16:], 10)
	r = sleep(1, 0, 16, 32)
	if id, until, err := task.PollThread(); id != 0 || until.IsZero() || err != nil {
		t.Fatalf("sleep did not yield: %d %v %v", id, until, err)
	}
	task.QueueSignal(14)
	if id, _, err := task.PollThread(); id != 1 || err != nil || int64(r[cpu.RAX]) != -4 ||
		le.Uint64(mem[32:]) < 8 || le.Uint64(mem[32:]) > 10 || le.Uint64(mem[40:]) >= 1e9 {
		t.Fatalf("interrupted sleep: %d %v %d %x", id, err, int64(r[cpu.RAX]), mem[32:48])
	}
}

func TestRealTimer(t *testing.T) {
	mem := make(data, 128)
	task := NewTask(mem, io.Discard, io.Discard)
	call := func(which, set, old uint64, want int64) {
		t.Helper()
		r := cpu.Registers{cpu.RAX: 38, cpu.RDI: which, cpu.RSI: set, cpu.RDX: old}
		if _, _, err := task.Handle(&r); err != nil || int64(r[cpu.RAX]) != want {
			t.Fatalf("setitimer(%d, %d, %d) = %d %v", which, set, old, int64(r[cpu.RAX]), err)
		}
	}
	le := binary.LittleEndian
	le.PutUint64(mem[32:], 10)
	call(0, 16, 64, 0)
	if le.Uint64(mem[80:]) != 0 {
		t.Fatal("new process had a timer")
	}
	call(3, 16, 0, einval)
	call(1, 16, 0, enosys)
	call(0, 120, 0, efault)
	le.PutUint64(mem[40:], 1000000)
	call(0, 16, 0, einval)
	le.PutUint64(mem[32:], 30)
	le.PutUint64(mem[40:], 1)
	call(0, 16, 0, enosys)
	le.PutUint64(mem[32:], 10)
	le.PutUint64(mem[40:], 0)
	le.PutUint64(mem[16:], 1)
	call(0, 16, 0, enosys)
	le.PutUint64(mem[16:], 0)
	call(0, 0, 64, 0)
	if sec := le.Uint64(mem[80:]); sec < 8 || sec > 10 || le.Uint64(mem[88:]) >= 1000000 {
		t.Fatal("invalid remaining time")
	}
	call(0, 16, 120, efault)
	call(0, 0, 64, 0)
	if le.Uint64(mem[80:]) == 0 {
		t.Fatal("bad old_value prevented timer update")
	}
	call(0, 0, 64, 0)
	if le.Uint64(mem[80:]) != 0 || le.Uint64(mem[88:]) != 0 {
		t.Fatal("disarm")
	}
}

func TestServiceRealTimer(t *testing.T) {
	mem := make(data, 96)
	task := NewTask(mem, io.Discard, io.Discard)
	task.Stop = make(chan struct{})
	le := binary.LittleEndian
	le.PutUint64(mem[32:], 60)
	start := time.Now()
	if task.setitimer(0, 16, 0) != 0 || task.alarm.Before(start.Add(time.Minute)) || task.alarm.After(time.Now().Add(time.Minute)) {
		t.Fatalf("one-minute timer: %v", task.alarm)
	}
	le.PutUint64(mem[40:], 1)
	if task.setitimer(0, 16, 0) != enosys || task.setitimer(0, 0, 64) != 0 || task.AlarmArmed() {
		t.Fatal("timer limit or disarm")
	}
	if sec := le.Uint64(mem[80:]); sec < 58 || sec > 60 {
		t.Fatalf("remaining seconds: %d", sec)
	}
}

func TestRealTimerSignal(t *testing.T) {
	mem := make(data, 128)
	task := NewTask(mem, io.Discard, io.Discard)
	task.actions[13] = signalAction{handler: 256}
	binary.LittleEndian.PutUint64(mem[32:], 10)
	r := cpu.Registers{cpu.RAX: 38, cpu.RSI: 16}
	if _, _, err := task.Handle(&r); err != nil || r[cpu.RAX] != 0 {
		t.Fatalf("arm: %d %v", r[cpu.RAX], err)
	}
	task.RunChild = func(c *Task) (uint8, error) {
		if !c.alarm.IsZero() {
			t.Fatal("child inherited timer")
		}
		return 0, nil
	}
	if _, err := task.fork(); err != nil {
		t.Fatal(err)
	}
	task.suspended = true
	task.trackWait()
	if id, until, err := task.PollThread(); err != nil || id != 0 || until.IsZero() || until != task.alarm {
		t.Fatalf("timer deadline: %d %v %v", id, until, err)
	}
	task.alarm = time.Now().Add(-time.Second)
	if id, _, err := task.PollThread(); err != nil || id != task.tid || task.nextSignal(task.thread) != 14 || !task.alarm.IsZero() {
		t.Fatalf("alarm delivery: %d %v", id, err)
	}
}
