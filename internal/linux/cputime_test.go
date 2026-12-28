package linux

import (
	"encoding/binary"
	"io"
	"testing"
	"time"

	"github.com/Sanjeever/lxnt/internal/cpu"
)

func checkCPUTime(t *testing.T, task *Task, threadNS, userTicks, childTicks uint64) {
	t.Helper()
	mem := task.Memory.(data)
	le := binary.LittleEndian
	r := cpu.Registers{cpu.RAX: 228, cpu.RDI: 3, cpu.RSI: 8}
	if _, _, err := task.Handle(&r); err != nil || r[cpu.RAX] != 0 ||
		le.Uint64(mem[8:]) != threadNS/1e9 || le.Uint64(mem[16:]) != threadNS%1e9 {
		t.Fatalf("tid %d: clock_gettime = %d, %x, %v", task.TID(), int64(r[cpu.RAX]), mem[8:24], err)
	}
	r = cpu.Registers{cpu.RAX: 100, cpu.RDI: 8}
	if _, _, err := task.Handle(&r); err != nil || int64(r[cpu.RAX]) < 0 ||
		le.Uint64(mem[8:]) != userTicks || le.Uint64(mem[16:]) != 0 ||
		le.Uint64(mem[24:]) != childTicks || le.Uint64(mem[32:]) != 0 {
		t.Fatalf("pid %d: times = %d, %x, %v", task.pid, int64(r[cpu.RAX]), mem[8:40], err)
	}
}

func TestCPUTimeThreadAndProcess(t *testing.T) {
	mem := make(data, 64)
	task := NewTask(mem, io.Discard, io.Discard)
	task.SpawnThread = func(int32, uint64, uint64) {}
	task.ChargeInstructions(999999999)
	checkCPUTime(t, task, 999999999, 99, 0)
	if task.clone([6]uint64{0xd0f00, 64}) != 2 {
		t.Fatal("clone")
	}
	if id, err := task.NextThread(); err != nil || id != 2 {
		t.Fatal("worker", id, err)
	}
	checkCPUTime(t, task, 0, 99, 0)
	task.ChargeInstructions(20000001)
	checkCPUTime(t, task, 20000001, 102, 0)
	if err := task.exitThread(); err != nil {
		t.Fatal(err)
	}
	if id, err := task.NextThread(); err != nil || id != 1 {
		t.Fatal("leader", id, err)
	}
	task.ChargeInstructions(2)
	checkCPUTime(t, task, 1000000001, 102, 0)
	copy(mem, "app\x00")
	task.Files = []File{{Name: "app", Data: []byte("program"), Executable: true}}
	task.ReplaceImage = func([]byte, []string, []string) error { return nil }
	if result := task.execve(0, 0, 0); result != 0 {
		t.Fatalf("execve: %d", result)
	}
	checkCPUTime(t, task, 1000000001, 102, 0)
}

func TestCPUTimeChildReaping(t *testing.T) {
	parent := NewTask(make(data, 48), io.Discard, io.Discard)
	parent.ChargeInstructions(11000000)
	var child *Task
	parent.RunChild = func(c *Task) (uint8, error) {
		child = c
		child.Memory = make(data, 48)
		return 0, ErrChildRunning
	}
	if pid, err := parent.fork(); err != nil || pid != 2 || parent.wait4(2, 0, 1, 0) != 0 {
		t.Fatalf("fork: %d %v", pid, err)
	}
	checkCPUTime(t, child, 0, 0, 0)
	child.ChargeInstructions(6000000)
	child.RunChild = func(c *Task) (uint8, error) {
		c.ChargeInstructions(17000000)
		return 0, nil
	}
	if pid, err := child.fork(); err != nil || pid != 3 {
		t.Fatalf("nested fork: %d %v", pid, err)
	}
	checkCPUTime(t, child, 6000000, 0, 0)
	if child.wait4(3, 0, 0, 0) != 3 {
		t.Fatal("reap grandchild")
	}
	checkCPUTime(t, child, 6000000, 0, 1)
	parent.FinishChild(child, 0)
	checkCPUTime(t, parent, 11000000, 1, 0)
	if parent.wait4(-1, 0, 0, 0) != 2 || parent.wait4(2, 0, 0, 0) != echild {
		t.Fatal("reap child exactly once")
	}
	// 子进程 6 ms 加已回收孙进程 17 ms，累计后换算为 2 拍。
	checkCPUTime(t, parent, 11000000, 1, 2)
}

func TestTimesElapsedAndBounds(t *testing.T) {
	mem := make(data, 40)
	task := NewTask(mem, io.Discard, io.Discard)
	// 模拟宿主经过 2 秒，来宾线程没有运行。
	task.rootCreated = time.Now().Add(-2 * time.Second)
	for _, addr := range []uint64{0, 8} {
		before := time.Since(task.rootCreated) / (10 * time.Millisecond)
		got := task.times(addr)
		after := time.Since(task.rootCreated) / (10 * time.Millisecond)
		if got < int64(before) || got > int64(after) {
			t.Fatalf("times(%d) = %d, expected %d..%d", addr, got, before, after)
		}
	}
	checkCPUTime(t, task, 0, 0, 0)
	if task.times(9) != efault || task.clockGettime(3, 25) != efault || task.clockGettime(2, 8) != einval {
		t.Fatal("invalid times buffer, timespec or clock ID")
	}
}
