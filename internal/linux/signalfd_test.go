package linux

import (
	"encoding/binary"
	"io"
	"testing"

	"github.com/Sanjeever/lxnt/internal/cpu"
)

func TestSignalDescriptor(t *testing.T) {
	mem := make(data, 512)
	le := binary.LittleEndian
	task := NewTask(mem, io.Discard, io.Discard)
	const mask = 1<<9 | 1<<11
	le.PutUint64(mem[8:], mask|unblockable)
	if task.sigprocmask(sigBlock, 8, 0, 8) != 0 {
		t.Fatal("block signals")
	}
	signalfd := func(fd, addr, size, flags uint64, want int64) {
		t.Helper()
		r := cpu.Registers{cpu.RAX: 289, cpu.RDI: fd, cpu.RSI: addr, cpu.RDX: size, cpu.R10: flags}
		if _, _, err := task.Handle(&r); err != nil || int64(r[cpu.RAX]) != want {
			t.Fatalf("signalfd4(%d,%d,%d,%x) = %d %v, want %d", fd, addr, size, flags, int64(r[cpu.RAX]), err, want)
		}
	}
	const create = 0xffffffff
	signalfd(create, 8, 4, nonblockFlag, einval)
	signalfd(create, 8, 8, nonblockFlag|1, einval)
	signalfd(create, 510, 8, nonblockFlag, efault)
	signalfd(0, 8, 8, 0, einval)
	signalfd(9, 8, 8, 0, ebadf)
	signalfd(create, 8, 8, nonblockFlag|cloexecFlag, 3)
	if task.fcntl(3, 1, 0) != 1 || task.fcntl(3, 3, 0) != nonblockFlag|2 || task.dup2(3, 4) != 4 {
		t.Fatal("signalfd flags")
	}
	read := func(addr, size uint64, want int64) {
		t.Helper()
		if got, err := task.read(4, addr, size); err != nil || got != want {
			t.Fatalf("read = %d %v, want %d", got, err, want)
		}
	}
	read(32, 128, eagain)
	le.PutUint32(mem[400:], 1)
	le.PutUint64(mem[404:], 0x76543210)
	if task.epollCreate(0) != 5 || task.epollCtl(5, epollAdd, 3, 400) != 0 || task.epollWait(5, 420, 1, 0) != 0 {
		t.Fatal("register empty signal queue")
	}
	if task.kill(1, 12) != 0 || task.kill(1, 10) != 0 || task.kill(1, 10) != 0 {
		t.Fatal("queue blocked signals")
	}
	le.PutUint32(mem[16:], 3)
	le.PutUint16(mem[20:], 1)
	if task.poll(16, 1, 0) != 1 || le.Uint16(mem[22:]) != 1 ||
		task.epollWait(5, 420, 1, 0) != 1 || le.Uint64(mem[424:]) != 0x76543210 {
		t.Fatal("not readable")
	}
	read(32, 127, einval)
	read(500, 128, efault)
	if err := task.kill(1, 10); err != 0 {
		t.Fatal(err)
	}
	read(32, 256, 256)
	if le.Uint32(mem[32:]) != 10 || le.Uint32(mem[44:]) != 1 || le.Uint32(mem[48:]) != 1000 || le.Uint32(mem[160:]) != 12 ||
		task.poll(16, 1, 0) != 0 || task.sigpending(8, 8) != 0 || le.Uint64(mem[8:]) != 0 {
		t.Fatal("signal records or pending set")
	}
	task.QueueSignal(12)
	le.PutUint64(mem[8:], 1<<9)
	signalfd(3, 8, 8, 0, 3)
	read(32, 128, eagain)
	le.PutUint64(mem[8:], mask)
	signalfd(4, 8, 8, 0, 4)
	read(32, 128, 128)
	if le.Uint32(mem[32:]) != 12 {
		t.Fatal("mask update lost pending signal")
	}
	if task.close(3) != 0 || len(task.fds[5].epoll.watches) != 1 || task.close(4) != 0 || len(task.fds[5].epoll.watches) != 0 {
		t.Fatal("watch survived last close or disappeared on first close")
	}
}

func TestSignalDescriptorAfterFork(t *testing.T) {
	mem := make(data, 256)
	task := NewTask(mem, io.Discard, io.Discard)
	le := binary.LittleEndian
	task.blocked = 1 << (sigChild - 1)
	le.PutUint64(mem, task.blocked)
	if task.signalfd(-1, 0, 8, nonblockFlag) != 3 {
		t.Fatal("create signalfd")
	}
	var child *Task
	task.RunChild = func(c *Task) (uint8, error) {
		child = c
		child.Memory = make(data, 256)
		return 0, ErrChildRunning
	}
	if pid, err := task.fork(); pid != 2 || err != nil {
		t.Fatal(pid, err)
	}
	child.QueueSignal(sigChild)
	if n, _ := task.read(3, 16, 128); n != eagain {
		t.Fatal("parent consumed child's private signal")
	}
	task.FinishChild(child, 42)
	if n, err := task.read(3, 16, 128); err != nil || n != 128 || le.Uint32(mem[16:]) != sigChild || le.Uint32(mem[28:]) != 2 || le.Uint32(mem[56:]) != 42 {
		t.Fatalf("child status %d %v", n, err)
	}
	if task.wait4(2, 0, 0, 0) != 2 {
		t.Fatal("reading signalfd reaped child")
	}
}
func TestUnblockDefaultChildSignal(t *testing.T) {
	task := NewTask(make(data, 128), io.Discard, io.Discard)
	task.blocked = 1 << (sigChild - 1)
	var child *Task
	task.RunChild = func(c *Task) (uint8, error) { child = c; return 0, ErrChildRunning }
	if pid, err := task.fork(); pid != 2 || err != nil {
		t.Fatal(pid, err)
	}
	task.FinishChild(child, 0)
	if _, sig := task.selectedSignal(task.blocked); sig != sigChild {
		t.Fatal("missing blocked SIGCHLD")
	}
	task.blocked = 0
	if id, _, err := task.PollThread(); id != 1 || err != nil {
		t.Fatalf("unexpected default SIGCHLD delivery: %d %v", id, err)
	}
	if _, sig := task.selectedSignal(1 << (sigChild - 1)); sig != 0 || task.wait4(2, 0, 0, 0) != 2 {
		t.Fatal("SIGCHLD pending or exit status lost")
	}
}
