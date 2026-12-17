package linux

import "encoding/binary"

const (
	sigBlock    = 0
	sigUnblock  = 1
	sigSetMask  = 2
	unblockable = 1<<(9-1) | 1<<(19-1) // SIGKILL、SIGSTOP
)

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
