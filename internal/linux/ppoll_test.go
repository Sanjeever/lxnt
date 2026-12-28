package linux

import (
	"encoding/binary"
	"io"
	"math"
	"testing"
	"time"

	"github.com/Sanjeever/lxnt/internal/cpu"
)

func callPPoll(t *testing.T, task *Task, fds, count, timeout, mask uint64) *cpu.Registers {
	t.Helper()
	r := cpu.Registers{cpu.RAX: 271, cpu.RDI: fds, cpu.RSI: count, cpu.RDX: timeout, cpu.R10: mask, cpu.R8: 8}
	if _, exit, err := task.Handle(&r); exit || err != nil {
		t.Fatalf("ppoll: exit=%v err=%v", exit, err)
	}
	return &r
}

func TestPPollUnixStream(t *testing.T) {
	mem := make(data, 64)
	task := NewTask(mem, io.Discard, io.Discard)
	if task.socketpair(afUnix, sockStream, 0, 0) != 0 {
		t.Fatal("socketpair")
	}
	le := binary.LittleEndian
	mem[16], mem[20], mem[22] = 3, 1, 0xff
	le.PutUint64(mem[40:], 2000000)
	start := time.Now()
	r := callPPoll(t, task, 16, 1, 32, 0)
	if id, err := task.NextThread(); id != 1 || err != nil || r[cpu.RAX] != 0 ||
		time.Since(start) < 2*time.Millisecond || mem[22] != 0 || le.Uint64(mem[40:]) != 0 {
		t.Fatalf("timeout: tid=%d result=%d output=%x err=%v", id, int64(r[cpu.RAX]), mem[16:48], err)
	}
	mem[32] = 10
	r = callPPoll(t, task, 16, 1, 32, 0)
	id, until, err := task.PollThread()
	if id != 0 || until.IsZero() || err != nil {
		t.Fatalf("wait: tid=%d until=%v err=%v", id, until, err)
	}
	// 等待期间其他线程写入 pollfd，原来的请求仍应有效，返回时只写 revents。
	mem[20] = 0
	if n, err := task.write(4, 0, 1); err != nil || n != 1 {
		t.Fatal("peer write")
	}
	before := time.Until(until)
	id, _, err = task.PollThread()
	after := time.Until(until)
	left := time.Duration(le.Uint64(mem[32:]))*time.Second + time.Duration(le.Uint64(mem[40:]))
	if err != nil || id != 1 || r[cpu.RAX] != 1 || mem[20] != 0 || mem[22] != 1 || left < after || left > before {
		t.Fatalf("ready: tid=%d result=%d left=%v output=%x err=%v", id, int64(r[cpu.RAX]), left, mem[16:48], err)
	}
	clear(mem[32:])
	mem[20], mem[22] = 1, 0
	r = callPPoll(t, task, 16, 1, 32, 0)
	if r[cpu.RAX] != 1 || mem[22] != 1 {
		t.Fatalf("zero timeout: result=%d revents=%d", int64(r[cpu.RAX]), mem[22])
	}
}

func TestPPollErrors(t *testing.T) {
	mem := make(data, 64)
	task := NewTask(mem, io.Discard, io.Discard)
	for _, tc := range []struct {
		sec, ns, fds, count, timeout, mask uint64
		want                               int64
	}{
		{0, 0, 16, 1, 32, 8, enosys},
		{0, 0, 16, 1, 49, 0, efault},
		{0, 0, 57, 1, 32, 0, efault},
		{0, 0, 16, 1025, 32, 0, einval},
		{0, 1e9, 16, 1, 32, 0, einval},
		{0, math.MaxUint64, 16, 1, 32, 0, einval},
		{math.MaxUint64, 0, 16, 1, 32, 0, einval},
		{30, 1, 16, 1, 32, 0, enosys},
		{0, 0, math.MaxUint64, 0, 32, 0, 0},
	} {
		binary.LittleEndian.PutUint64(mem[32:], tc.sec)
		binary.LittleEndian.PutUint64(mem[40:], tc.ns)
		r := callPPoll(t, task, tc.fds, tc.count, tc.timeout, tc.mask)
		if int64(r[cpu.RAX]) != tc.want || task.pollWait != nil {
			t.Errorf("ppoll %+v: %d", tc, int64(r[cpu.RAX]))
		}
	}
	mem[16] = 42
	if r := callPPoll(t, task, 16, 1, 0, 0); r[cpu.RAX] != 1 || mem[22] != invalid {
		t.Fatalf("invalid fd: result=%d revents=%d", int64(r[cpu.RAX]), mem[22])
	}
}

func TestPPollSignalAndCancellation(t *testing.T) {
	mem := make(data, 64)
	task := NewTask(mem, io.Discard, io.Discard)
	stop := make(chan struct{})
	task.Stop = stop
	task.actions[13] = signalAction{handler: 256, flags: 0x10000000} // SA_RESTART
	binary.LittleEndian.PutUint64(mem[32:], math.MaxInt64)
	if r := callPPoll(t, task, 0, 0, 32, 0); int64(r[cpu.RAX]) != enosys {
		t.Fatalf("overflow: %d", int64(r[cpu.RAX]))
	}
	clear(mem[32:])
	mem[32] = 60
	r := callPPoll(t, task, 0, 0, 32, 0)
	id, until, err := task.PollThread()
	if id != 0 || time.Until(until) < 30*time.Second || err != nil {
		t.Fatalf("long wait: tid=%d until=%v err=%v", id, until, err)
	}
	// 预填与原截止时间不同的值，即使连续读时钟落在同一刻度也可验证写回。
	mem[32] = 1
	task.QueueSignal(14)
	before := time.Until(until)
	id, _, err = task.PollThread()
	after := time.Until(until)
	le := binary.LittleEndian
	left := time.Duration(le.Uint64(mem[32:]))*time.Second + time.Duration(le.Uint64(mem[40:]))
	if err != nil || id != 1 || int64(r[cpu.RAX]) != -4 || left < after || left > before {
		t.Fatalf("interrupted: tid=%d result=%d left=%v err=%v", id, int64(r[cpu.RAX]), left, err)
	}
	task.inbox.pending = 0
	callPPoll(t, task, 0, 0, 0, 0)
	if id, until, err := task.PollThread(); id != 0 || !until.IsZero() || err != nil {
		t.Fatalf("indefinite wait: tid=%d until=%v err=%v", id, until, err)
	}
	close(stop)
	if _, err := task.NextThread(); err != ErrStopped {
		t.Fatalf("stop: %v", err)
	}
}

func TestPPollReadinessWithSignal(t *testing.T) {
	mem := make(data, 64)
	task := NewTask(mem, io.Discard, io.Discard)
	task.actions[13] = signalAction{handler: 256}
	if task.pipe(0) != 0 {
		t.Fatal("pipe")
	}
	mem[16], mem[20] = 3, 1
	r := callPPoll(t, task, 16, 1, 0, 0)
	if id, _, err := task.PollThread(); err != nil || id != 0 {
		t.Fatalf("wait: tid=%d err=%v", id, err)
	}
	if err := task.close(4); err != 0 {
		t.Fatal("close writer")
	}
	task.QueueSignal(14)
	if id, _, err := task.PollThread(); err != nil || id != 1 || r[cpu.RAX] != 1 ||
		mem[22] != hup || task.nextSignal(task.thread) != 14 {
		t.Fatalf("hangup: tid=%d result=%d revents=%d err=%v", id, int64(r[cpu.RAX]), mem[22], err)
	}
}
