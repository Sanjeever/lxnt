package linux

import (
	"bytes"
	"encoding/binary"
	"io"
	"testing"

	"github.com/Sanjeever/lxnt/internal/cpu"
)

func waitSignal(t *testing.T, task *Task, info uint64) *cpu.Registers {
	t.Helper()
	r := cpu.Registers{cpu.RAX: 128, cpu.RDI: 8, cpu.RSI: info, cpu.R10: 8}
	if _, exited, err := task.Handle(&r); exited || err != nil {
		t.Fatalf("rt_sigtimedwait: exited=%t err=%v", exited, err)
	}
	return &r
}

func TestSigwaitPending(t *testing.T) {
	mem := data(bytes.Repeat([]byte{0xff}, 161))
	task := NewTask(mem, io.Discard, io.Discard)
	task.blocked = 1<<9 | 1<<11
	le := binary.LittleEndian
	le.PutUint64(mem[8:], task.blocked)
	if task.kill(1, 10) != 0 || task.tgkill(1, 1, 12) != 0 {
		t.Fatal("queue signals")
	}
	for _, tc := range []struct {
		sig  uint64
		code int32
	}{{12, -6}, {10, 0}} {
		r := waitSignal(t, task, 32)
		var want [128]byte
		le.PutUint32(want[:], uint32(tc.sig))
		le.PutUint32(want[8:], uint32(tc.code))
		le.PutUint32(want[16:], 1)
		le.PutUint32(want[20:], 1000)
		if r[cpu.RAX] != tc.sig || !bytes.Equal(mem[32:160], want[:]) || mem[31] != 0xff || mem[160] != 0xff {
			t.Fatalf("signal %d: result=%d info=%x", tc.sig, int64(r[cpu.RAX]), mem[32:160])
		}
	}
	if task.sigpending(16, 8) != 0 || le.Uint64(mem[16:]) != 0 || task.blocked != 1<<9|1<<11 {
		t.Fatal("consumed signal remained pending or wait changed mask")
	}
}

func TestSigwaitThreads(t *testing.T) {
	mem := make(data, 256)
	task := NewTask(mem, io.Discard, io.Discard)
	task.SpawnThread = func(int32, uint64, uint64) {}
	task.blocked = 1 << 9
	binary.LittleEndian.PutUint64(mem[8:], task.blocked)
	if task.clone([6]uint64{0xd0f00, 240}) != 2 {
		t.Fatal("clone")
	}
	first := waitSignal(t, task, 0)
	if id, _, err := task.PollThread(); id != 2 || err != nil {
		t.Fatalf("worker: tid=%d err=%v", id, err)
	}
	second := waitSignal(t, task, 32)
	clear(mem[8:16]) // 调度时使用进入系统调用时复制的掩码。
	if id, _, err := task.PollThread(); id != 0 || err != nil {
		t.Fatalf("both waiting: tid=%d err=%v", id, err)
	}
	if task.tgkill(1, 2, 10) != 0 {
		t.Fatal("tgkill")
	}
	if id, _, err := task.PollThread(); id != 2 || err != nil || second[cpu.RAX] != 10 || mem[32] != 10 {
		t.Fatalf("directed signal: tid=%d result=%d err=%v", id, int64(second[cpu.RAX]), err)
	}
	if task.kill(1, 10) != 0 || task.kill(1, 12) != enosys {
		t.Fatal("process signal disposition")
	}
	if id, _, err := task.PollThread(); id != 1 || err != nil || first[cpu.RAX] != 10 {
		t.Fatalf("process signal: tid=%d result=%d err=%v", id, int64(first[cpu.RAX]), err)
	}
}

func TestSigwaitFailures(t *testing.T) {
	mem := make(data, 160)
	task := NewTask(mem, io.Discard, io.Discard)
	task.blocked = 1 << 9
	binary.LittleEndian.PutUint64(mem[8:], task.blocked|unblockable)
	task.QueueSignal(10)
	for _, tc := range []struct {
		set, timeout, size uint64
		want               int64
	}{{8, 0, 4, einval}, {153, 0, 8, efault}, {8, 16, 8, enosys}} {
		r := cpu.Registers{cpu.RAX: 128, cpu.RDI: tc.set, cpu.RDX: tc.timeout, cpu.R10: tc.size}
		if _, _, err := task.Handle(&r); err != nil || int64(r[cpu.RAX]) != tc.want {
			t.Fatalf("wait %+v: result=%d err=%v", tc, int64(r[cpu.RAX]), err)
		}
	}
	if r := waitSignal(t, task, 33); int64(r[cpu.RAX]) != efault || task.inbox.pending != 0 {
		t.Fatalf("bad siginfo: result=%d pending=%x", int64(r[cpu.RAX]), task.inbox.pending)
	}
	waitSignal(t, task, 0)
	if task.tgkill(1, 1, 9) != enosys || task.tgkill(1, 1, 19) != enosys {
		t.Fatal("accepted uncatchable signal")
	}
	stop := make(chan struct{})
	task.Stop = stop
	close(stop)
	if _, err := task.NextThread(); err != ErrStopped {
		t.Fatalf("stop: %v", err)
	}
}

func TestSigwaitInterrupt(t *testing.T) {
	mem := make(data, 160)
	task := NewTask(mem, io.Discard, io.Discard)
	task.actions[11] = signalAction{handler: 256, flags: 0x10000000} // SA_RESTART
	binary.LittleEndian.PutUint64(mem[8:], 1<<9)
	r := waitSignal(t, task, 32)
	task.QueueSignal(12)
	if id, _, err := task.PollThread(); id != 1 || err != nil || int64(r[cpu.RAX]) != -4 ||
		task.nextSignal(task.thread) != 12 || mem[32] != 0 {
		t.Fatalf("interrupted: tid=%d result=%d err=%v", id, int64(r[cpu.RAX]), err)
	}
}

func TestSigwaitChildStatus(t *testing.T) {
	mem := make(data, 160)
	task := NewTask(mem, io.Discard, io.Discard)
	var child *Task
	task.RunChild = func(c *Task) (uint8, error) {
		child = c
		return 0, ErrChildRunning
	}
	if id, err := task.fork(); id != 2 || err != nil {
		t.Fatalf("fork: pid=%d err=%v", id, err)
	}
	le := binary.LittleEndian
	le.PutUint64(mem[8:], 1<<(sigChild-1))
	r := waitSignal(t, task, 32)
	task.FinishChild(child, 37)
	if id, _, err := task.PollThread(); id != 1 || err != nil || r[cpu.RAX] != sigChild ||
		le.Uint32(mem[40:]) != 1 || le.Uint32(mem[48:]) != 2 || le.Uint32(mem[56:]) != 37 ||
		task.wait4(2, 0, 0, 0) != 2 {
		t.Fatalf("SIGCHLD: tid=%d result=%d info=%x err=%v", id, int64(r[cpu.RAX]), mem[32:64], err)
	}
}
