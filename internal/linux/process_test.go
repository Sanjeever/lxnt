package linux

import (
	"encoding/binary"
	"errors"
	"io"
	"testing"

	"github.com/Sanjeever/lxnt/internal/cpu"
)

func TestParentDeathSignal(t *testing.T) {
	mem := make(data, 16)
	root := NewTaskAs(mem, io.Discard, io.Discard, Owner{})
	prctl := func(task *Task, option, arg uint64, want int64) {
		t.Helper()
		r := cpu.Registers{cpu.RAX: 157, cpu.RDI: option, cpu.RSI: arg}
		if _, exit, err := task.Handle(&r); err != nil || exit || int64(r[cpu.RAX]) != want {
			t.Fatalf("prctl(%d, %d) = %d, %v, want %d", option, arg, int64(r[cpu.RAX]), err, want)
		}
	}
	fork := func(task *Task) *Task {
		t.Helper()
		var child *Task
		task.RunChild = func(c *Task) (uint8, error) {
			child = c
			child.Memory = mem
			return 0, ErrChildRunning
		}
		if pid, err := task.fork(); err != nil || pid < 0 {
			t.Fatalf("fork: %d, %v", pid, err)
		}
		return child
	}
	parent := fork(root)
	prctl(parent, 1, 10, 0)
	child := fork(parent)
	mem[4] = 99
	prctl(child, 2, 4, 0)
	if binary.LittleEndian.Uint32(mem[4:]) != 0 {
		t.Fatal("fork inherited parent death signal")
	}
	prctl(child, 1, 30, 0)
	prctl(child, 1, 65, einval)
	prctl(child, 2, 14, efault)
	prctl(child, 2, 4, 0)
	if binary.LittleEndian.Uint32(mem[4:]) != 30 {
		t.Fatal("lost signal after failed prctl")
	}
	cleared := fork(parent)
	prctl(cleared, 1, 12, 0)
	prctl(cleared, 1, 0, 0)
	dropped := fork(parent)
	prctl(dropped, 1, 12, 0)
	if dropped.setID(&dropped.uid, 42) != 0 {
		t.Fatal("drop privileges")
	}
	child.blocked = 1 << 29
	root.FinishChild(parent, 0)
	if cleared.inbox != nil || dropped.inbox != nil || child.inbox == nil || child.inbox.pending != 1<<29 ||
		child.inbox.info[29].pid != parent.pid || child.nextSignal(child.thread) != 0 {
		t.Fatal("wrong recipient, sender, or pending signal")
	}
	child.blocked = 0
	if child.nextSignal(child.thread) != 30 {
		t.Fatal("missing signal after unblocking")
	}
}

func TestCreateSession(t *testing.T) {
	root := NewTask(make(data, 16), io.Discard, io.Discard)
	setsid := func(task *Task, want int64) {
		t.Helper()
		r := cpu.Registers{cpu.RAX: 112}
		if _, exit, err := task.Handle(&r); err != nil || exit || int64(r[cpu.RAX]) != want {
			t.Fatalf("setsid in %d: got %d, want %d, err=%v", task.pid, int64(r[cpu.RAX]), want, err)
		}
	}
	setsid(root, eperm)
	root.RunChild = func(child *Task) (uint8, error) {
		if child.sid != 1 {
			t.Fatalf("inherited session %d", child.sid)
		}
		setsid(child, 2)
		setsid(child, eperm)
		child.RunChild = func(grandchild *Task) (uint8, error) {
			if grandchild.sid != 2 {
				t.Fatalf("inherited session %d", grandchild.sid)
			}
			setsid(grandchild, 3)
			setsid(grandchild, eperm)
			return 0, nil
		}
		if pid, err := child.fork(); err != nil || pid != 3 {
			t.Fatalf("second fork: %d %v", pid, err)
		}
		setsid(child, eperm)
		return 0, nil
	}
	if pid, err := root.fork(); err != nil || pid != 2 {
		t.Fatalf("fork: %d %v", pid, err)
	}
	setsid(root, eperm)
}

func TestCloneProcess(t *testing.T) {
	for _, flags := range []uint64{17, 0x1000011, 0x200011, 0x1200011} {
		mem := make(data, 16)
		mem[4] = 42
		root := NewTask(mem, io.Discard, io.Discard)
		var child *Task
		root.RunChild = func(task *Task) (uint8, error) {
			child = task
			task.Memory = append(data{}, mem...)
			return 0, ErrChildRunning
		}
		regs := cpu.Registers{cpu.RAX: 56, cpu.RDI: flags, cpu.R10: 4}
		if _, _, err := root.Handle(&regs); err != nil || regs[cpu.RAX] != 2 || child == nil {
			t.Fatalf("clone %#x: %d %v", flags, int64(regs[cpu.RAX]), err)
		}
		if tid, _, err := child.PollThread(); tid != 2 || err != nil {
			t.Fatalf("first child thread %d %v", tid, err)
		}
		want := uint32(42)
		if flags&0x1000000 != 0 {
			want = 2
		}
		if got := binary.LittleEndian.Uint32(child.Memory.(data)[4:]); got != want || mem[4] != 42 || (child.clearChildTID == 4) != (flags&0x200000 != 0) {
			t.Fatalf("clone %#x: child %d parent %d clear %#x", flags, got, mem[4], child.clearChildTID)
		}
		root.FinishChild(child, 37)
		if root.wait4(2, 8, 0, 0) != 2 || binary.LittleEndian.Uint32(mem[8:]) != 37<<8 {
			t.Fatal("wait4 after clone")
		}
	}
}

func TestCloneProcessFailures(t *testing.T) {
	root := NewTask(make(data, 8), io.Discard, io.Discard)
	root.RunChild = func(*Task) (uint8, error) {
		t.Fatal("scheduled unsupported clone")
		return 0, nil
	}
	for _, tc := range []struct {
		flags, stack, addr uint64
		want               int64
	}{{0x1000011, 0, 6, efault}, {0x11, 123, 0, enosys}, {0x111, 0, 4, enosys}, {0x10, 0, 0, enosys},
		{0x4111, 1 << 47, 0, eperm}, {0x4111 | 0x400, 128, 0, enosys}} {
		regs := cpu.Registers{cpu.RAX: 56, cpu.RDI: tc.flags, cpu.RSI: tc.stack, cpu.R10: tc.addr}
		if _, _, err := root.Handle(&regs); err != nil || int64(regs[cpu.RAX]) != tc.want || root.forks != 0 {
			t.Fatalf("clone %+v: %d %v", tc, int64(regs[cpu.RAX]), err)
		}
	}
}

func TestVforkParentWaitsForRelease(t *testing.T) {
	for _, call := range []struct{ nr, flags, stack uint64 }{{58, 0, 0}, {56, 0x4111, 4096}} {
		for _, exec := range []bool{false, true} {
			mem := data("tool\x00-")
			parent := NewTask(mem, io.Discard, io.Discard)
			parent.LoadFiles([]File{{Name: "tool", Executable: true}})
			var child *Task
			parent.RunChild = func(task *Task) (uint8, error) {
				child = task
				return 0, ErrChildRunning
			}
			r := cpu.Registers{cpu.RAX: call.nr, cpu.RDI: call.flags, cpu.RSI: call.stack}
			if _, _, err := parent.Handle(&r); err != nil || r[cpu.RAX] != 2 || child == nil {
				t.Fatalf("vfork = %d %v", int64(r[cpu.RAX]), err)
			}
			if err := child.Memory.Write(5, []byte{'+'}); err != nil || mem[5] != '+' {
				t.Fatalf("missing shared write: %v", err)
			}
			if child.InitialStack != call.stack {
				t.Fatalf("child stack=%#x", child.InitialStack)
			}
			poll := func(want int32) {
				t.Helper()
				if id, _, err := parent.PollThread(); id != want || err != nil {
					t.Fatalf("parent thread = %d %v, want %d", id, err, want)
				}
			}
			poll(0)
			child.ReplaceImage = func([]byte, []string, []string) error { return io.EOF }
			if got := child.execve(0, 0, 0); got != enoexec {
				t.Fatalf("failed exec = %d", got)
			}
			poll(0)
			if exec {
				child.ReplaceImage = func([]byte, []string, []string) error {
					child.Memory = data("private")
					return nil
				}
				if got := child.execve(0, 0, 0); got != 0 {
					t.Fatalf("exec = %d", got)
				}
				poll(1)
			}
			parent.FinishChild(child, 37)
			poll(1)
			if parent.wait4(2, 0, 0, 0) != 2 {
				t.Fatal("vfork child could not be reaped")
			}
		}
	}
}

func TestChildDropsGuestIdentity(t *testing.T) {
	mem := data("private\x00new\x00")
	root := NewTaskAs(mem, io.Discard, io.Discard, Owner{})
	if root.open(0, 0x42, 0600) != 3 {
		t.Fatal("create private file")
	}
	root.RunChild = func(child *Task) (uint8, error) {
		child.Memory = mem
		for _, tc := range []struct {
			call, id uint64
			want     int64
		}{{106, 101, 0}, {105, 101, 0}, {102, 0, 101}, {108, 0, 101}, {105, 0, eperm}, {106, 0, eperm}} {
			r := cpu.Registers{cpu.RAX: tc.call, cpu.RDI: tc.id}
			if _, exit, err := child.Handle(&r); err != nil || exit || int64(r[cpu.RAX]) != tc.want {
				t.Fatalf("%+v: %d %v", tc, int64(r[cpu.RAX]), err)
			}
		}
		if child.open(0, 0, 0) != eacces || child.open(8, 0x41, 0600) != eacces {
			t.Fatal("child retained root access")
		}
		return 0, nil
	}
	if _, err := root.fork(); err != nil || root.Identity() != (Owner{}) || root.open(0, 0, 0) != 4 {
		t.Fatalf("parent credentials changed: %v", err)
	}
}

func TestForkAndWait(t *testing.T) {
	mem := make(data, 32)
	parent := NewTask(mem, io.Discard, io.Discard)
	parent.blocked, parent.clearChildTID = 42, 123
	parent.actions[0] = signalAction{handler: 0x1234}
	if parent.pipe(0) != 0 || parent.fcntl(4, 2, 1) != 0 {
		t.Fatal("setup")
	}
	parent.RunChild = func(child *Task) (uint8, error) {
		child.Memory = data("LXNT")
		if child.actions != parent.actions {
			t.Fatal("fork lost signal actions")
		}
		child.actions[0] = signalAction{}
		if child.parent != 1 || child.tid != 2 || child.blocked != 42 || child.clearChildTID != 0 ||
			child.fcntl(4, 1, 0) != 1 || child.close(3) != 0 || child.dup2(4, 1) != 1 {
			t.Fatal("child state")
		}
		if n, err := child.write(1, 0, 4); n != 4 || err != nil {
			t.Fatalf("child write: %d %v", n, err)
		}
		return 137, nil
	}
	pid, err := parent.fork()
	if parent.actions[0].handler != 0x1234 {
		t.Fatal("child changed parent signal action")
	}
	if err != nil || pid != 2 || parent.close(4) != 0 {
		t.Fatalf("fork: %d %v", pid, err)
	}
	if n, err := parent.read(3, 8, 8); n != 4 || err != nil || string(mem[8:12]) != "LXNT" {
		t.Fatalf("parent read: %d %v", n, err)
	}
	if n, err := parent.read(3, 8, 8); n != 0 || err != nil {
		t.Fatalf("leaked writer: %d %v", n, err)
	}
	if parent.wait4(3, 16, 0, 0) != echild || parent.wait4(2, 16, 1, 0) != 2 ||
		binary.LittleEndian.Uint32(mem[16:]) != 137<<8 || parent.wait4(-1, 0, 0, 0) != echild {
		t.Fatal("wait status or double reap")
	}
}

func TestForkBudgetAndLiveLimit(t *testing.T) {
	for _, budget := range []int32{64, 80, 96, 112} {
		checkForkBudget(t, budget)
	}
}

func checkForkBudget(t *testing.T, budget int32) {
	t.Helper()
	root := NewTask(make(data, 8), io.Discard, io.Discard)
	if root.SetForkBudget(113) == nil || root.SetForkBudget(0) == nil || root.SetForkBudget(budget) != nil {
		t.Fatalf("fork budget %d", budget)
	}
	var children []*Task
	root.RunChild = func(child *Task) (uint8, error) {
		children = append(children, child)
		return 0, ErrChildRunning
	}
	for range budget / 16 {
		for range 16 {
			if pid, err := root.fork(); err != nil || pid <= 1 {
				t.Fatalf("fork %d %v", pid, err)
			}
		}
		if pid, err := root.fork(); err != nil || pid != eagain {
			t.Fatalf("too many live children: %d %v", pid, err)
		}
		for _, child := range children {
			root.FinishChild(child, 0)
			if root.wait4(child.pid, 0, 0, 0) != int64(child.pid) {
				t.Fatal("reap")
			}
		}
		children = nil
	}
	if pid, err := root.fork(); err != nil || pid != eagain {
		t.Fatalf("exceeded cumulative budget: %d %v", pid, err)
	}
}

func TestNestedForkAccounting(t *testing.T) {
	root := NewTask(make(data, 8), io.Discard, io.Discard)
	root.forks = maxForks - 2
	root.RunChild = func(child *Task) (uint8, error) {
		child.Memory = make(data, 8)
		child.RunChild = func(grandchild *Task) (uint8, error) {
			if grandchild.parent != child.pid || grandchild.pid != 3 {
				t.Fatalf("grandchild pid %d parent %d", grandchild.pid, grandchild.parent)
			}
			return 17, nil
		}
		pid, err := child.fork()
		if err != nil || pid != 3 || child.wait4(3, 4, 0, 0) != 3 ||
			binary.LittleEndian.Uint32(child.Memory.(data)[4:]) != 17<<8 {
			t.Fatalf("grandchild: %d %v", pid, err)
		}
		return 23, nil
	}
	if pid, err := root.fork(); err != nil || pid != 2 || root.wait4(3, 0, 0, 0) != echild ||
		root.wait4(2, 4, 0, 0) != 2 || binary.LittleEndian.Uint32(root.Memory.(data)[4:]) != 23<<8 {
		t.Fatalf("child: %d %v", pid, err)
	}
	if root.forks != maxForks {
		t.Fatalf("nested fork not charged to invocation: %d", root.forks)
	}
	if pid, err := root.fork(); err != nil || pid != eagain {
		t.Fatalf("shared fork limit: %d %v", pid, err)
	}
}

func TestForkFailures(t *testing.T) {
	parent := NewTask(make(data, 4), io.Discard, io.Discard)
	parent.RunChild = func(*Task) (uint8, error) { return 0, io.ErrUnexpectedEOF }
	if _, err := parent.fork(); !errors.Is(err, io.ErrUnexpectedEOF) || len(parent.children) != 0 {
		t.Fatalf("child fault: %v", err)
	}
	parent.RunChild = func(*Task) (uint8, error) { return 0, nil }
	parent.forks = maxForks - 1
	if _, err := parent.fork(); err != nil || parent.wait4(-1, 2, 0, 0) != efault || parent.wait4(-1, 0, 0, 0) != echild {
		t.Fatal("wait status fault")
	}
	if pid, err := parent.fork(); pid != eagain || err != nil {
		t.Fatalf("fork limit: %d %v", pid, err)
	}
}
