package linux

import (
	"encoding/binary"
	"io"
	"testing"
	"time"

	"github.com/Sanjeever/lxnt/internal/cpu"
)

func TestThreadTimer(t *testing.T) {
	mem := make(data, 512)
	task := NewTask(mem, io.Discard, io.Discard)
	task.SpawnThread = func(int32, uint64, uint64) {}
	if task.clone([6]uint64{0xd0f00, 480}) != 2 {
		t.Fatal("clone")
	}
	call := func(nr, a, b, c, d uint64, want int64) {
		t.Helper()
		r := cpu.Registers{cpu.RAX: nr, cpu.RDI: a, cpu.RSI: b, cpu.RDX: c, cpu.R10: d}
		if _, _, err := task.Handle(&r); err != nil || int64(r[cpu.RAX]) != want {
			t.Fatalf("syscall %d got %d %v, want %d", nr, int64(r[cpu.RAX]), err, want)
		}
	}
	le := binary.LittleEndian
	le.PutUint64(mem[16:], 0x1234567887654321)
	mem[24], mem[28], mem[32] = 35, 4, 3
	call(222, 7, 16, 8, 0, einval)
	mem[32] = 2
	call(222, 7, 16, 510, 0, efault)
	call(222, 7, 16, 8, 0, 0)
	id := uint64(le.Uint32(mem[8:]))
	call(222, 7, 16, 8, 0, eagain)
	call(223, id, 0, 500, 0, efault)
	le.PutUint64(mem[104:], 1e9)
	call(223, id, 0, 80, 0, einval)
	le.PutUint64(mem[104:], 0)
	le.PutUint64(mem[96:], 600)
	call(223, id, 0, 80, 0, enosys)
	task.Stop = make(chan struct{})
	mem[104] = 1
	call(223, id, 0, 80, 0, enosys)
	mem[104] = 0
	call(223, id, 0, 80, 0, 0)
	if !task.AlarmArmed() {
		t.Fatal("timer not armed")
	}
	le.PutUint64(mem[96:], 0)
	call(223, id, 0, 80, 120, 0)
	if task.AlarmArmed() || le.Uint64(mem[136:]) < 598 || le.Uint64(mem[136:]) > 600 {
		t.Fatal("disarm or remaining time")
	}
	task.actions[34].handler = 256
	le.PutUint64(mem[104:], 2e6)
	call(223, id, 0, 80, 0, 0)
	time.Sleep(2 * time.Millisecond)
	if tid, _, err := task.PollThread(); err != nil || tid != 2 || task.nextSignal(task.thread) != 35 ||
		task.nextSignal(task.threads[0]) != 0 || task.AlarmArmed() {
		t.Fatalf("wrong timer delivery: tid=%d sig=%d armed=%t err=%v", tid, task.nextSignal(task.thread), task.AlarmArmed(), err)
	}
	le.PutUint64(mem[160:], 1<<34)
	if task.signalfd(-1, 160, 8, nonblockFlag) != 3 {
		t.Fatal("signalfd")
	}
	if n, err := task.read(3, 192, 128); n != 128 || err != nil || mem[192] != 35 ||
		int32(le.Uint32(mem[200:])) != -2 || uint64(le.Uint32(mem[216:])) != id ||
		le.Uint64(mem[240:]) != le.Uint64(mem[16:]) {
		t.Fatalf("timer siginfo: %d %v %x", n, err, mem[192:256])
	}
	call(226, id, 0, 0, 0, 0)
	call(226, id, 0, 0, 0, einval)
	call(223, id, 0, 80, 0, einval)
}

func TestThreadTimerLifetime(t *testing.T) {
	mem := make(data, 160)
	copy(mem, "tool\x00")
	task := NewTask(mem, io.Discard, io.Discard)
	task.LoadFiles([]File{{Name: "tool", Executable: true}})
	mem[24], mem[28], mem[32], mem[96] = 36, 4, 1, 3
	if task.timerCreate(7, 16, 8) != 0 || task.timerSettime(0, 0, 80, 0) != 0 {
		t.Fatal("create and arm")
	}
	task.RunChild = func(child *Task) (uint8, error) {
		if child.AlarmArmed() || child.timer != nil {
			t.Fatal("fork inherited timer")
		}
		return 0, nil
	}
	if pid, err := task.fork(); pid != 2 || err != nil || !task.AlarmArmed() {
		t.Fatalf("fork: %d %v", pid, err)
	}
	task.ReplaceImage = func([]byte, []string, []string) error { return nil }
	if task.execve(0, 0, 0) != 0 || task.AlarmArmed() || task.timer != nil {
		t.Fatal("timer survived exec")
	}
}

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
