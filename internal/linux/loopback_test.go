package linux

import (
	"encoding/binary"
	"io"
	"testing"

	"github.com/Sanjeever/lxnt/internal/cpu"
)

func streamPair(t *testing.T) (*Task, data) {
	t.Helper()
	mem := make(data, pipeCapacity+64)
	task := NewTask(mem, io.Discard, io.Discard)
	mem[0] = afInet
	binary.BigEndian.PutUint16(mem[2:], 16379)
	binary.BigEndian.PutUint32(mem[4:], loopback)
	if task.socket(afInet, sockStream|sockNonblock, 0) != 3 || task.socket(afInet, sockStream, 0) != 4 ||
		task.bind(task.fds[3].stream, 0, 16) != 0 || task.connect(task.fds[4].openFile, 0, 16) != econnrefused ||
		task.listen(task.fds[3].stream, 1) != 0 || task.accept(task.fds[3].openFile, 0, 0, 0) != eagain {
		t.Fatal("listener setup")
	}
	return task, mem
}

func TestStreamEvents(t *testing.T) {
	task, mem := streamPair(t)
	server, client := task.fds[3].openFile, task.fds[4].openFile
	mem[16] = 1
	if task.epollCreate(0) != 5 || task.epollCtl(5, epollAdd, 3, 16) != 0 || task.epollWait(5, 32, 1, 0) != 0 ||
		task.connect(client, 0, 16) != 0 || task.epollWait(5, 32, 1, 0) != 1 || mem[32] != 1 || task.pending != 1 {
		t.Fatal("listener readiness")
	}
	if n, err := task.write(4, 0, 16); n != 16 || err != nil {
		t.Fatalf("queued write: %d %v", n, err)
	}
	if task.accept(server, 0, 0, sockCloexec|sockNonblock) != 6 || task.fcntl(6, 1, 0) != 1 ||
		task.fcntl(6, 3, 0) != 0x802 || task.pending != 0 || task.epollWait(5, 32, 1, 0) != 0 {
		t.Fatal("accepted descriptor")
	}
	binary.LittleEndian.PutUint32(mem[16:], 0x2001)
	if task.epollCtl(5, epollAdd, 6, 16) != 0 || task.epollWait(5, 32, 1, 0) != 1 || mem[32] != 1 ||
		task.dup2(4, 7) != 7 || task.close(4) != 0 {
		t.Fatal("child readiness or duplicate")
	}
	if n, err := task.read(6, 48, 32); n != 16 || err != nil || string(mem[48:64]) != string(mem[:16]) {
		t.Fatalf("queued read: %d %v", n, err)
	}
	if task.epollWait(5, 32, 1, 0) != 0 || task.close(7) != 0 || task.epollWait(5, 32, 1, 0) != 1 ||
		binary.LittleEndian.Uint32(mem[32:]) != 0x2001 || task.close(6) != 0 || task.close(3) != 0 ||
		len(task.ports) != 0 || len(task.fds[5].epoll.watches) != 0 {
		t.Fatal("EOF or leaked socket")
	}
}

func TestStreamCapacityAndCleanup(t *testing.T) {
	task, _ := streamPair(t)
	server, client := task.fds[3].openFile, task.fds[4].openFile
	if task.connect(client, 0, 16) != 0 || task.fcntl(4, 4, sockNonblock) != 0 {
		t.Fatal("connect")
	}
	if n, err := task.write(4, 0, pipeCapacity+1); n != pipeCapacity || err != nil {
		t.Fatalf("short write: %d %v", n, err)
	}
	if n, err := task.write(4, 0, 1); n != eagain || err != nil {
		t.Fatalf("full stream: %d %v", n, err)
	}
	task.nofile.soft = 5
	if task.accept(server, 0, 0, 0) != emfile || task.pending != 1 || task.close(3) != 0 || task.pending != 0 {
		t.Fatal("queued connection lifetime")
	}
	if _, err := task.write(4, 0, 1); err == nil {
		t.Fatal("write succeeded after listener closed")
	}
}

func TestAcceptedStreamKeepsPort(t *testing.T) {
	task, _ := streamPair(t)
	if task.connect(task.fds[4].openFile, 0, 16) != 0 || task.accept(task.fds[3].openFile, 0, 0, 0) != 5 ||
		task.close(3) != 0 || task.socket(afInet, sockStream, 0) != 3 {
		t.Fatal("setup")
	}
	s := task.fds[3].stream
	if task.bind(s, 0, 16) != eaddrinuse || task.close(5) != 0 || task.bind(s, 0, 16) != 0 {
		t.Fatal("accepted port lifetime")
	}
}

func TestStreamNamespace(t *testing.T) {
	task, mem := streamPair(t)
	other := NewTask(mem, io.Discard, io.Discard)
	if other.socket(afInet, sockStream, 0) != 3 || other.connect(other.fds[3].openFile, 0, 16) != econnrefused {
		t.Fatal("crossed invocation boundary")
	}
	binary.BigEndian.PutUint32(mem[4:], 0xc0000201)
	if task.connect(task.fds[4].openFile, 0, 16) != eaddrnotavail || task.pending != 0 {
		t.Fatal("non-loopback connect")
	}
}

func TestAcceptWaitFailures(t *testing.T) {
	task, mem := streamPair(t)
	defer task.CloseDescriptors()
	check := func(fd, flags uint64, want int64) {
		t.Helper()
		r := cpu.Registers{cpu.RAX: sysAccept4, cpu.RDI: fd, cpu.R10: flags}
		if _, _, err := task.Handle(&r); err != nil || int64(r[cpu.RAX]) != want {
			t.Fatalf("accept4(%d, %#x): %d %v, want %d", fd, flags, int64(r[cpu.RAX]), err, want)
		}
	}
	check(3, 0, eagain)
	check(4, 0, einval)
	check(1, 0, enotsock)
	check(5, 0, ebadf)
	if task.fcntl(3, 4, 0) != 0 {
		t.Fatal("blocking listener")
	}
	check(3, 1, einval)
	task.nofile.soft = 5
	check(3, 0, emfile)
	task.nofile.soft = 6
	mem[24] = 16
	r := cpu.Registers{cpu.RAX: sysAccept, cpu.RDI: 3, cpu.RSI: uint64(len(mem)), cpu.RDX: 24}
	if _, _, err := task.Handle(&r); err != nil {
		t.Fatal(err)
	}
	if tid, _, err := task.PollThread(); err != nil || tid != 0 {
		t.Fatalf("early validation of peer buffer: %d %v", tid, err)
	}
	if task.connect(task.fds[4].openFile, 0, 16) != 0 {
		t.Fatal("connect")
	}
	if tid, _, err := task.PollThread(); err != nil || tid != 1 || int64(r[cpu.RAX]) != efault ||
		task.pending != 0 || task.descriptor(5) != closedFD {
		t.Fatalf("peer copy failure: %d %v %d", tid, err, int64(r[cpu.RAX]))
	}
	stop := make(chan struct{})
	task.Stop = stop
	r = cpu.Registers{cpu.RAX: sysAccept, cpu.RDI: 3}
	if _, _, err := task.Handle(&r); err != nil {
		t.Fatal(err)
	}
	close(stop)
	if _, err := task.NextThread(); err != ErrStopped {
		t.Fatalf("stop accept: %v", err)
	}
}

func TestAcceptSignal(t *testing.T) {
	for _, restart := range []bool{false, true} {
		task, mem := streamPair(t)
		defer task.CloseDescriptors()
		task.Memory = signalMemory{mem}
		if task.fcntl(3, 4, 0) != 0 {
			t.Fatal("blocking listener")
		}
		copy(mem[256:], []byte{0x0f, 5})
		c := cpu.New(signalMemory{mem}, 256, 4000, 2)
		c.Regs[cpu.RAX], c.Regs[cpu.RDI] = sysAccept, 3
		if err := c.Run(); err != nil {
			t.Fatal(err)
		}
		if _, _, err := task.Handle(&c.Regs); err != nil {
			t.Fatal(err)
		}
		task.actions[13] = signalAction{handler: 512, restorer: 768, flags: 0x4000004}
		if restart {
			task.actions[13].flags |= 0x10000000
		}
		task.QueueSignal(14)
		if tid, _, err := task.PollThread(); err != nil || tid != 1 {
			t.Fatalf("signal wake: %d %v", tid, err)
		}
		if err := task.DeliverSignal(c); err != nil {
			t.Fatal(err)
		}
		c.Regs[cpu.RSP] += 8
		if err := task.sigreturn(&c.Regs); err != nil {
			t.Fatal(err)
		}
		if !restart {
			if c.IP != 258 || int64(c.Regs[cpu.RAX]) != -4 {
				t.Fatal("missing EINTR")
			}
			continue
		}
		if task.connect(task.fds[4].openFile, 0, 16) != 0 || c.IP != 256 || c.Regs[cpu.RAX] != sysAccept {
			t.Fatal("missing accept restart")
		}
		if err := c.Run(); err != nil {
			t.Fatal(err)
		}
		if _, _, err := task.Handle(&c.Regs); err != nil || c.Regs[cpu.RAX] != 5 {
			t.Fatalf("accept after restart: %d %v", c.Regs[cpu.RAX], err)
		}
	}
}
