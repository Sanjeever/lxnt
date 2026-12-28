package linux

import (
	"encoding/binary"
	"io"
	"slices"
	"testing"

	"github.com/Sanjeever/lxnt/internal/cpu"
)

func unixReadPair(t *testing.T, flags uint32) (*Task, *Task, data) {
	t.Helper()
	mem := make(data, 128)
	copy(mem[8:], "ping")
	parent := NewTask(mem, io.Discard, io.Discard)
	if parent.socketpair(afUnix, sockStream|flags, 0, 0) != 0 {
		t.Fatal("socketpair")
	}
	childMem := make(data, 64)
	var child *Task
	parent.RunChild = func(c *Task) (uint8, error) {
		child = c
		c.Memory = childMem
		return 0, ErrChildRunning
	}
	if id, err := parent.fork(); id != 2 || err != nil || child.close(4) != 0 {
		t.Fatalf("fork: pid=%d err=%v", id, err)
	}
	return parent, child, childMem
}

func TestUnixBlockingRead(t *testing.T) {
	parent, child, mem := unixReadPair(t, 0)
	var r cpu.Registers
	block := func(nr, addr uint64) {
		t.Helper()
		r = cpu.Registers{cpu.RAX: nr, cpu.RDI: 3, cpu.RSI: addr, cpu.RDX: 16384}
		if _, exit, err := child.Handle(&r); err != nil || exit {
			t.Fatalf("read: exit=%v err=%v", exit, err)
		}
		if id, until, err := child.PollThread(); id != 0 || !until.IsZero() || err != nil {
			t.Fatalf("expected blocked reader: tid=%d until=%v err=%v", id, until, err)
		}
	}
	resume := func(want int64) {
		t.Helper()
		if id, _, err := child.PollThread(); id != child.pid || err != nil || int64(r[cpu.RAX]) != want {
			t.Fatalf("resume: tid=%d result=%d want=%d err=%v", id, int64(r[cpu.RAX]), want, err)
		}
	}
	write := func() {
		t.Helper()
		if n, err := parent.write(4, 8, 4); n != 4 || err != nil {
			t.Fatalf("write: %d %v", n, err)
		}
	}
	block(sysRead, 64)
	write()
	resume(efault)
	if n, err := child.read(3, 0, 4); n != 4 || err != nil || string(mem[:4]) != "ping" {
		t.Fatal("read fault consumed payload")
	}
	// 父进程在子进程恢复前已收到边沿通知。子进程读空队列后必须允许再次通知。
	binary.LittleEndian.PutUint32(parent.Memory.(data)[16:], epollEdge|1)
	if parent.epollCreate(0) != 5 || parent.epollCtl(5, epollAdd, 3, 16) != 0 {
		t.Fatal("watch reader")
	}
	for _, nr := range []uint64{sysRecvfrom, sysRead} {
		clear(mem[8:12])
		block(nr, 8)
		write()
		if parent.epollWait(5, 32, 1, 0) != 1 || parent.epollWait(5, 32, 1, 0) != 0 {
			t.Fatal("expected one read edge")
		}
		resume(4)
		if string(mem[8:12]) != "ping" {
			t.Fatal("missing payload")
		}
	}
	block(sysRead, 8)
	child.actions[9] = signalAction{handler: 256}
	child.QueueSignal(10)
	resume(-4)
	child.inbox.pending = 0
	block(sysRecvfrom, 8)
	if parent.close(4) != 0 {
		t.Fatal("close writer")
	}
	resume(0)
}

func TestUnixNonblockingRead(t *testing.T) {
	_, child, _ := unixReadPair(t, sockNonblock)
	for _, nr := range []uint64{sysRead, sysRecvfrom} {
		r := cpu.Registers{cpu.RAX: nr, cpu.RDI: 3, cpu.RDX: 8}
		if _, _, err := child.Handle(&r); err != nil || int64(r[cpu.RAX]) != eagain {
			t.Fatalf("nonblocking syscall %d: result=%d err=%v", nr, int64(r[cpu.RAX]), err)
		}
		if tid, _, err := child.PollThread(); tid != child.pid || err != nil {
			t.Fatalf("blocked nonblocking read: tid=%d err=%v", tid, err)
		}
	}
}

func TestUnixReadBeforeAccept(t *testing.T) {
	mem := data("\x01\x00/db\x00")
	parent := NewTask(mem, io.Discard, io.Discard)
	if parent.socket(afUnix, sockStream, 0) != 3 ||
		parent.socketCall(call{sysBind, [6]uint64{3, 0, 6}}) != 0 ||
		parent.socketCall(call{sysListen, [6]uint64{3, 1}}) != 0 {
		t.Fatal("listen")
	}
	var child *Task
	parent.RunChild = func(c *Task) (uint8, error) {
		child = c
		c.Memory = slices.Clone(mem)
		return 0, ErrChildRunning
	}
	if id, err := parent.fork(); err != nil || id != 2 || child.close(3) != 0 ||
		child.socket(afUnix, sockStream, 0) != 3 ||
		child.socketCall(call{sysConnect, [6]uint64{3, 0, 6}}) != 0 {
		t.Fatalf("connect: pid=%d err=%v", id, err)
	}
	r := cpu.Registers{cpu.RAX: sysRecvfrom, cpu.RDI: 3}
	if _, _, err := child.Handle(&r); err != nil || r[cpu.RAX] != 0 {
		t.Fatalf("zero byte recvfrom: %d %v", int64(r[cpu.RAX]), err)
	}
	r = cpu.Registers{cpu.RAX: sysRecvfrom, cpu.RDI: 3, cpu.RDX: 16384}
	if _, _, err := child.Handle(&r); err != nil {
		t.Fatal(err)
	}
	if id, _, err := child.PollThread(); id != 0 || err != nil {
		t.Fatalf("pending connection read: tid=%d err=%v", id, err)
	}
	if parent.close(3) != 0 {
		t.Fatal("close listener")
	}
	if id, _, err := child.PollThread(); id != child.pid || err != nil || int64(r[cpu.RAX]) != econnreset {
		t.Fatalf("reset: tid=%d result=%d err=%v", id, int64(r[cpu.RAX]), err)
	}
	if n, err := child.read(3, 0, 8); n != 0 || err != nil {
		t.Fatalf("EOF after reset: %d %v", n, err)
	}
}

func TestUnixSocketError(t *testing.T) {
	mem := make(data, 64)
	task := NewTask(mem, io.Discard, io.Discard)
	if task.socketpair(afUnix, sockStream, 0, 0) != 0 || task.dup2(3, 5) != 5 {
		t.Fatal("open Unix stream pair")
	}
	check := func(fd uint64, want uint32) {
		t.Helper()
		mem[16] = 4
		binary.LittleEndian.PutUint32(mem[8:], 999)
		rc := task.socketCall(call{sysGetsockopt, [6]uint64{fd, solSocket, 4, 8, 16}})
		if got := binary.LittleEndian.Uint32(mem[8:]); rc != 0 || got != want || mem[16] != 4 {
			t.Fatalf("SO_ERROR on %d: rc=%d got=%d want=%d", fd, rc, got, want)
		}
	}
	check(3, 0)
	if n, err := task.write(3, 8, 4); n != 4 || err != nil || task.close(4) != 0 {
		t.Fatal("close peer with unread data")
	}
	if task.fds[3].stream.events(0)&pollErr == 0 {
		t.Fatal("reset not reported")
	}
	check(5, 104)
	check(3, 0)
	if task.fds[3].stream.events(0)&pollErr != 0 {
		t.Fatal("reset still pending")
	}
}

func TestUnixPathLimits(t *testing.T) {
	mem := make(data, 64)
	copy(mem, "\x01\x00vol/a\x00")
	copy(mem[8:], "\x01\x00tmp\x00")
	task := NewTask(mem, io.Discard, io.Discard)
	task.LoadFiles([]File{{Name: "vol", Directory: true}})
	if err := task.MountVolume("vol", func([]File) error { return nil }, false); err != nil {
		t.Fatal(err)
	}
	for i := 3; i <= 5; i++ {
		if task.socket(afUnix, sockStream|sockNonblock, 0) != int64(i) {
			t.Fatal("create socket")
		}
	}
	bind := func(addr, size uint64) int64 {
		return task.socketCall(call{sysBind, [6]uint64{3, addr, size}})
	}
	if bind(0, 8) != enosys || bind(0, 111) != einval || bind(60, 8) != efault ||
		bind(16, 8) != einval || len(task.Files) != 1 {
		t.Fatal("invalid address or persistent socket node")
	}
	mem[16] = afUnix
	if bind(16, 8) != enosys || bind(8, 6) != 0 || task.socketCall(call{sysListen, [6]uint64{3, 0}}) != 0 {
		t.Fatal("abstract address or pathname bind")
	}
	connect := call{sysConnect, [6]uint64{4, 8, 6}}
	if task.chmod(10, 0400) != 0 || task.socketCall(connect) != eacces || task.chmod(10, 0600) != 0 {
		t.Fatal("connect requires write permission")
	}
	next := NewTask(mem, io.Discard, io.Discard)
	next.LoadFiles(slices.Clone(task.Files))
	if next.socket(afUnix, sockStream, 0) != 3 || next.connectUnix(next.fds[3].openFile, 8, 6) != econnrefused {
		t.Fatal("listener survived restart")
	}
	if task.socketCall(connect) != 0 || task.dup2(3, 6) != 6 || task.close(3) != 0 {
		t.Fatal("queue connection and duplicate listener")
	}
	connect.args[0] = 5
	if task.socketCall(connect) != eagain || task.close(6) != 0 || task.pending != 0 || task.socketCall(connect) != econnrefused {
		t.Fatal("backlog or last close")
	}
}

func TestUnixPathStream(t *testing.T) {
	mem := make(data, 256)
	copy(mem, "\x01\x00/alias/db\x00")
	copy(mem[16:], "\x01\x00/run/db\x00")
	task := NewTask(mem, io.Discard, io.Discard)
	task.LoadFiles([]File{
		{Name: "run", Directory: true, Owner: &Owner{}, Mode: 01777},
		{Name: "alias", Link: "run"},
	})
	task.Ingress = &Ingress{Listen: func() (Listener, error) {
		t.Fatal("published a Unix socket")
		return nil, nil
	}}
	check := func(nr int32, fd, a, b uint64, want int64) {
		t.Helper()
		got, err := task.handleSocket(call{nr, [6]uint64{fd, a, b}})
		if got != want || err != nil {
			t.Fatalf("syscall %d fd %d: %d, %v, want %d", nr, fd, got, err, want)
		}
	}
	if task.socket(afUnix, sockStream|sockNonblock, 0) != 3 || task.socket(afUnix, sockStream, 0) != 4 {
		t.Fatal("create streams")
	}
	check(sysConnect, 4, 16, 10, enoent)
	check(sysBind, 3, 0, 110, 0)
	check(sysBind, 4, 16, 10, eaddrinuse)
	check(sysConnect, 4, 16, 10, econnrefused)
	if task.stat(18, 64) != 0 || binary.LittleEndian.Uint32(mem[88:])&0170000 != 0140000 || task.open(18, 0, 0) != -6 {
		t.Fatal("socket node type or open")
	}
	if task.chmod(18, 0777) != 0 {
		t.Fatal("socket permissions")
	}
	check(sysListen, 3, 1, 0, 0)
	check(sysAccept, 3, 0, 0, eagain)
	check(sysConnect, 4, 16, 9, 0)
	if task.fds[3].stream.events(in) != in || task.pending != 1 || len(task.ports) != 0 {
		t.Fatal("pending connection or TCP port allocation")
	}
	if task.unlink(18) != 0 || task.socket(afUnix, sockStream, 0) != 5 {
		t.Fatal("remove listener path")
	}
	check(sysConnect, 5, 16, 10, enoent)
	check(sysBind, 5, 16, 10, 0)
	mem[32] = 16
	check(sysAccept, 3, 40, 32, 6)
	if mem[32] != 2 || mem[40] != afUnix || task.pending != 0 {
		t.Fatal("expected an unnamed client")
	}
	mem[32] = 16
	check(sysGetpeername, 4, 40, 32, 0)
	if mem[32] != 12 || string(mem[40:52]) != string(mem[:12]) {
		t.Fatalf("server address %q", mem[40:52])
	}
	task.close(3)
	if n, err := task.write(4, 2, 9); n != 9 || err != nil {
		t.Fatalf("write: %d %v", n, err)
	}
	if n, err := task.read(6, 72, 9); n != 9 || err != nil || string(mem[72:81]) != "/alias/db" {
		t.Fatalf("read: %d %v", n, err)
	}
	task.close(5)
	task.close(6)
	if n, err := task.read(4, 0, 1); n != 0 || err != nil {
		t.Fatalf("peer EOF: %d %v", n, err)
	}
	if task.socket(afUnix, sockStream, 0) != 3 {
		t.Fatal("new socket")
	}
	check(sysConnect, 3, 16, 10, econnrefused)
	check(sysBind, 3, 16, 10, eaddrinuse)
}
