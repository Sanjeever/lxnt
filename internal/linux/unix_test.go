package linux

import (
	"encoding/binary"
	"io"
	"slices"
	"testing"
)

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
