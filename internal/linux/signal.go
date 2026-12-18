package linux

import "encoding/binary"

const (
	sigBlock    = 0
	sigUnblock  = 1
	sigSetMask  = 2
	unblockable = 1<<(9-1) | 1<<(19-1) // SIGKILL、SIGSTOP
)

// x86-64 内核 ABI 中处理器和恢复入口均为来宾地址。
type signalAction struct {
	handler, flags, restorer, mask uint64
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
