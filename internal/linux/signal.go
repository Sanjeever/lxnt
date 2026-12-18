package linux

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math/bits"

	"github.com/Sanjeever/lxnt/internal/cpu"
)

const (
	sigBlock    = 0
	sigUnblock  = 1
	sigSetMask  = 2
	unblockable = 1<<(9-1) | 1<<(19-1) // SIGKILL、SIGSTOP
	sigIO       = 29
	sigChild    = 17
)

// 异步通知只保留所属进程的信号队列，避免延长整个地址空间的生命周期。
type signalQueue struct {
	pid     int32          // 接收异步通知的来宾进程
	pending uint64         // 尚未投递的信号位图
	info    [32]signalInfo // 按信号编号减一保存首次排队的标准信号来源
}

type signalInfo struct {
	code   int32  // siginfo 的信号产生原因
	pid    int32  // 发送者或已退出子进程的来宾 PID
	uid    uint32 // 对应进程的来宾用户编号
	status int32  // SIGCHLD 携带的退出码
}

func (t *Task) QueueSignal(sig int) {
	t.queueSignal(sig, signalInfo{})
}

func (t *Task) queueSignal(sig int, info signalInfo) {
	if t.actions[sig-1].handler == 1 {
		return
	}
	if t.inbox == nil {
		t.inbox = &signalQueue{pid: t.pid}
	}
	if t.inbox.pending&(1<<(sig-1)) == 0 {
		t.inbox.info[sig-1] = info
	}
	t.inbox.pending |= 1 << (sig - 1)
}

func (t *Task) kill(pid, sig int32) int64 {
	const esrch = -3
	if sig < 0 || sig > 64 {
		return einval
	}
	if pid <= 0 || sig > 31 {
		return enosys
	}
	target := t
	if pid != t.pid {
		target = t.processes[pid]
	}
	if target == nil {
		return esrch
	}
	if t.uid != 0 && target.uid != t.uid {
		return eperm
	}
	if sig == 0 {
		return 0
	}
	if target.actions[sig-1].handler == 0 {
		return enosys
	}
	target.queueSignal(int(sig), signalInfo{pid: t.pid, uid: t.uid})
	return 0
}

func (t *Task) nextSignal(th *thread) int {
	if t.inbox == nil || t.inbox.pending == 0 {
		return 0
	}
	for {
		i := bits.TrailingZeros64(t.inbox.pending &^ th.blocked)
		if i == 64 {
			return 0
		}
		if t.actions[i].handler != 1 {
			return i + 1
		}
		t.inbox.pending &^= 1 << i
	}
}

func (t *Task) checkSignals() error {
	if sig := t.nextSignal(t.thread); sig != 0 && t.actions[sig-1].handler == 0 {
		return fmt.Errorf("unsupported default disposition for guest signal %d", sig)
	}
	return nil
}

type signalFrame struct {
	active  *cpu.CPU  // 执行处理器的线程上下文
	saved   cpu.CPU   // 被中断的 CPU 状态，沿用共享指令预算
	mask    uint64    // 处理器返回后恢复的信号掩码
	addr    uint64    // 栈帧内 ucontext 的来宾地址
	context [304]byte // 用于识别尚不支持的来宾上下文改写
}

// x86-64 rt_sigframe 依次包含返回地址、ucontext 和 siginfo。保留栈顶的 128 字节红区。
func (t *Task) DeliverSignal(c *cpu.CPU) error {
	sig := t.nextSignal(t.thread)
	if sig == 0 {
		return nil
	}
	a := t.actions[sig-1]
	if t.frame != nil || a.flags&0x04000000 == 0 || a.restorer == 0 || a.handler <= 1 {
		return fmt.Errorf("unsupported guest signal frame for signal %d", sig)
	}
	mask := t.blocked
	if t.suspended {
		mask = t.savedMask
		complete(&c.Regs, -4) // EINTR
	}
	var raw [8 + 304 + 128]byte
	if c.Regs[cpu.RSP] < uint64(len(raw))+144 {
		return errors.New("guest signal stack underflow")
	}
	sp := (c.Regs[cpu.RSP]-128-uint64(len(raw)))&^15 - 8
	le := binary.LittleEndian
	le.PutUint64(raw[:], a.restorer)
	uc, info := raw[8:312], raw[312:]
	le.PutUint32(uc[24:], 2) // SS_DISABLE
	sc := uc[40:]
	for i, r := range [...]int{cpu.R8, cpu.R9, cpu.R10, cpu.R11, cpu.R12, cpu.R13, cpu.R14, cpu.R15,
		cpu.RDI, cpu.RSI, cpu.RBP, cpu.RBX, cpu.RDX, cpu.RAX, cpu.RCX, cpu.RSP} {
		le.PutUint64(sc[i*8:], c.Regs[r])
	}
	le.PutUint64(sc[128:], c.IP)
	le.PutUint64(sc[136:], c.Flags())
	le.PutUint16(sc[144:], 0x33)
	le.PutUint16(sc[150:], 0x2b)
	le.PutUint64(sc[168:], mask)
	le.PutUint64(uc[296:], mask)
	le.PutUint32(info, uint32(sig))
	source := t.inbox.info[sig-1]
	le.PutUint32(info[8:], uint32(source.code))
	le.PutUint32(info[16:], uint32(source.pid))
	le.PutUint32(info[20:], source.uid)
	le.PutUint32(info[24:], uint32(source.status))
	if err := t.Memory.Write(sp, raw[:]); err != nil {
		return fmt.Errorf("write guest signal frame: %w", err)
	}
	t.frame = &signalFrame{active: c, saved: *c, mask: mask, addr: sp + 8, context: [304]byte(uc)}
	t.inbox.pending &^= 1 << (sig - 1)
	t.suspended = false
	t.blocked |= a.mask
	if a.flags&0x40000000 == 0 { // SA_NODEFER
		t.blocked |= 1 << (sig - 1)
	}
	if a.flags&0x80000000 != 0 {
		t.actions[sig-1] = signalAction{}
	}
	c.IP, c.Regs[cpu.RSP] = a.handler, sp
	c.Regs[cpu.RAX], c.Regs[cpu.RDI], c.Regs[cpu.RSI], c.Regs[cpu.RDX] = 0, uint64(sig), sp+312, sp+8
	c.ClearDirection()
	return nil
}

func (t *Task) sigreturn(r *cpu.Registers) error {
	f := t.frame
	var context [304]byte
	if f == nil || r[cpu.RSP] != f.addr || t.Memory.Read(f.addr, context[:]) != nil {
		return errors.New("invalid guest signal return frame")
	}
	if context != f.context {
		return errors.New("modified guest signal context is unsupported")
	}
	*f.active = f.saved
	t.blocked, t.frame = f.mask, nil
	return nil
}

func (t *Task) sigpending(addr, size uint64) int64 {
	var b [8]byte
	if size > uint64(len(b)) {
		return einval
	}
	if t.inbox != nil {
		binary.LittleEndian.PutUint64(b[:], t.inbox.pending&t.blocked)
	}
	if t.Memory.Write(addr, b[:size]) != nil {
		return efault
	}
	return 0
}

// x86-64 内核 ABI 中处理器和恢复入口均为来宾地址。
type signalAction struct {
	handler  uint64 // 来宾处理器入口，0 为默认处理，1 为忽略
	flags    uint64 // rt_sigaction 保存的 SA_* 标志
	restorer uint64 // 调用 rt_sigreturn 的来宾恢复入口
	mask     uint64 // 处理器执行期间额外屏蔽的信号
}

func (t *Task) sigaction(sig int32, set, old, size uint64) int64 {
	if size != 8 || sig < 1 || sig > 64 || set != 0 && (sig == 9 || sig == 19) {
		return einval
	}
	prev := t.actions[sig-1]
	le := binary.LittleEndian
	var b [32]byte
	if set != 0 {
		if t.Memory.Read(set, b[:]) != nil {
			return efault
		}
		const actionFlags = 0xdc000007 // RESETHAND, NODEFER, RESTART, ONSTACK, RESTORER, SIGINFO, NOCLDWAIT, NOCLDSTOP
		t.actions[sig-1] = signalAction{
			handler: le.Uint64(b[:]), flags: le.Uint64(b[8:]) & actionFlags,
			restorer: le.Uint64(b[16:]), mask: le.Uint64(b[24:]) &^ unblockable,
		}
	}
	if old != 0 {
		le.PutUint64(b[:], prev.handler)
		le.PutUint64(b[8:], prev.flags)
		le.PutUint64(b[16:], prev.restorer)
		le.PutUint64(b[24:], prev.mask)
		if t.Memory.Write(old, b[:]) != nil {
			return efault
		}
	}
	return 0
}

func (t *Task) sigprocmask(how uint32, set, oldset, size uint64) int64 {
	var b [8]byte
	if size != uint64(len(b)) {
		return einval
	}
	old := t.blocked
	if set != 0 {
		if err := t.Memory.Read(set, b[:]); err != nil {
			return efault
		}
		mask := binary.LittleEndian.Uint64(b[:]) &^ unblockable
		switch how {
		case sigBlock:
			t.blocked |= mask
		case sigUnblock:
			t.blocked &^= mask
		case sigSetMask:
			t.blocked = mask
		default:
			return einval
		}
	}
	// Linux 先更新掩码，写回旧值失败时仍保留新掩码。
	if oldset != 0 {
		binary.LittleEndian.PutUint64(b[:], old)
		if err := t.Memory.Write(oldset, b[:]); err != nil {
			return efault
		}
	}
	return 0
}
