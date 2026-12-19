package linux

import (
	"encoding/binary"
	"io"
	"testing"
)

func TestGuestRecordLocks(t *testing.T) {
	mem := make(data, 80)
	copy(mem, "lock\x00")
	root := NewTask(mem, io.Discard, io.Discard)
	if root.open(0, 0xc2, 0600) != 3 || root.dup2(3, 4) != 4 || root.unlink(0) != 0 {
		t.Fatal("unlinked lock file")
	}
	lock := func(task *Task, cmd uint32, kind uint16, start, length uint64, want int64) {
		t.Helper()
		b := task.Memory.(data)[16:]
		binary.LittleEndian.PutUint16(b, kind)
		binary.LittleEndian.PutUint64(b[8:], start)
		binary.LittleEndian.PutUint64(b[16:], length)
		if got := task.fcntl(3, cmd, 16); got != want {
			t.Fatalf("pid %d cmd %d lock %d at %d+%d = %d, want %d", task.pid, cmd, kind, start, length, got, want)
		}
	}
	lock(root, 7, 1, 0, 1, 0)
	var child *Task
	root.RunChild = func(c *Task) (uint8, error) { child = c; c.Memory = make(data, 80); return 0, ErrChildRunning }
	if pid, err := root.fork(); err != nil || pid != 2 {
		t.Fatal(pid, err)
	}
	lock(child, 6, 1, 0, 1, eagain)
	lock(child, 6, 1, 1, 1, 0)
	lock(root, 6, 1, 0, 2, eagain)
	lock(child, 6, 0, 0, 1, eagain)
	if root.close(4) != 0 {
		t.Fatal("close duplicate")
	}
	lock(child, 6, 1, 0, 3, 0)
	lock(child, 6, 2, 1, 1, 0)
	lock(root, 6, 1, 1, 1, 0)
	lock(root, 6, 1, 2, 1, eagain)
	root.FinishChild(child, 0)
	lock(root, 7, 1, 0, 0, 0)
	lock(root, 6, 0, 0, 0, 0)
	lock(root, 6, 2, 0, 0, 0)
	if taskResult := root.fcntl(3, 6, 78); taskResult != efault {
		t.Fatalf("bad lock pointer: %d", taskResult)
	}
	lock(root, 6, 1, 1<<63, 1, einval)
}
