package linux

import (
	"encoding/binary"
	"io"
	"testing"

	"github.com/Sanjeever/lxnt/internal/cpu"
)

func TestSendtoConnectedStream(t *testing.T) {
	task := NewTask(data("hello"), io.Discard, io.Discard)
	if task.socket(afInet, sockStream, 0) != 3 {
		t.Fatal("socket")
	}
	client := new(fileClient)
	task.fds[3].stream.host = client
	for _, tc := range []struct {
		addr, flags, dest uint64
		want              int64
	}{{4, 0, 0, efault}, {0, 0, 1, enosys}, {0, 1, 0, enosys}, {1, 0, 0, 2}} {
		r := cpu.Registers{cpu.RAX: 44, cpu.RDI: 3, cpu.RSI: tc.addr, cpu.RDX: 4, cpu.R10: tc.flags, cpu.R8: tc.dest}
		if _, _, err := task.Handle(&r); err != nil || int64(r[cpu.RAX]) != tc.want {
			t.Fatalf("sendto %+v: %d %v", tc, int64(r[cpu.RAX]), err)
		}
	}
	if client.output.String() != "el" {
		t.Fatalf("sent %q", client.output.String())
	}
}

func TestUnixSendto(t *testing.T) {
	mem := make(data, 32)
	task := NewTask(mem, io.Discard, io.Discard)
	if task.socketpair(afUnix, sockStream|sockNonblock, 0, 0) != 0 {
		t.Fatal("socketpair")
	}
	send := func(fd, addr, flags, dest uint64, want int64) {
		t.Helper()
		r := cpu.Registers{cpu.RAX: 44, cpu.RDI: fd, cpu.RSI: addr, cpu.RDX: 4, cpu.R10: flags, cpu.R8: dest, cpu.R9: 0}
		if _, exit, err := task.Handle(&r); err != nil || exit || int64(r[cpu.RAX]) != want {
			t.Fatalf("sendto fd=%d flags=%#x: %d %v, want %d", fd, flags, int64(r[cpu.RAX]), err, want)
		}
	}
	send(5, 0, 0, 0, ebadf)
	send(1, 0, 0, 0, enotsock)
	send(3, 0, 1, 0, enosys)
	send(3, 0, 0, 8, enosys)
	send(3, 32, 0, 0, efault)
	copy(mem[8:], "testdata")
	send(3, 8, 0x4000, 0, 4)
	send(3, 12, 0, 0, 4)
	if n, err := task.read(4, 16, 8); n != 8 || err != nil || string(mem[16:24]) != "testdata" {
		t.Fatalf("read: %d %v %q", n, err, mem[16:24])
	}
	task.close(4)
	send(3, 8, 0x4000, 0, epipe)
	if task.inbox != nil {
		t.Fatal("MSG_NOSIGNAL queued a signal")
	}
}

func TestUnixSendDontWait(t *testing.T) {
	mem := make(data, pipeCapacity+1)
	task := NewTask(mem, io.Discard, io.Discard)
	if task.socketpair(afUnix, sockStream, 0, 0) != 0 || task.dup2(3, 5) != 5 {
		t.Fatal("socketpair")
	}
	send := func(size, flags uint64, want int64) {
		t.Helper()
		r := cpu.Registers{cpu.RAX: sysSendto, cpu.RDI: 3, cpu.RDX: size, cpu.R10: flags}
		if _, _, err := task.Handle(&r); err != nil || int64(r[cpu.RAX]) != want || task.fcntl(5, 3, 0) != 2 {
			t.Fatalf("send %d flags=%#x: %d %v", size, flags, int64(r[cpu.RAX]), err)
		}
	}
	send(78, 0x40, 78)
	send(pipeCapacity, 0x4040, pipeCapacity-78)
	send(1, 0x40, eagain)
	send(0, 0x40, 0)
	if task.close(4) != 0 {
		t.Fatal("close")
	}
	send(1, 0x4040, epipe)
}

func TestUnixReceiveDontWait(t *testing.T) {
	parent, child, mem := unixReadPair(t, 0)
	receive := func(count, addr uint64, want int64) {
		t.Helper()
		r := cpu.Registers{cpu.RAX: sysRecvfrom, cpu.RDI: 3, cpu.RSI: addr, cpu.RDX: count, cpu.R10: 0x40}
		if _, _, err := child.Handle(&r); err != nil || int64(r[cpu.RAX]) != want || child.pipeRead != nil || parent.fcntl(3, 3, 0) != 2 {
			t.Fatalf("recvfrom: %d %v, want %d", int64(r[cpu.RAX]), err, want)
		}
	}
	receive(4, 0, eagain)
	receive(0, 0, 0)
	if n, err := parent.write(4, 8, 4); n != 4 || err != nil {
		t.Fatal("write")
	}
	receive(4, 64, efault)
	receive(4, 0, 4)
	if string(mem[:4]) != "ping" || parent.close(4) != 0 {
		t.Fatal("payload or close")
	}
	receive(4, 0, 0)
}

func TestStreamRecvfrom(t *testing.T) {
	mem := make(data, 32)
	task := NewTask(mem, io.Discard, io.Discard)
	if task.socketpair(afUnix, sockStream|sockNonblock, 0, 0) != 0 {
		t.Fatal("socketpair")
	}
	if n, err := task.write(4, 0, 1); n != 1 || err != nil {
		t.Fatal("write")
	}
	for _, tc := range []struct {
		fd, addr, flags, src uint64
		want                 int64
	}{
		{5, 8, 0, 0, ebadf}, {1, 8, 0, 0, enotsock}, {3, 8, 2, 0, enosys},
		{3, 8, 0, 16, enosys}, {3, 32, 0, 0, efault}, {3, 8, 0, 0, 1}, {3, 8, 0, 0, eagain},
	} {
		r := cpu.Registers{cpu.RAX: 45, cpu.RDI: tc.fd, cpu.RSI: tc.addr, cpu.RDX: 8, cpu.R10: tc.flags, cpu.R8: tc.src}
		if _, exit, err := task.Handle(&r); err != nil || exit || int64(r[cpu.RAX]) != tc.want {
			t.Fatalf("recvfrom %+v: %d %v", tc, int64(r[cpu.RAX]), err)
		}
	}
	if mem[8] != 3 {
		t.Fatal("lost payload")
	}
}

func TestPairAsyncInput(t *testing.T) {
	mem := make(data, 64)
	task := NewTask(mem, io.Discard, io.Discard)
	if task.socketpair(afUnix, sockStream|sockNonblock, 0, 0) != 0 || task.dup2(3, 5) != 5 {
		t.Fatal("socketpair")
	}
	mem[8] = 1
	if task.ioctl(5, 0x5452, 8) != 0 || task.fcntl(3, 3, 0) != 2|0x800|0x2000 ||
		task.fcntl(3, 8, 1) != 0 || task.fcntl(5, 9, 0) != 1 {
		t.Fatal("FIOASYNC or F_SETOWN")
	}
	task.blocked = 1 << 28
	if n, err := task.write(4, 8, 1); n != 1 || err != nil {
		t.Fatalf("write: %d %v", n, err)
	}
	r := cpu.Registers{cpu.RAX: 127, cpu.RDI: 16, cpu.RSI: 8}
	if _, exit, err := task.Handle(&r); err != nil || exit || r[cpu.RAX] != 0 || binary.LittleEndian.Uint64(mem[16:]) != 1<<28 {
		t.Fatalf("missing pending SIGIO: %x %v", mem[16:24], err)
	}
	task.blocked = 0
	if _, err := task.NextThread(); err == nil {
		t.Fatal("silently dropped unblocked SIGIO")
	}
	task.actions[sigIO-1].handler = 1
	if _, err := task.NextThread(); err != nil || task.inbox.pending != 0 {
		t.Fatal("ignored SIGIO still pending")
	}
	clear(mem[8:12])
	if task.ioctl(3, 0x5452, 8) != 0 || task.fcntl(5, 3, 0) != 2|0x800 || task.fcntl(3, 8, 0) != 0 || task.fcntl(5, 9, 0) != 0 {
		t.Fatal("disable asynchronous input")
	}
}

func TestLocalSocketPair(t *testing.T) {
	mem := make(data, 32)
	task := NewTask(mem, io.Discard, io.Discard)
	pair := func(at uint64, want int64) {
		t.Helper()
		r := cpu.Registers{cpu.RAX: 53, cpu.RDI: 1, cpu.RSI: sockStream | sockNonblock | sockCloexec, cpu.R10: at}
		if _, exit, err := task.Handle(&r); err != nil || exit || int64(r[cpu.RAX]) != want {
			t.Fatalf("socketpair: %d %v", int64(r[cpu.RAX]), err)
		}
	}
	task.nofile.soft = 4
	pair(0, emfile)
	task.nofile.soft = 5
	pair(25, efault)
	pair(0, 0)
	if binary.LittleEndian.Uint32(mem) != 3 || binary.LittleEndian.Uint32(mem[4:]) != 4 ||
		task.fcntl(3, 1, 0) != 1 || task.fcntl(4, 3, 0) != 2|nonblockFlag {
		t.Fatal("pair allocation or flags")
	}
	for _, fd := range []uint32{3, 4} {
		if n, err := task.read(fd, 16, 1); n != eagain || err != nil {
			t.Fatalf("empty pair: %d %v", n, err)
		}
		mem[8] = byte(fd)
		if n, err := task.write(fd, 8, 1); n != 1 || err != nil {
			t.Fatalf("send: %d %v", n, err)
		}
		if n, err := task.read(7-fd, 16, 1); n != 1 || err != nil || mem[16] != byte(fd) {
			t.Fatalf("receive: %d %v", n, err)
		}
	}
	task.close(3)
	if n, err := task.read(4, 16, 1); n != 0 || err != nil {
		t.Fatalf("peer EOF: %d %v", n, err)
	}
}

func TestLoopbackBind(t *testing.T) {
	mem := make(data, 64)
	task := NewTask(mem, io.Discard, io.Discard)
	mem[0] = afInet
	binary.BigEndian.PutUint16(mem[2:], 16379)
	binary.BigEndian.PutUint32(mem[4:], loopback)
	for range 2 {
		if task.socket(afInet, sockStream, ipprotoTCP) < 0 {
			t.Fatal("socket")
		}
	}
	a, b := task.fds[3].stream, task.fds[4].stream
	if task.bind(a, 0, 15) != einval || task.bind(a, 49, 16) != efault || task.bind(a, 0, 16) != 0 ||
		task.bind(a, 0, 16) != einval || task.bind(b, 0, 16) != eaddrinuse {
		t.Fatal("bind validation")
	}
	mem[32] = 16
	if task.socketCall(call{sysGetsockname, [6]uint64{3, 40, 32}}) != 0 || string(mem[40:56]) != string(mem[:16]) {
		t.Fatalf("address: %x", mem[40:56])
	}
	task.RunChild = func(child *Task) (uint8, error) {
		child.Memory = mem
		if child.close(3) != 0 || child.bind(b, 0, 16) != eaddrinuse {
			t.Fatal("child released parent's port")
		}
		return 0, nil
	}
	if _, err := task.fork(); err != nil || task.close(3) != 0 || task.bind(b, 0, 16) != 0 || task.close(4) != 0 || len(task.ports) != 0 {
		t.Fatal("last close did not release port")
	}
}

func TestBindAddressScope(t *testing.T) {
	mem := make(data, 16)
	task := NewTask(mem, io.Discard, io.Discard)
	if task.socket(afInet, sockStream, 0) != 3 || task.socket(afInet, sockStream, 0) != 4 {
		t.Fatal("setup")
	}
	a, b := task.fds[3].stream, task.fds[4].stream
	mem[0] = afInet
	binary.BigEndian.PutUint16(mem[2:], 16379)
	for _, ip := range []uint32{0, 0x7f000002, 0xc0000201} {
		binary.BigEndian.PutUint32(mem[4:], ip)
		if task.bind(a, 0, 16) != eaddrnotavail || len(task.ports) != 0 {
			t.Fatalf("accepted address %x", ip)
		}
	}
	binary.BigEndian.PutUint32(mem[4:], loopback)
	a.reuseAddr, b.reuseAddr = true, true
	if task.bind(a, 0, 16) != 0 || task.bind(b, 0, 16) != 0 || task.close(3) != 0 || len(task.ports[16379]) != 1 {
		t.Fatal("shared binding")
	}
}

func TestStreamOptions(t *testing.T) {
	mem := make(data, 64)
	task := NewTask(mem, io.Discard, io.Discard)
	if task.socket(10, sockStream, ipprotoTCP) != eafnosupport {
		t.Fatal("IPv6 should report an unavailable address family")
	}
	if task.socket(afInet, sockStream, 0) != 3 || task.socket(afInet, 0x101, 0) != einval ||
		task.socket(afUnix, sockStream, ipprotoTCP) != enosys || task.socket(afInet, 2, 0) != enosys {
		t.Fatal("socket arguments")
	}
	for _, tc := range []struct {
		num  int32
		args [6]uint64
		want int64
	}{
		{sysGetsockname, [6]uint64{4, 8, 32}, ebadf},
		{sysGetsockname, [6]uint64{1, 8, 32}, enotsock},
		{sysGetsockname, [6]uint64{3, 8, 61}, efault},
		{sysGetpeername, [6]uint64{3, 8, 32}, enotconn},
		{sysSetsockopt, [6]uint64{3, 1, 2, 8, 3}, einval},
		{sysSetsockopt, [6]uint64{3, 1, 2, 61, 4}, efault},
		{sysGetsockopt, [6]uint64{3, 1, 44, 8, 32}, enosys},
	} {
		if got := task.socketCall(call{tc.num, tc.args}); got != tc.want {
			t.Errorf("%+v: %d", tc, got)
		}
	}
	for _, tc := range []struct {
		num                 int32
		option, value, size byte
	}{
		{sysGetsockname, 0, afInet, 16},
		{sysGetsockopt, soDomain, afInet, 1},
		{sysGetsockopt, soType, sockStream, 1},
		{sysGetsockopt, soProtocol, ipprotoTCP, 1},
		{sysGetsockopt, soReuseAddr, 0, 1},
	} {
		mem[8], mem[9], mem[32] = 255, 255, 1
		args := [6]uint64{3, 1, uint64(tc.option), 8, 32}
		if tc.num == sysGetsockname {
			args = [6]uint64{3, 8, 32}
		}
		if task.socketCall(call{tc.num, args}) != 0 || mem[8] != tc.value || mem[9] != 255 || binary.LittleEndian.Uint32(mem[32:]) != uint32(tc.size) {
			t.Fatalf("short result %+v: %x", tc, mem)
		}
	}
}
