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
