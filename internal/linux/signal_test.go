package linux

import (
	"encoding/binary"
	"io"
	"testing"
)

func TestSignalMask(t *testing.T) {
	mem := make(data, 32)
	task := NewTask(mem, io.Discard, io.Discard)
	binary.LittleEndian.PutUint64(mem[8:], ^uint64(0))
	binary.LittleEndian.PutUint64(mem[16:], 3)
	const allowed = ^uint64(0x40100)
	for _, tc := range []struct {
		how            uint32
		set, old, size uint64
		result         int64
		want           uint64
	}{
		{0, 8, 0, 8, 0, allowed},
		{1, 16, 24, 8, 0, allowed &^ 3},
		{3, 16, 0, 8, -22, allowed &^ 3},
		{2, 32, 0, 8, -14, allowed &^ 3},
		{2, 16, 32, 8, -14, 3},
		{2, 8, 0, 16, -22, 3},
		{99, 0, 24, 8, 0, 3},
		{2, 8, 8, 8, 0, allowed},
	} {
		old := task.blocked
		if got := task.sigprocmask(tc.how, tc.set, tc.old, tc.size); got != tc.result || task.blocked != tc.want {
			t.Fatalf("%+v: result %d, blocked %#x", tc, got, task.blocked)
		}
		if tc.old != 0 && tc.result == 0 && binary.LittleEndian.Uint64(mem[tc.old:]) != old {
			t.Errorf("old mask for %+v", tc)
		}
	}
}
