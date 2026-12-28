package linux

import (
	"encoding/binary"
	"io"
	"strings"
	"testing"

	"github.com/Sanjeever/lxnt/internal/cpu"
)

type signalMemory struct{ data }

func (m signalMemory) Fetch(addr uint64, b []byte) (int, error) {
	if addr >= uint64(len(m.data)) {
		return 0, io.EOF
	}
	return copy(b, m.data[addr:]), nil
}

func TestAlternateSignalStack(t *testing.T) {
	mem := signalMemory{make(data, 16384)}
	task := NewTask(mem, io.Discard, io.Discard)
	c := cpu.New(mem, 768, 16000, 4)
	le := binary.LittleEndian
	call := func(set, old uint64, want int64) {
		t.Helper()
		c.Regs[cpu.RAX], c.Regs[cpu.RDI], c.Regs[cpu.RSI] = 131, set, old
		if _, _, err := task.Handle(&c.Regs); err != nil || int64(c.Regs[cpu.RAX]) != want {
			t.Fatalf("sigaltstack: %d %v", int64(c.Regs[cpu.RAX]), err)
		}
	}
	call(16380, 0, efault)
	call(0, 16380, efault)
	le.PutUint64(mem.data[32:], 4096)
	le.PutUint64(mem.data[48:], 2047)
	call(32, 0, enomem)
	le.PutUint64(mem.data[48:], 4096)
	le.PutUint32(mem.data[40:], 3)
	call(32, 0, einval)
	le.PutUint32(mem.data[40:], 0)
	call(32, 64, 0)
	if le.Uint32(mem.data[72:]) != 2 {
		t.Fatal("alternate stack initially enabled")
	}
	task.actions[0] = signalAction{handler: 256, flags: 0x0c000004, restorer: 512}
	task.QueueSignal(1)
	if err := task.DeliverSignal(c); err != nil {
		t.Fatal(err)
	}
	sp := c.Regs[cpu.RSP]
	if sp < 4096 || sp+440 > 8192 || sp%16 != 8 || le.Uint64(mem.data[sp+24:]) != 4096 || le.Uint64(mem.data[sp+40:]) != 4096 {
		t.Fatalf("alternate signal frame at %#x", sp)
	}
	call(0, 64, 0)
	if le.Uint32(mem.data[72:]) != 1 {
		t.Fatal("missing SS_ONSTACK")
	}
	le.PutUint32(mem.data[40:], 2)
	call(32, 0, eperm)
	c.Regs[cpu.RSP] += 8
	if err := task.sigreturn(&c.Regs); err != nil || c.Regs[cpu.RSP] != 16000 {
		t.Fatalf("restore: %v", err)
	}
	call(32, 64, 0)
	if le.Uint32(mem.data[72:]) != 0 {
		t.Fatal("stack still active")
	}
	call(0, 64, 0)
	if le.Uint32(mem.data[72:]) != 2 {
		t.Fatal("stack still enabled")
	}
}

func TestSuspendAndSignalReturn(t *testing.T) {
	mem := signalMemory{make(data, 4096)}
	task := NewTask(mem, io.Discard, io.Discard)
	task.actions[0] = signalAction{handler: 256, flags: 0x04000004, restorer: 512, mask: 4}
	task.blocked = 1
	c := cpu.New(mem, 768, 4000, 4)
	c.Regs[cpu.RAX], c.Regs[cpu.RDI], c.Regs[cpu.RSI] = 130, 32, 8
	if _, _, err := task.Handle(&c.Regs); err != nil {
		t.Fatal(err)
	}
	if id, _, err := task.PollThread(); id != 0 || err != nil {
		t.Fatalf("sigsuspend did not park: %d %v", id, err)
	}
	task.QueueSignal(1)
	if id, _, err := task.PollThread(); id != 1 || err != nil {
		t.Fatalf("no wake: %d %v", id, err)
	}
	c.Regs[cpu.RSP] = 8192
	before := c.Regs
	if err := task.DeliverSignal(c); err == nil || c.Regs != before || task.frame != nil || !task.suspended || task.nextSignal(task.thread) != 1 {
		t.Fatalf("failed sigsuspend frame write: %v", err)
	}
	c.Regs[cpu.RSP] = 4000
	if err := task.DeliverSignal(c); err != nil {
		t.Fatal(err)
	}
	sp := c.Regs[cpu.RSP]
	if c.IP != 256 || sp%16 != 8 || binary.LittleEndian.Uint64(mem.data[sp:]) != 512 ||
		c.Regs[cpu.RDI] != 1 || mem.data[c.Regs[cpu.RSI]] != 1 || task.blocked != 5 {
		t.Fatal("incorrect handler arguments, stack or mask")
	}
	copy(mem.data[256:], []byte{0xc3}) // ret
	copy(mem.data[512:], []byte{0xb8, 15, 0, 0, 0, 0x0f, 5})
	if err := c.Run(); err != nil {
		t.Fatal(err)
	}
	if _, _, err := task.Handle(&c.Regs); err != nil || c.IP != 768 || int64(c.Regs[cpu.RAX]) != -4 ||
		c.Regs[cpu.RSP] != 4000 || task.blocked != 1 {
		t.Fatalf("sigreturn: %#x %v", c.IP, err)
	}
}

func TestChildSignalDuringHandler(t *testing.T) {
	mem := signalMemory{make(data, 8192)}
	task := NewTask(mem, io.Discard, io.Discard)
	task.actions[1] = signalAction{handler: 256, flags: 0x14000004, restorer: 512}
	task.actions[sigChild-1] = signalAction{handler: 384, flags: 0x14000005, restorer: 512}
	task.blocked = 1 << 22
	mem.data[256], mem.data[384] = 0xc3, 0xc3                // ret
	copy(mem.data[512:], []byte{0xb8, 15, 0, 0, 0, 0x0f, 5}) // rt_sigreturn
	c := cpu.New(mem, 768, 8000, 6)
	task.QueueSignal(2) // SIGINT
	if err := task.DeliverSignal(c); err != nil {
		t.Fatal(err)
	}
	outer := c.Regs
	task.queueSignal(sigChild, signalInfo{code: 1, pid: 7, status: 37})
	if err := task.DeliverSignal(c); err != nil {
		t.Fatal(err)
	}
	info := mem.data[c.Regs[cpu.RSI]:]
	le := binary.LittleEndian
	if c.IP != 384 || c.Regs[cpu.RDI] != sigChild || c.Regs[cpu.RSP]+440 > outer[cpu.RSP]-128 ||
		task.blocked != 0x410002 || le.Uint32(info[16:]) != 7 || le.Uint32(info[24:]) != 37 ||
		le.Uint64(mem.data[c.Regs[cpu.RDX]+296:]) != 0x400002 {
		t.Fatal("nested handler, mask, child status or red zone")
	}
	if err := c.Run(); err != nil {
		t.Fatal(err)
	}
	if _, _, err := task.Handle(&c.Regs); err != nil || c.IP != 256 || c.Regs != outer || task.blocked != 0x400002 || c.Remaining() != 3 {
		t.Fatalf("resume outer handler: %v", err)
	}
	if err := c.Run(); err != nil {
		t.Fatal(err)
	}
	if _, _, err := task.Handle(&c.Regs); err != nil || c.IP != 768 || c.Regs[cpu.RSP] != 8000 || task.blocked != 1<<22 || c.Remaining() != 0 {
		t.Fatalf("resume interrupted program: %v", err)
	}
}

func TestNestedSignalStackFaults(t *testing.T) {
	mem := signalMemory{make(data, 8192)}
	task := NewTask(mem, io.Discard, io.Discard)
	task.actions[1] = signalAction{handler: 256, flags: 0x0c000004, restorer: 512}
	task.actions[sigChild-1] = signalAction{handler: 384, flags: 0x0c000004, restorer: 512}
	task.altStack = alternateStack{base: 4096, size: 2048}
	c := cpu.New(mem, 768, 8000, 4)
	task.QueueSignal(2)
	if err := task.DeliverSignal(c); err != nil {
		t.Fatal(err)
	}
	outer := c.Regs
	c.Regs[cpu.RSP] = 4096 + 512
	task.QueueSignal(sigChild)
	before := c.Regs
	if err := task.DeliverSignal(c); err == nil || !strings.Contains(err.Error(), "alternate signal stack underflow") ||
		c.Regs != before || c.IP != 256 || task.nextSignal(task.thread) != sigChild || task.blocked != 2 {
		t.Fatalf("alternate stack overflow: %v", err)
	}
	c.Regs = outer
	if err := task.DeliverSignal(c); err != nil || c.Regs[cpu.RSP] < 4096 || c.Regs[cpu.RSP]+440 > outer[cpu.RSP]-128 {
		t.Fatalf("nested alternate stack: %v", err)
	}
	inner := c.Regs[cpu.RDX]
	c.Regs[cpu.RSP] = outer[cpu.RDX]
	if err := task.sigreturn(&c.Regs); err == nil || c.IP != 384 || task.blocked != 0x10002 {
		t.Fatal("skipped inner frame")
	}
	c.Regs[cpu.RSP] = inner
	mem.data[inner+40]++
	if err := task.sigreturn(&c.Regs); err == nil || c.IP != 384 || task.blocked != 0x10002 {
		t.Fatal("accepted modified inner context")
	}
	mem.data[inner+40]--
	binary.LittleEndian.PutUint64(mem.data[inner+168:], 300)
	if err := task.sigreturn(&c.Regs); err != nil || c.IP != 300 || c.Regs != outer || task.blocked != 2 {
		t.Fatalf("inner redirect: %v", err)
	}
	c.Regs[cpu.RSP] += 8
	if err := task.sigreturn(&c.Regs); err != nil || c.IP != 768 || c.Regs[cpu.RSP] != 8000 || task.blocked != 0 {
		t.Fatalf("outer context: %v", err)
	}
}

func TestSignalNestingLimit(t *testing.T) {
	mem := signalMemory{make(data, 65536)}
	task := NewTask(mem, io.Discard, io.Discard)
	task.actions[1] = signalAction{handler: 256, flags: 0x44000004, restorer: 512} // SA_NODEFER
	c := cpu.New(mem, 768, 65536, 4)
	for i := range maxSignalDepth {
		task.QueueSignal(2)
		if err := task.DeliverSignal(c); err != nil {
			t.Fatalf("deliver at depth %d: %v", i, err)
		}
	}
	task.QueueSignal(2)
	before := c.Regs
	if err := task.DeliverSignal(c); err == nil || !strings.Contains(err.Error(), "nesting limit") ||
		c.Regs != before || task.nextSignal(task.thread) != 2 {
		t.Fatalf("signal beyond limit: %v", err)
	}
	for i := range maxSignalDepth {
		c.Regs[cpu.RSP] += 8
		if err := task.sigreturn(&c.Regs); err != nil {
			t.Fatalf("return %d: %v", i, err)
		}
	}
	if c.IP != 768 || c.Regs[cpu.RSP] != 65536 || task.frame != nil || task.blocked != 0 {
		t.Fatal("signal stack did not unwind")
	}
}

func TestSignalReturnRedirectsGuestCall(t *testing.T) {
	mem := signalMemory{make(data, 4096)}
	task := NewTask(mem, io.Discard, io.Discard)
	task.actions[22] = signalAction{handler: 256, flags: 0x04000004, restorer: 512}
	task.QueueSignal(23)
	c := cpu.New(mem, 768, 4000, 2)
	if err := task.DeliverSignal(c); err != nil {
		t.Fatal(err)
	}
	// 处理器在原栈压入返回地址，让 sigreturn 先转入另一段来宾代码。
	uc := mem.data[c.Regs[cpu.RDX]:]
	le := binary.LittleEndian
	le.PutUint64(mem.data[3992:], le.Uint64(uc[168:]))
	le.PutUint64(uc[160:], 3992)
	le.PutUint64(uc[168:], 900)
	mem.data[900] = 0xc3 // ret
	copy(mem.data[768:], []byte{0x0f, 5})
	c.Regs[cpu.RSP] += 8
	if err := task.sigreturn(&c.Regs); err != nil || c.IP != 900 || c.Regs[cpu.RSP] != 3992 {
		t.Fatalf("redirect: ip=%#x sp=%#x err=%v", c.IP, c.Regs[cpu.RSP], err)
	}
	if err := c.Run(); err != nil || c.IP != 770 || c.Regs[cpu.RSP] != 4000 || c.Remaining() != 0 {
		t.Fatalf("resume: ip=%#x sp=%#x err=%v", c.IP, c.Regs[cpu.RSP], err)
	}
}

func TestSignalFrameFaults(t *testing.T) {
	mem := signalMemory{make(data, 2048)}
	task := NewTask(mem, io.Discard, io.Discard)
	task.actions[2] = signalAction{handler: 256, flags: 0x04000000, restorer: 512}
	task.QueueSignal(3)
	c := cpu.New(mem, 768, 16, 1)
	if err := task.DeliverSignal(c); err == nil || c.IP != 768 || task.frame != nil {
		t.Fatal("accepted frame below the stack")
	}
	c.Regs[cpu.RSP] = 2048
	if err := task.DeliverSignal(c); err != nil {
		t.Fatal(err)
	}
	c.Regs[cpu.RSP] += 8
	binary.LittleEndian.PutUint64(mem.data[c.Regs[cpu.RSP]+168:], 1000)
	mem.data[c.Regs[cpu.RSP]+40]++
	if err := task.sigreturn(&c.Regs); err == nil || c.IP != 256 || task.frame == nil {
		t.Fatal("accepted a modified signal context")
	}
}

func TestGuestProcessSignals(t *testing.T) {
	root := NewTaskAs(make(data, 64), io.Discard, io.Discard, Owner{})
	root.actions[2] = signalAction{handler: 256}
	root.actions[16] = signalAction{handler: 512}
	var child *Task
	root.RunChild = func(t *Task) (uint8, error) {
		child = t
		return 0, ErrChildRunning
	}
	if pid, err := root.fork(); pid != 2 || err != nil {
		t.Fatalf("fork: %d %v", pid, err)
	}
	child.uid = 101
	if root.kill(2, 0) != 0 || child.kill(1, 3) != eperm || root.kill(3, 3) != -3 ||
		root.kill(2, 65) != einval || root.kill(2, 3) != 0 || child.nextSignal(child.thread) != 3 ||
		child.inbox.info[2].pid != 1 {
		t.Fatal("guest signal target, permissions or sender")
	}
	root.FinishChild(child, 37)
	if root.kill(2, 0) != -3 || root.nextSignal(root.thread) != 17 ||
		root.inbox.info[16] != (signalInfo{code: 1, pid: 2, uid: 101, status: 37}) || root.wait4(2, 0, 0, 0) != 2 {
		t.Fatal("child signal or wait status")
	}
}

func TestSignalAction(t *testing.T) {
	mem := make(data, 80)
	task := NewTask(mem, io.Discard, io.Discard)
	check := func(sig, set, old, size uint64, want int64) {
		t.Helper()
		r := cpu.Registers{cpu.RAX: 13, cpu.RDI: sig, cpu.RSI: set, cpu.RDX: old, cpu.R10: size}
		if _, exit, err := task.Handle(&r); err != nil || exit || int64(r[cpu.RAX]) != want {
			t.Fatalf("rt_sigaction(%d): %d, %v", sig, int64(r[cpu.RAX]), err)
		}
	}
	le := binary.LittleEndian
	le.PutUint64(mem[8:], 0x1234)
	le.PutUint64(mem[16:], 0x14000004)
	le.PutUint64(mem[24:], 0x5678)
	le.PutUint64(mem[32:], ^uint64(0))
	check(1, 8, 8, 8, 0)
	if le.Uint64(mem[8:]) != 0 {
		t.Fatal("expected default action")
	}
	check(1, 49, 0, 8, efault)
	check(1, 0, 40, 8, 0)
	if le.Uint64(mem[40:]) != 0x1234 || le.Uint64(mem[48:]) != 0x14000004 ||
		le.Uint64(mem[56:]) != 0x5678 || le.Uint64(mem[64:]) != ^uint64(unblockable) {
		t.Fatalf("saved disposition %x", mem[40:72])
	}
	for _, sig := range []uint64{0, 9, 19, 65} {
		check(sig, 8, 0, 8, einval)
	}
	check(9, 0, 8, 8, 0)
	check(64, 8, 0, 16, einval)
	check(1, 8, 49, 8, efault)
	check(1, 0, 40, 8, 0)
	if le.Uint64(mem[40:]) != 0 {
		t.Fatal("failed old action copy reverted new action")
	}
}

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
