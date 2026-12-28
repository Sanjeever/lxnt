package linux

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"testing"
)

type fileClient struct {
	Client
	output bytes.Buffer
}

func TestTCPOptionsBeforeConnect(t *testing.T) {
	t.Run("no-delay", func(t *testing.T) { checkTCPOption(t, 6, 1) })
	t.Run("keep-alive", func(t *testing.T) { checkTCPOption(t, 1, 9) })
}

func checkTCPOption(t *testing.T, level, option uint64) {
	mem := make(data, 32)
	task := NewTask(mem, io.Discard, io.Discard)
	defer task.CloseDescriptors()
	if task.socket(afInet, sockStream|sockNonblock, 0) != 3 || task.dup2(3, 4) != 4 || task.socket(afUnix, sockStream, 0) != 5 {
		t.Fatal("open streams")
	}
	check := func(nr int32, fd, addr, size uint64, want int64) {
		t.Helper()
		got, err := task.handleSocket(call{nr, [6]uint64{fd, level, option, addr, size}})
		if err != nil || got != want {
			t.Fatalf("syscall %d on %d: %d %v, want %d", nr, fd, got, err, want)
		}
	}
	mem[8] = 4
	check(sysGetsockopt, 3, 0, 8, 0)
	if binary.LittleEndian.Uint32(mem) != 0 {
		t.Fatal("enabled by default")
	}
	mem[0] = 2
	check(sysSetsockopt, 3, 0, 4, 0)
	check(sysSetsockopt, 3, 0, 3, einval)
	check(sysSetsockopt, 3, 30, 4, efault)
	check(sysSetsockopt, 5, 0, 4, enosys)
	check(sysGetsockopt, 4, 0, 8, 0)
	if binary.LittleEndian.Uint32(mem) != 1 {
		t.Fatal("duplicate did not see option")
	}
	n := new(Network)
	server := n.Attach()
	task.Ingress = n.Attach().Ingress()
	listener, err := server.listen(5432, 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	mem[16] = afInet
	binary.BigEndian.PutUint16(mem[18:], 5432)
	binary.BigEndian.PutUint32(mem[20:], server.ip)
	if task.connect(task.fds[3].openFile, 16, 16) != 0 {
		t.Fatal("connect")
	}
	mem[0] = 0
	check(sysGetsockopt, 3, 0, 8, 0)
	if binary.LittleEndian.Uint32(mem) != 1 {
		t.Fatal("connect lost option")
	}
	mem[0] = 0
	check(sysSetsockopt, 4, 0, 4, 0)
	check(sysGetsockopt, 3, 0, 8, 0)
	if binary.LittleEndian.Uint32(mem) != 0 {
		t.Fatal("option still enabled")
	}
}

func (c *fileClient) Write(b []byte) (int, error) {
	return c.output.Write(b[:min(len(b), 2)])
}

func TestSendfileToPublishedSocket(t *testing.T) {
	mem := make(data, 32)
	copy(mem, "page\x00")
	task := NewTask(mem, io.Discard, io.Discard)
	task.LoadFiles([]File{{Name: "page", Data: []byte("abcd")}})
	if task.open(0, 0, 0) != 3 || task.socket(afInet, sockStream, 0) != 4 {
		t.Fatal("setup")
	}
	client := new(fileClient)
	task.fds[4].stream.host = client
	binary.LittleEndian.PutUint64(mem[8:], 1)
	if n, err := task.sendfile(4, 3, 8, 4); n != 2 || err != nil || client.output.String() != "bc" ||
		binary.LittleEndian.Uint64(mem[8:]) != 3 || task.fds[3].cursor != 0 {
		t.Fatalf("explicit offset: %d, %q, %v", n, client.output.String(), err)
	}
	if n, err := task.sendfile(4, 3, 0, 4); n != 2 || err != nil || client.output.String() != "bcab" ||
		task.fds[3].cursor != 2 {
		t.Fatalf("implicit offset: %d, %q, %v", n, client.output.String(), err)
	}
	binary.LittleEndian.PutUint64(mem[8:], ^uint64(0))
	for offset, want := range map[uint64]int64{8: einval, 25: efault} {
		if n, err := task.sendfile(4, 3, offset, 4); n != want || err != nil || client.output.String() != "bcab" {
			t.Fatalf("bad offset: %d %v", n, err)
		}
	}
}

func TestForwardMappedWildcard(t *testing.T) {
	mem := make(data, 128)
	n := new(Network)
	server, client := n.Attach(), n.Attach()
	task := NewTask(mem, io.Discard, io.Discard)
	task.Ingress = server.Ingress()
	task.Ingress.GuestPort = 8383
	defer task.CloseDescriptors()
	if task.socket(afInet6, sockStream, 0) != eafnosupport {
		t.Fatal("no host forward")
	}
	other := new(Network)
	front := other.Attach()
	forward, err := front.listen(8383, 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer forward.Close()
	task.Ingress.Forward = forward
	if task.socket(afInet6, 2|sockCloexec, 0) != 3 || task.fcntl(3, 1, 0) != 1 {
		t.Fatal("create IPv6 datagram descriptor")
	}
	check := func(nr int32, args [6]uint64, want int64) {
		t.Helper()
		if got, err := task.handleSocket(call{nr, args}); err != nil || got != want {
			t.Fatalf("socket call %d %v: %d %v, want %d", nr, args, got, err, want)
		}
	}
	mem[32] = 28
	check(sysGetsockname, [6]uint64{3, 40, 32}, 0)
	if mem[40] != afInet6 || mem[32] != 28 {
		t.Fatal("unbound datagram address")
	}
	check(sysConnect, [6]uint64{3, 0, 28}, enosys)
	if n, err := task.write(3, 0, 1); n != enosys || err != nil {
		t.Fatal("unexpected datagram transfer")
	}
	if task.close(3) != 0 || task.socket(afInet6, sockStream|sockNonblock, ipprotoTCP) != 3 {
		t.Fatal("create listener")
	}
	mem[0] = afInet6
	binary.BigEndian.PutUint16(mem[2:], 8384)
	check(sysBind, [6]uint64{3, 0, 28}, eaddrnotavail)
	binary.BigEndian.PutUint16(mem[2:], 8383)
	mem[23] = 1
	check(sysBind, [6]uint64{3, 0, 28}, eaddrnotavail)
	mem[23] = 0
	check(sysBind, [6]uint64{3, 0, 8}, einval)
	check(sysBind, [6]uint64{3, 110, 28}, efault)
	check(sysBind, [6]uint64{3, 0, 28}, 0)
	check(sysGetsockname, [6]uint64{3, 40, 32}, 0)
	if !bytes.Equal(mem[40:68], mem[:28]) {
		t.Fatalf("wildcard name: %x", mem[40:68])
	}
	check(sysListen, [6]uint64{3, 8}, 0)
	mem[104], mem[108] = 1, 4
	check(sysSetsockopt, [6]uint64{3, 6, 1, 104, 4}, 0)
	check(sysSetsockopt, [6]uint64{3, 1, 9, 104, 4}, 0)
	conn := client.connect(server.ip, 8383, 4356, nil)
	if conn == nil {
		t.Fatal("private connection failed")
	}
	defer conn.Close()
	check(sysAccept, [6]uint64{3, 40, 32}, 4)
	check(sysGetsockopt, [6]uint64{4, 6, 1, 112, 108}, 0)
	check(sysGetsockopt, [6]uint64{4, 1, 9, 116, 108}, 0)
	if mem[112] != 1 || mem[116] != 1 {
		t.Fatal("accepted stream lost listener options")
	}
	if mem[32] != 28 || mem[40] != afInet6 || binary.BigEndian.Uint16(mem[42:]) != 4356 ||
		binary.BigEndian.Uint16(mem[58:]) != 0xffff || binary.BigEndian.Uint32(mem[60:]) != client.ip {
		t.Fatalf("mapped peer: %x", mem[40:68])
	}
	check(sysGetpeername, [6]uint64{4, 72, 32}, 0)
	if !bytes.Equal(mem[40:68], mem[72:100]) {
		t.Fatal("accepted peer changed")
	}
	check(sysGetsockname, [6]uint64{4, 72, 32}, 0)
	if binary.BigEndian.Uint32(mem[92:]) != server.ip {
		t.Fatal("wrong local address")
	}
	incoming := other.Attach().connect(front.ip, 8383, 6543, nil)
	if incoming == nil {
		t.Fatal("queue forwarded connection")
	}
	defer incoming.Close()
	check(sysAccept, [6]uint64{3, 40, 32}, 5)
	if binary.BigEndian.Uint16(mem[42:]) != 6543 || binary.BigEndian.Uint16(mem[58:]) != 0xffff {
		t.Fatal("missing mapped forward")
	}
	if _, err := incoming.Write([]byte("GET")); err != nil {
		t.Fatal(err)
	}
	if n, err := task.read(5, 80, 3); err != nil || n != 3 || string(mem[80:83]) != "GET" {
		t.Fatalf("forwarded request: %d %v", n, err)
	}
}

func TestPublishedWildcard(t *testing.T) {
	mem := make(data, 64)
	mem[0], mem[32] = afInet, 16
	task := NewTask(mem, io.Discard, io.Discard)
	task.Ingress = &Ingress{GuestPort: 6379}
	if task.socket(afInet, sockStream, 0) != 3 || task.socket(afInet, sockStream, 0) != 4 {
		t.Fatal("socket")
	}
	s := task.fds[3].stream
	binary.BigEndian.PutUint16(mem[2:], 1234)
	if task.bind(s, 0, 16) != eaddrnotavail {
		t.Fatal("wildcard on unpublished port")
	}
	binary.BigEndian.PutUint16(mem[2:], 6379)
	if task.bind(s, 0, 16) != 0 || task.socketCall(call{sysGetsockname, [6]uint64{3, 40, 32}}) != 0 ||
		string(mem[40:56]) != string(mem[:16]) {
		t.Fatalf("published wildcard: %x", mem[40:56])
	}
	if task.connect(task.fds[4].openFile, 0, 16) != eaddrnotavail {
		t.Fatal("wildcard destination")
	}
	binary.BigEndian.PutUint32(mem[4:], loopback)
	if task.bind(task.fds[4].stream, 0, 16) != eaddrinuse {
		t.Fatal("loopback did not conflict with wildcard")
	}
}

func TestPublishRequiresMatchingPort(t *testing.T) {
	mem := make(data, 16)
	mem[0] = afInet
	binary.BigEndian.PutUint16(mem[2:], 16379)
	binary.BigEndian.PutUint32(mem[4:], loopback)
	for _, port := range []uint16{0, 6379, 16379} {
		task := NewTask(mem, io.Discard, io.Discard)
		called := false
		if port != 0 {
			task.Ingress = &Ingress{GuestPort: port, Listen: func() (Listener, error) {
				called = true
				return nil, io.ErrClosedPipe
			}}
		}
		if task.socket(afInet, sockStream, 0) != 3 || task.bind(task.fds[3].stream, 0, 16) != 0 {
			t.Fatal("setup")
		}
		result, err := task.handleSocket(call{sysListen, [6]uint64{3, 1}})
		if port == 16379 {
			if !called || !errors.Is(err, io.ErrClosedPipe) {
				t.Fatalf("missing listener failure: %v", err)
			}
		} else if called || result != 0 || err != nil {
			t.Fatalf("mapping %d unexpectedly used: %d %v", port, result, err)
		}
		task.CloseDescriptors()
		if len(task.ports) != 0 {
			t.Fatal("bound port leaked")
		}
	}
}
