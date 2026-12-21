package linux

import "encoding/binary"

func (t *Task) signalfd(fd int32, addr, size uint64, flags uint32) int64 {
	if size != 8 || flags&^(nonblockFlag|cloexecFlag) != 0 {
		return einval
	}
	var b [8]byte
	if t.Memory.Read(addr, b[:]) != nil {
		return efault
	}
	mask := binary.LittleEndian.Uint64(b[:]) &^ unblockable
	if fd == -1 {
		if flags&nonblockFlag == 0 {
			return enosys
		}
		return t.install(0, &openFile{kind: signalFD, flags: nonblockFlag | 2, sigMask: mask}, flags&cloexecFlag != 0)
	}
	switch t.descriptor(uint32(fd)) {
	case closedFD:
		return ebadf
	case signalFD:
		t.fds[fd].sigMask = mask
		return int64(fd)
	default:
		return einval
	}
}

// 描述符可由 fork 继承，但信号必须从读取方的线程和进程队列中选择。
func (t *Task) selectedSignal(mask uint64) (*signalQueue, int) {
	if sig := t.pendingSignal(t.directed, ^mask); sig != 0 {
		return t.directed, sig
	}
	return t.inbox, t.pendingSignal(t.inbox, ^mask)
}

func (t *Task) readSignals(f *openFile, addr, count uint64) int64 {
	const recordSize = 128
	if count < recordSize {
		return einval
	}
	var done uint64
	for count-done >= recordSize {
		q, sig := t.selectedSignal(f.sigMask)
		if sig == 0 {
			break
		}
		info := q.info[sig-1]
		// Linux 先出队再向用户缓冲区写入记录，写入失败不重新排队。
		q.pending &^= 1 << (sig - 1)
		var record [recordSize]byte
		le := binary.LittleEndian
		le.PutUint32(record[:], uint32(sig))
		le.PutUint32(record[8:], uint32(info.code))
		le.PutUint32(record[12:], uint32(info.pid))
		le.PutUint32(record[16:], info.uid)
		le.PutUint32(record[40:], uint32(info.status))
		if info.code == siTimer {
			le.PutUint32(record[24:], info.timerID)
			le.PutUint32(record[44:], uint32(info.value))
			le.PutUint64(record[48:], info.value)
		}
		if addr+done < addr || t.Memory.Write(addr+done, record[:]) != nil {
			if done == 0 {
				return efault
			}
			break
		}
		done += recordSize
	}
	if done == 0 {
		return eagain
	}
	return int64(done)
}
