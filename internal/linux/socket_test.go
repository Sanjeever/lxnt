package linux

import (
	"encoding/binary"
	"io"
	"testing"
)

func TestStreamOptions(t *testing.T) {
	mem := make(data, 64)
	task := NewTask(mem, io.Discard, io.Discard)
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
		if got := task.socketInfo(call{tc.num, tc.args}); got != tc.want {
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
		if task.socketInfo(call{tc.num, args}) != 0 || mem[8] != tc.value || mem[9] != 255 || binary.LittleEndian.Uint32(mem[32:]) != uint32(tc.size) {
			t.Fatalf("short result %+v: %x", tc, mem)
		}
	}
}
