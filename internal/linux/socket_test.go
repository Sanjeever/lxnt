package linux

import (
	"encoding/binary"
	"io"
	"testing"
)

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
		task.socket(1, sockStream, 0) != enosys || task.socket(afInet, 2, 0) != enosys {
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
