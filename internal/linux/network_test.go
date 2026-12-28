package linux

import (
	"encoding/binary"
	"errors"
	"io"
	"testing"

	"github.com/Sanjeever/lxnt/internal/cpu"
)

func TestPrivateNetwork(t *testing.T) {
	n := new(Network)
	server, client := n.Attach(), n.Attach()
	l, err := server.listen(80, 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	other := new(Network).Attach()
	if other.connect(server.ip, 80, 2000, nil) != nil || client.connect(server.ip, 81, 2000, nil) != nil {
		t.Fatal("connected outside the selected network or port")
	}
	c := client.connect(server.ip, 80, 2000, nil)
	if c == nil || client.connect(server.ip, 80, 2001, nil) != nil || !l.Ready() {
		t.Fatal("listener backlog")
	}
	peer, port, err := l.Accept()
	if err != nil || port != 2000 || l.Ready() || n.pending != 0 {
		t.Fatalf("accept: %d %v", port, err)
	}
	defer peer.Close()
	defer c.Close()
	if _, err := c.Write([]byte("test")); err != nil || c.CloseWrite() != nil {
		t.Fatal("send request")
	}
	if got, err := io.ReadAll(peer); err != nil || string(got) != "test" {
		t.Fatalf("request %q %v", got, err)
	}
	if _, err := peer.Write([]byte("ok")); err != nil || peer.CloseWrite() != nil {
		t.Fatal("send response")
	}
	if got, err := io.ReadAll(c); err != nil || string(got) != "ok" {
		t.Fatalf("response %q %v", got, err)
	}
	pending := client.connect(server.ip, 80, 2002, nil)
	if pending == nil || l.Close() != nil || !pending.Ready() || n.pending != 0 || client.connect(server.ip, 80, 2003, nil) != nil {
		t.Fatal("listener cleanup")
	}
	if _, err := pending.Write([]byte("x")); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatal("wrote to closed listener")
	}
}

func TestPrivateAcceptWait(t *testing.T) {
	n := new(Network)
	server, client := n.Attach(), n.Attach()
	mem := make(data, 64)
	mem[0], mem[16] = afInet, 16
	binary.BigEndian.PutUint16(mem[2:], 8080)
	parent := NewTask(mem, io.Discard, io.Discard)
	parent.Ingress = server.Ingress()
	defer parent.CloseDescriptors()
	if parent.socket(afInet, sockStream, 0) != 3 || parent.bind(parent.fds[3].stream, 0, 16) != 0 {
		t.Fatal("bind private listener")
	}
	if got, err := parent.handleSocket(call{sysListen, [6]uint64{3, 8}}); got != 0 || err != nil {
		t.Fatalf("listen: %d %v", got, err)
	}
	var child *Task
	parent.RunChild = func(c *Task) (uint8, error) {
		child = c
		child.Memory = make(data, 64)
		return 0, ErrChildRunning
	}
	if pid, err := parent.fork(); err != nil || pid != 2 {
		t.Fatalf("fork: %d %v", pid, err)
	}
	defer child.CloseDescriptors()
	// 两个进程共享监听器，每次只能唤醒取得连接的一方。
	a := cpu.Registers{cpu.RAX: sysAccept4, cpu.RDI: 3, cpu.RSI: 24, cpu.RDX: 16, cpu.R10: sockCloexec | sockNonblock}
	b := cpu.Registers{cpu.RAX: sysAccept, cpu.RDI: 3}
	for task, regs := range map[*Task]*cpu.Registers{parent: &a, child: &b} {
		if _, _, err := task.Handle(regs); err != nil {
			t.Fatal(err)
		}
		if tid, until, err := task.PollThread(); err != nil || tid != 0 || !until.IsZero() {
			t.Fatalf("accept did not wait: %d %v %v rax=%d", tid, until, err, int64(regs[cpu.RAX]))
		}
	}
	connect := func(port uint16) {
		t.Helper()
		c := client.connect(server.ip, 8080, port, nil)
		if c == nil {
			t.Fatal("connect")
		}
		t.Cleanup(func() { c.Close() })
		select {
		case <-parent.Ingress.Notify:
		default:
			t.Fatal("missing scheduler notification")
		}
	}
	connect(3010)
	if tid, _, err := child.PollThread(); err != nil || tid != 2 || b[cpu.RAX] != 4 || child.fcntl(4, 3, 0) != 2 {
		t.Fatalf("accept wake: %d %v %d", tid, err, b[cpu.RAX])
	}
	if tid, _, err := parent.PollThread(); err != nil || tid != 0 {
		t.Fatalf("other waiter resumed early: %d %v", tid, err)
	}
	connect(3020)
	if tid, _, err := parent.PollThread(); err != nil || tid != 1 || a[cpu.RAX] != 4 ||
		parent.fcntl(4, 3, 0) != 2|sockNonblock || parent.fcntl(4, 1, 0) != 1 ||
		binary.BigEndian.Uint16(mem[26:]) != 3020 || binary.BigEndian.Uint32(mem[28:]) != client.ip || n.pending != 0 {
		t.Fatalf("accept4 wake: %d %v %d %x", tid, err, a[cpu.RAX], mem[24:40])
	}
}

func TestPrivatePollAndReadv(t *testing.T) {
	n := new(Network)
	server, client := n.Attach(), n.Attach()
	l, err := server.listen(80, 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	mem := make(data, 128)
	task := NewTask(mem, io.Discard, io.Discard)
	task.Ingress = client.Ingress()
	defer task.CloseDescriptors()
	if task.socket(afInet, sockStream, 0) != 3 {
		t.Fatal("socket")
	}
	mem[0] = afInet
	binary.BigEndian.PutUint16(mem[2:], 80)
	binary.BigEndian.PutUint32(mem[4:], 0x08080808)
	f := task.fds[3].openFile
	if task.connect(f, 0, 16) != eaddrnotavail {
		t.Fatal("accepted external address")
	}
	binary.BigEndian.PutUint32(mem[4:], server.ip)
	if task.connect(f, 0, 16) != 0 {
		t.Fatal("private connect")
	}
	peer, _, err := l.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()
	mem[16], mem[20] = 3, 1
	r := cpu.Registers{cpu.RAX: sysPoll, cpu.RDI: 16, cpu.RSI: 1, cpu.RDX: 1000}
	if _, _, err := task.Handle(&r); err != nil || task.pollWait == nil {
		t.Fatal("poll did not wait")
	}
	if _, err := peer.Write([]byte("response")); err != nil {
		t.Fatal(err)
	}
	if id, err := task.NextThread(); err != nil || id != 1 || r[cpu.RAX] != 1 || mem[22] != 1 {
		t.Fatal("poll wake")
	}
	mem[32], mem[40], mem[48], mem[56] = 72, 2, 96, 8
	if got, err := task.readv(3, 32, 2); err != nil || got != 8 || string(mem[72:74]) != "re" || string(mem[96:102]) != "sponse" {
		t.Fatalf("readv: %d %v", got, err)
	}
	if _, err := peer.Write(make([]byte, pipeCapacity+1)); err == nil {
		t.Fatal("unbounded private stream")
	}
}

func TestPrivateSocketError(t *testing.T) {
	t.Run("getsockopt", func(t *testing.T) { checkPrivateReset(t, false) })
	t.Run("read", func(t *testing.T) { checkPrivateReset(t, true) })
}

func checkPrivateReset(t *testing.T, read bool) {
	n := new(Network)
	server := n.Attach()
	l, err := server.listen(5432, 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	mem := make(data, 32)
	task := NewTask(mem, io.Discard, io.Discard)
	task.Ingress = n.Attach().Ingress()
	defer task.CloseDescriptors()
	mem[0] = afInet
	binary.BigEndian.PutUint16(mem[2:], 5432)
	binary.BigEndian.PutUint32(mem[4:], server.ip)
	if task.socket(afInet, sockStream|sockNonblock, 0) != 3 || task.connect(task.fds[3].openFile, 0, 16) != 0 {
		t.Fatal("connect")
	}
	check := func(want uint32) {
		t.Helper()
		mem[16], mem[20] = 255, 4
		got, err := task.handleSocket(call{sysGetsockopt, [6]uint64{3, solSocket, soError, 16, 20}})
		if err != nil || got != 0 || binary.LittleEndian.Uint32(mem[16:]) != want || mem[20] != 4 {
			t.Fatalf("SO_ERROR: %d %v, %x want %d", got, err, mem[16:20], want)
		}
	}
	check(0)
	peer, _, err := l.Accept()
	if err != nil {
		t.Fatal(err)
	}
	send := [6]uint64{3, 0, 8, 0x4000}
	if n, err := task.sendto(3, send); n != 8 || err != nil {
		t.Fatalf("MSG_NOSIGNAL: %d %v", n, err)
	}
	var first [1]byte
	if _, err := io.ReadFull(peer, first[:]); err != nil || first[0] != afInet || peer.Close() != nil {
		t.Fatal("close peer with unread data")
	}
	if task.fds[3].stream.events(0)&pollErr == 0 {
		t.Fatal("missing reset")
	}
	if read {
		if n, err := task.read(3, 24, 1); n != econnreset || err != nil {
			t.Fatalf("read reset: %d %v", n, err)
		}
	} else {
		check(104)
	}
	check(0)
	if task.fds[3].stream.events(0)&pollErr != 0 {
		t.Fatal("reset still pending")
	}
	if n, err := task.sendto(3, send); n != epipe || err != nil || task.inbox != nil {
		t.Fatalf("send after close: %d %v", n, err)
	}
}

func TestPrivateHosts(t *testing.T) {
	image := []File{{Name: "etc", Directory: true}, {Name: "etc/hosts", Data: []byte("old")}}
	files, err := MountHosts(image, "10.0.0.1 web\n")
	if err != nil || string(files[1].Data) != "10.0.0.1 web\n" || files[1].Mode != 0444 || string(image[1].Data) != "old" {
		t.Fatal("private hosts snapshot")
	}
	image[1].Link = "/tmp/other"
	if _, err := MountHosts(image, ""); err == nil {
		t.Fatal("replaced symlink")
	}
}
