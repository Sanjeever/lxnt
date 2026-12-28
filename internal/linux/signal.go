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
	sigPipe     = 13
	sigIO       = 29
	sigChild    = 17
	siTimer     = -2
)

// 异步通知只保留所属进程的信号队列，避免延长整个地址空间的生命周期。
type signalQueue struct {
	pid     int32          // 接收异步通知的来宾进程
	pending uint64         // 尚未投递的信号位图
	info    [64]signalInfo // 按信号编号减一保存首次排队的信号来源
}

type signalInfo struct {
	code    int32  // siginfo 的信号产生原因
	pid     int32  // 发送者或已退出子进程的来宾 PID
	uid     uint32 // 对应进程的来宾用户编号
	status  int32  // SIGCHLD 携带的退出码
	timerID uint32 // SI_TIMER 的来宾计时器编号
	value   uint64 // SI_TIMER 的附加值
}

func (source signalInfo) encode(info []byte, sig int) {
	le := binary.LittleEndian
	le.PutUint32(info, uint32(sig))
	le.PutUint32(info[8:], uint32(source.code))
	if source.code == siTimer {
		le.PutUint32(info[16:], source.timerID)
		le.PutUint64(info[24:], source.value)
	} else {
		le.PutUint32(info[16:], uint32(source.pid))
		le.PutUint32(info[20:], source.uid)
		le.PutUint32(info[24:], uint32(source.status))
	}
}

type signalWait struct {
	mask uint64         // 系统调用入口处复制的信号集合
	regs *cpu.Registers // 保存 siginfo 地址并接收返回值
}

func (t *Task) sigtimedwait(r *cpu.Registers, args [6]uint64) {
	var raw [8]byte
	if args[3] != 8 {
		complete(r, einval)
		return
	}
	if t.Memory.Read(args[0], raw[:]) != nil {
		complete(r, efault)
		return
	}
	if args[2] != 0 {
		complete(r, enosys)
		return
	}
	w := &signalWait{mask: binary.LittleEndian.Uint64(raw[:]) &^ unblockable, regs: r}
	if !t.takeWaitSignal(t.thread, w) {
		t.sigWait = w
		t.trackWait()
	}
}

func (t *Task) takeWaitSignal(th *thread, w *signalWait) bool {
	q, sig := t.signalFor(th, w.mask)
	if sig == 0 {
		return false
	}
	// Linux 先出队再写 siginfo，写回失败时不重新排队。
	q.pending &^= 1 << (sig - 1)
	if addr := w.regs[cpu.RSI]; addr != 0 {
		var info [128]byte
		q.info[sig-1].encode(info[:], sig)
		if t.Memory.Write(addr, info[:]) != nil {
			complete(w.regs, efault)
			return true
		}
	}
	complete(w.regs, int64(sig))
	return true
}

func (th *thread) blocksOrWaits(sig int32) bool {
	bit := uint64(1) << (sig - 1)
	return th.blocked&bit != 0 || th.sigWait != nil && th.sigWait.mask&bit != 0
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
		// 默认处置尚未实现，所有活动线程都必须屏蔽或同步等待该信号。
		if len(target.threads) == 0 && !target.blocksOrWaits(sig) {
			return enosys
		}
		for _, th := range target.threads {
			if !th.blocksOrWaits(sig) {
				return enosys
			}
		}
	}
	target.queueSignal(int(sig), signalInfo{pid: t.pid, uid: t.uid})
	return 0
}

func (t *Task) findThread(tid int32) *thread {
	if t.tid == tid {
		return t.thread
	}
	for _, th := range t.threads {
		if th.tid == tid {
			return th
		}
	}
	return nil
}

func (t *Task) tgkill(pid, tid, sig int32) int64 {
	if pid <= 0 || tid <= 0 || sig < 0 || sig > 64 {
		return einval
	}
	if pid != t.pid {
		return enosys
	}
	target := t.findThread(tid)
	if target == nil {
		return -3
	}
	if sig == 0 || t.actions[sig-1].handler == 1 {
		return 0
	}
	if t.actions[sig-1].handler == 0 && !target.blocksOrWaits(sig) {
		return enosys
	}
	if target.directed == nil {
		target.directed = &signalQueue{pid: pid}
	}
	q := target.directed
	bit := uint64(1) << (sig - 1)
	if q.pending&bit != 0 {
		if sig >= 32 {
			return eagain
		}
		return 0
	}
	q.pending |= bit
	q.info[sig-1] = signalInfo{code: -6, pid: t.pid, uid: t.uid} // SI_TKILL
	return 0
}

func (t *Task) nextSignal(th *thread) int {
	// 屏蔽期间可通过 signalfd 读取 SIGCHLD，解除屏蔽后默认处置为忽略。
	const childBit = 1 << (sigChild - 1)
	if th.blocked&childBit == 0 && t.actions[sigChild-1].handler == 0 {
		if th.directed != nil {
			th.directed.pending &^= childBit
		}
		if t.inbox != nil {
			t.inbox.pending &^= childBit
		}
	}
	_, sig := t.signalFor(th, ^th.blocked)
	return sig
}

func (t *Task) signalFor(th *thread, mask uint64) (*signalQueue, int) {
	if sig := t.pendingSignal(th.directed, mask); sig != 0 {
		return th.directed, sig
	}
	return t.inbox, t.pendingSignal(t.inbox, mask)
}

func (t *Task) pendingSignal(q *signalQueue, mask uint64) int {
	if q == nil || q.pending == 0 {
		return 0
	}
	for {
		i := bits.TrailingZeros64(q.pending & mask)
		if i == 64 {
			return 0
		}
		if t.actions[i].handler != 1 {
			return i + 1
		}
		q.pending &^= 1 << i
	}
}

func (t *Task) checkSignals() error {
	if sig := t.nextSignal(t.thread); sig != 0 && t.actions[sig-1].handler == 0 {
		return fmt.Errorf("unsupported default disposition for guest signal %d", sig)
	}
	return nil
}

type alternateStack struct {
	base uint64 // 备用信号栈的来宾起始地址
	size uint64 // 栈区域字节数，零表示禁用
}

func (s alternateStack) active(sp uint64) bool {
	return sp > s.base && sp-s.base <= s.size
}

func (s alternateStack) encode(b []byte, sp uint64) {
	le := binary.LittleEndian
	le.PutUint64(b, s.base)
	le.PutUint64(b[16:], s.size)
	switch {
	case s.size == 0:
		le.PutUint32(b[8:], 2) // SS_DISABLE
	case s.active(sp):
		le.PutUint32(b[8:], 1) // SS_ONSTACK
	}
}

func (t *Task) sigaltstack(set, old, sp uint64) int64 {
	prev := t.altStack
	var buf [24]byte
	if set != 0 {
		if t.Memory.Read(set, buf[:]) != nil {
			return efault
		}
		if prev.active(sp) {
			return eperm
		}
		le := binary.LittleEndian
		switch le.Uint32(buf[8:]) {
		case 0, 1:
			next := alternateStack{le.Uint64(buf[:]), le.Uint64(buf[16:])}
			if next.size < 2048 {
				return enomem
			}
			t.altStack = next
		case 2:
			t.altStack = alternateStack{}
		default:
			return einval
		}
	}
	if old != 0 {
		clear(buf[:])
		prev.encode(buf[:], sp)
		if t.Memory.Write(old, buf[:]) != nil {
			return efault
		}
	}
	return 0
}

// 允许每个信号各嵌套一次的深度，也约束使用 SA_NODEFER 反复进入同一处理器的情况。
const maxSignalDepth = 64

type signalFrame struct {
	previous *signalFrame   // 同一线程中被中断的外层处理器
	depth    int            // 当前线程上尚未返回的信号帧数
	stack    alternateStack // 进入处理器前的备用栈配置
	active   *cpu.CPU       // 执行处理器的线程上下文
	saved    cpu.CPU        // 被中断的 CPU 状态，沿用共享指令预算
	mask     uint64         // 处理器返回后恢复的信号掩码
	addr     uint64         // 栈帧内 ucontext 的来宾地址
	context  [304]byte      // 用于识别尚不支持的来宾上下文改写
}

// x86-64 rt_sigframe 依次包含返回地址、ucontext 和 siginfo。保留栈顶的 128 字节红区。
func (t *Task) DeliverSignal(c *cpu.CPU) error {
	sig := t.nextSignal(t.thread)
	if sig == 0 {
		return nil
	}
	a := t.actions[sig-1]
	if a.flags&0x04000000 == 0 || a.restorer == 0 || a.handler <= 1 {
		return fmt.Errorf("unsupported guest signal frame for signal %d", sig)
	}
	depth := 1
	if t.frame != nil {
		depth = t.frame.depth + 1
		if depth > maxSignalDepth {
			return fmt.Errorf("guest signal nesting limit reached for signal %d", sig)
		}
	}
	var raw [8 + 304 + 128]byte
	top := c.Regs[cpu.RSP]
	onStack := t.altStack.active(top)
	if a.flags&0x08000000 != 0 && !onStack && t.altStack.size != 0 {
		top = t.altStack.base + t.altStack.size
		if top < t.altStack.base {
			return errors.New("guest alternate signal stack overflow")
		}
		onStack = true
	} else if top >= 128 {
		top -= 128
	} else {
		return errors.New("guest signal stack underflow")
	}
	if top < uint64(len(raw))+16 {
		return errors.New("guest signal stack underflow")
	}
	sp := (top-uint64(len(raw)))&^15 - 8
	if onStack && !t.altStack.active(sp) {
		return errors.New("guest alternate signal stack underflow")
	}
	f := &signalFrame{
		previous: t.frame, depth: depth, stack: t.altStack,
		active: c, saved: *c, mask: t.blocked, addr: sp + 8,
	}
	if t.suspended {
		f.mask = t.savedMask
		complete(&f.saved.Regs, -4) // EINTR
	}
	le := binary.LittleEndian
	le.PutUint64(raw[:], a.restorer)
	uc, info := raw[8:312], raw[312:]
	t.altStack.encode(uc[16:], c.Regs[cpu.RSP])
	sc := uc[40:]
	for i, r := range [...]int{cpu.R8, cpu.R9, cpu.R10, cpu.R11, cpu.R12, cpu.R13, cpu.R14, cpu.R15,
		cpu.RDI, cpu.RSI, cpu.RBP, cpu.RBX, cpu.RDX, cpu.RAX, cpu.RCX, cpu.RSP} {
		le.PutUint64(sc[i*8:], f.saved.Regs[r])
	}
	ip := c.IP
	if t.restartIO {
		// 阻塞前尚未写回 RAX，返回后重新执行两字节的 SYSCALL，重新检查描述符。
		ip -= 2
	}
	le.PutUint64(sc[128:], ip)
	le.PutUint64(sc[136:], c.Flags())
	le.PutUint16(sc[144:], 0x33)
	le.PutUint16(sc[150:], 0x2b)
	le.PutUint64(sc[168:], f.mask)
	le.PutUint64(uc[296:], f.mask)
	q := t.inbox
	if t.directed != nil && t.directed.pending&(1<<(sig-1)) != 0 {
		q = t.directed
	}
	q.info[sig-1].encode(info, sig)
	if err := t.Memory.Write(sp, raw[:]); err != nil {
		return fmt.Errorf("write guest signal frame: %w", err)
	}
	f.context = [304]byte(uc)
	t.frame = f
	t.restartIO = false
	q.pending &^= 1 << (sig - 1)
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
	// x86-64 ucontext 中的 mcontext 从偏移 40 开始，RSP 和 RIP 紧邻。
	// 恢复的是来宾地址，后续取指和栈访问仍由解释器检查权限。
	const spOffset = 40 + 15*8
	const ipOffset = spOffset + 8
	sp := binary.LittleEndian.Uint64(context[spOffset:])
	ip := binary.LittleEndian.Uint64(context[ipOffset:])
	copy(context[spOffset:ipOffset+8], f.context[spOffset:ipOffset+8])
	if context != f.context {
		return errors.New("modified guest signal context is unsupported")
	}
	*f.active = f.saved
	f.active.Regs[cpu.RSP], f.active.IP = sp, ip
	t.altStack = f.stack
	t.blocked, t.frame = f.mask, f.previous
	return nil
}

func (t *Task) sigpending(addr, size uint64) int64 {
	var b [8]byte
	if size > uint64(len(b)) {
		return einval
	}
	var pending uint64
	if t.inbox != nil {
		pending = t.inbox.pending
	}
	if t.directed != nil {
		pending |= t.directed.pending
	}
	binary.LittleEndian.PutUint64(b[:], pending&t.blocked)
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
