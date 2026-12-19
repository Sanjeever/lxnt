package linux

import (
	"encoding/binary"
	"math"
)

type recordLock struct {
	node  uint16 // 可写来宾文件节点，解除链接后仍有效
	pid   int32  // 拥有锁的来宾进程编号
	write bool   // 写锁与其他进程的任何重叠锁互斥
	start uint64 // 首字节偏移
	end   uint64 // 末字节之后的偏移，零长度请求覆盖到最大偏移
}

func (t *Task) setLock(f *openFile, cmd uint32, addr uint64) int64 {
	const (
		readLock   = 0
		writeLock  = 1
		unlock     = 2
		maxRecords = 1024
	)
	if f.kind != fileFD || !t.Files[f.node-1].Created {
		return enosys
	}
	var b [32]byte
	if t.Memory.Read(addr, b[:]) != nil {
		return efault
	}
	le := binary.LittleEndian
	kind := le.Uint16(b[:])
	start, length := le.Uint64(b[8:]), le.Uint64(b[16:])
	if kind > unlock || start > math.MaxInt64 {
		return einval
	}
	if le.Uint16(b[2:]) != 0 || length > math.MaxInt64 {
		return enosys
	}
	if kind == readLock && f.flags&3 == 1 || kind == writeLock && f.flags&3 == 0 {
		return ebadf
	}
	end := uint64(1) << 63
	if length != 0 {
		if length > end-start {
			return -75
		} // EOVERFLOW
		end = start + length
	}
	// 成功前保留原锁表。改锁和解锁只替换请求范围，保留两侧的原有锁。
	next := make([]recordLock, 0, len(t.locks)+2)
	for _, l := range t.locks {
		if l.node != f.node || l.end <= start || l.start >= end {
			next = append(next, l)
			continue
		}
		if l.pid != t.pid {
			if kind != unlock && (l.write || kind == writeLock) {
				if cmd == 7 {
					return enosys
				} // 不支持阻塞等待其他进程释放锁。
				return eagain
			}
			next = append(next, l)
			continue
		}
		if l.start < start {
			left := l
			left.end = start
			next = append(next, left)
		}
		if end < l.end {
			l.start = end
			next = append(next, l)
		}
	}
	if kind != unlock {
		next = append(next, recordLock{f.node, t.pid, kind == writeLock, start, end})
	}
	if len(next) > maxRecords {
		return -37
	} // ENOLCK
	t.locks = next
	return 0
}
