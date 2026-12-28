package linux

import (
	"encoding/binary"
	"io"
	"testing"

	"github.com/Sanjeever/lxnt/internal/cpu"
	"github.com/Sanjeever/lxnt/internal/loader"
)

func TestThreadLimit(t *testing.T) {
	for _, limit := range []int{0, 1, 18, 24, 32, 40} {
		task := NewTask(make(data, 128), io.Discard, io.Discard)
		task.SpawnThread = func(int32, uint64, uint64) {}
		if limit != 0 {
			if err := task.SetThreadLimit(limit); err != nil {
				t.Fatal(err)
			}
		} else {
			limit = 16
		}
		args := [6]uint64{0xd0f00, 120}
		for id := 2; id <= limit; id++ {
			if got := task.clone(args); got != int64(id) {
				t.Fatalf("thread %d of %d: %d", id, limit, got)
			}
		}
		if task.clone(args) != eagain || task.lastID != int32(limit) {
			t.Fatalf("exceeded limit %d", limit)
		}
		if limit > 1 {
			if id, err := task.NextThread(); err != nil || id != 2 || task.exitThread() != nil {
				t.Fatalf("exit worker: %d %v", id, err)
			}
			if _, err := task.NextThread(); err != nil || task.clone(args) != int64(limit+1) {
				t.Fatalf("failed to reuse thread slot: %v", err)
			}
		}
	}
}

func TestThreadCredentials(t *testing.T) {
	mem := make(data, 128)
	task := NewTaskAs(mem, io.Discard, io.Discard, Owner{})
	task.SpawnThread = func(int32, uint64, uint64) {}
	binary.LittleEndian.PutUint32(mem, 42)
	binary.LittleEndian.PutUint32(mem[4:], 12)
	if task.setgroups(2, 0) != 0 || task.setgroups(2, 125) != efault || task.getgroups(0, 999) != 2 ||
		task.getgroups(1, 16) != einval || task.getgroups(2, 16) != 2 || binary.LittleEndian.Uint32(mem[16:]) != 12 ||
		binary.LittleEndian.Uint32(mem[20:]) != 42 {
		t.Fatal("group list, ordering or atomicity")
	}
	if task.clone([6]uint64{0xd0f00, 120}) != 2 || task.setgroups(0, 999) != 0 {
		t.Fatal("clone credentials")
	}
	if id, err := task.NextThread(); err != nil || id != 2 || task.setID(&task.gid, 3) != 0 || task.setID(&task.uid, 4) != 0 ||
		task.setgroups(0, 0) != eperm || task.setID(&task.uid, 0) != eperm {
		t.Fatal("worker identity")
	}
	f := File{Owner: &Owner{UID: 77, GID: 42}, Mode: 0040}
	if f.access(task.Identity()) != 4 {
		t.Fatal("supplementary group denied")
	}
	if id, err := task.NextThread(); err != nil || id != 1 || task.Identity() != (Owner{}) || f.access(task.Identity()) != 0 {
		t.Fatal("credentials leaked across threads")
	}
}

func TestDirectedThreadSignal(t *testing.T) {
	mem := signalMemory{make(data, 8192)}
	task := NewTask(mem, io.Discard, io.Discard)
	task.SpawnThread = func(int32, uint64, uint64) {}
	task.actions[32] = signalAction{handler: 256, restorer: 512, flags: 0x04000004}
	if task.clone([6]uint64{0xd0f00, 8000}) != 2 || task.tgkill(1, 3, 33) != -3 || task.tgkill(1, 2, 65) != einval {
		t.Fatal("target validation")
	}
	if next, err := task.NextThread(); err != nil || next != 2 {
		t.Fatal("worker unavailable")
	}
	c := cpu.New(mem, 768, 8000, 4)
	c.Regs[cpu.RAX] = 202
	if _, _, err := task.Handle(&c.Regs); err != nil || !task.waiting {
		t.Fatal("futex wait")
	}
	if next, err := task.NextThread(); err != nil || next != 1 {
		t.Fatal("leader unavailable")
	}
	if task.tgkill(1, 2, 33) != 0 || task.tgkill(1, 2, 33) != eagain || task.nextSignal(task.thread) != 0 {
		t.Fatal("wrong signal target or queue limit")
	}
	if next, err := task.NextThread(); err != nil || next != 2 || int64(c.Regs[cpu.RAX]) != -4 {
		t.Fatal("directed signal did not interrupt futex")
	}
	if err := task.DeliverSignal(c); err != nil || c.Regs[cpu.RDI] != 33 || int32(binary.LittleEndian.Uint32(mem.data[c.Regs[cpu.RSI]+8:])) != -6 {
		t.Fatalf("SI_TKILL delivery: %v", err)
	}
}

func TestThreadScheduling(t *testing.T) {
	mem := make(data, 128)
	task := NewTask(mem, io.Discard, io.Discard)
	task.blocked = 17
	task.SpawnThread = func(id int32, sp, tls uint64) {
		if id != 2 || sp != 120 || tls != 48 {
			t.Fatalf("clone %d %#x %#x", id, sp, tls)
		}
	}
	args := [6]uint64{0x7d0f00, 120, 8, 8, 48}
	if task.clone(args) != 2 || binary.LittleEndian.Uint32(mem[8:]) != 2 || !task.Threaded() {
		t.Fatal("parent TID")
	}
	if next, err := task.NextThread(); err != nil || next != 2 || task.pid != 1 || task.blocked != 17 {
		t.Fatal("schedule worker")
	}
	task.blocked = 0
	if task.futex([6]uint64{16, 128}) != 0 {
		t.Fatal("wait")
	}
	if next, err := task.NextThread(); err != nil || next != 1 || task.blocked != 17 ||
		task.futex([6]uint64{16, 1, 1}) != 0 || task.futex([6]uint64{16, 129, 1}) != 1 {
		t.Fatal("private wake or signal mask")
	}
	if task.futex([6]uint64{8, 0, 2}) != 0 {
		t.Fatal("join")
	}
	if next, err := task.NextThread(); err != nil || next != 2 || task.exitThread() != nil || !task.ThreadExited() {
		t.Fatal("worker exit")
	}
	if next, err := task.NextThread(); err != nil || next != 1 || task.Threaded() || binary.LittleEndian.Uint32(mem[8:]) != 0 {
		t.Fatal("clear_child_tid wake")
	}
}

func TestCloneWithoutTIDPointers(t *testing.T) {
	mem := make(data, 128)
	task := NewTask(mem, io.Discard, io.Discard)
	task.altStack = alternateStack{base: 4096, size: 8192}
	task.SpawnThread = func(id int32, stack, tls uint64) {
		if id != 2 || stack != 120 || tls != 48 {
			t.Fatalf("clone %d %d %d", id, stack, tls)
		}
	}
	if task.clone([6]uint64{0xd0f00, 120, 129, 129, 48}) != 2 {
		t.Fatal("clone required unused TID pointers")
	}
	if next, err := task.NextThread(); err != nil || next != 2 || task.altStack.size != 0 || task.exitThread() != nil {
		t.Fatal("child inherited alternate stack or accessed unused clear_child_tid")
	}
	if next, err := task.NextThread(); err != nil || next != 1 || task.altStack.size != 8192 {
		t.Fatal("lost parent stack")
	}
}

func TestSharedFutexAfterFork(t *testing.T) {
	mem := new(loader.Memory)
	addr, ok := mem.MapSharedAnonymous(0, 4096, true, true, false)
	if !ok {
		t.Fatal("shared mapping")
	}
	page := make([]byte, 4096)
	other, attached := mem.AttachPage(page)
	alias, mapped := mem.AttachPage(page)
	if !attached || !mapped || other == alias {
		t.Fatal("alias mapping")
	}
	parent := NewTask(mem, io.Discard, io.Discard)
	var child *Task
	parent.RunChild = func(c *Task) (uint8, error) {
		child = c
		c.Memory = mem.Fork()
		return 0, ErrChildRunning
	}
	if pid, err := parent.fork(); err != nil || pid != 2 {
		t.Fatalf("fork: %d %v", pid, err)
	}
	r := cpu.Registers{cpu.RAX: 202, cpu.RDI: addr, cpu.RSI: 0x109, cpu.R9: 0xffffffff}
	if _, _, err := child.Handle(&r); err != nil || r[cpu.RAX] != 0 {
		t.Fatalf("shared wait: %d %v", int64(r[cpu.RAX]), err)
	}
	if id, _, err := child.PollThread(); id != 0 || err != nil {
		t.Fatalf("waiting child: %d %v", id, err)
	}
	if parent.futex([6]uint64{addr, 129, 1}) != 0 || parent.futex([6]uint64{addr + 4, 1, 1}) != 0 ||
		parent.futex([6]uint64{addr, 1, 1}) != 1 || parent.futex([6]uint64{addr, 1, 1}) != 0 {
		t.Fatal("wrong wake key or count")
	}
	if id, _, err := child.PollThread(); id != 2 || err != nil || r[cpu.RAX] != 0 {
		t.Fatalf("resumed child: %d %v", id, err)
	}
	if parent.futex([6]uint64{other + 8, 0}) != 0 {
		t.Fatal("shared wait")
	}
	if _, ok := child.Memory.MapSharedAnonymous(other, 4096, true, true, true); !ok {
		t.Fatal("replace mapping")
	}
	if child.futex([6]uint64{other + 8, 1, 1}) != 0 || child.futex([6]uint64{alias + 8, 1, 1}) != 1 {
		t.Fatal("wake did not follow shared storage")
	}
	parent.SpawnThread = func(int32, uint64, uint64) {}
	if parent.clone([6]uint64{0xd0f00, 24}) != 3 || parent.futex([6]uint64{addr}) != 0 ||
		child.futex([6]uint64{addr}) != 0 {
		t.Fatal("two waiters")
	}
	if id, err := parent.NextThread(); id != 3 || err != nil ||
		parent.futex([6]uint64{addr, 1, 1}) != 1 || parent.futex([6]uint64{addr, 1, 2}) != 1 {
		t.Fatal("wake limit across processes")
	}
	if child.futex([6]uint64{addr, 128}) != 0 || parent.futex([6]uint64{addr, 129, 1}) != 0 ||
		parent.futex([6]uint64{addr, 1, 1}) != 0 {
		t.Fatal("private wait escaped the process")
	}
}

func TestFutexWaitBitset(t *testing.T) {
	task := NewTask(make(data, 32), io.Discard, io.Discard)
	if task.futex([6]uint64{4, 9}) != einval || task.futex([6]uint64{4, 0x109, 1, 0, 0, 1}) != eagain ||
		task.futex([6]uint64{4, 9, 0, 8, 0, 1}) != enosys || task.futex([6]uint64{32, 9, 0, 0, 0, 1}) != efault ||
		task.futex([6]uint64{2, 9, 0, 0, 0, 1}) != einval || task.waiting {
		t.Fatal("invalid bitset wait")
	}
	task.SpawnThread = func(int32, uint64, uint64) {}
	if task.clone([6]uint64{0xd0f00, 24}) != 2 || task.futex([6]uint64{4, 137, 0, 0, 0, 8}) != 0 {
		t.Fatal("private bitset wait")
	}
	if id, err := task.NextThread(); id != 2 || err != nil || task.futex([6]uint64{4, 129, 1}) != 1 {
		t.Fatalf("private wake: %d %v", id, err)
	}
}

func TestThreadFailures(t *testing.T) {
	task := NewTask(make(data, 32), io.Discard, io.Discard)
	task.SpawnThread = func(int32, uint64, uint64) { t.Fatal("unexpected worker") }
	if task.clone([6]uint64{17}) != enosys || task.clone([6]uint64{0x7d0f00, 24, 31}) != efault ||
		task.clone([6]uint64{0x7d0f00, 24, 8, 8, 1 << 47}) != eperm || task.Threaded() || task.lastID != 1 {
		t.Fatal("unsupported or invalid clone")
	}
	if task.futex([6]uint64{2}) != einval || task.futex([6]uint64{32}) != efault ||
		task.futex([6]uint64{4, 0, 1}) != eagain || task.futex([6]uint64{4, 0, 0, 8}) != enosys || task.waiting {
		t.Fatal("invalid futex wait")
	}
	if task.futex([6]uint64{4}) != 0 {
		t.Fatal("wait")
	}
	if _, err := task.NextThread(); err == nil {
		t.Fatal("resumed without a wake")
	}
}
