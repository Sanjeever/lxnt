package linux

import "encoding/binary"

type descriptor uint8

type fdEntry struct {
	kind    descriptor
	cloexec bool
	cursor  uint8
}

const (
	closedFD descriptor = iota
	stdinFD
	stdoutFD
	stderrFD
	rootFD
)

const (
	eisdir  = -21
	emfile  = -24
	enotdir = -20
	enotty  = -25
)

func (t *Task) descriptor(fd uint32) descriptor {
	if fd >= uint32(len(t.fds)) {
		return closedFD
	}
	return t.fds[fd].kind
}

func (t *Task) open(addr uint64, flags uint32) int64 {
	const (
		nonblock  = 0x800
		largefile = 0x8000
		directory = 0x10000
		cloexec   = 0x80000
	)
	if flags&^(3|nonblock|largefile|directory|cloexec) != 0 {
		return einval
	}
	if errno := t.lookup(addr); errno != 0 {
		return errno
	}
	if flags&3 != 0 {
		return eisdir
	}
	for fd := range t.fds {
		if t.fds[fd].kind == closedFD {
			t.fds[fd] = fdEntry{kind: rootFD, cloexec: flags&cloexec != 0}
			return int64(fd)
		}
	}
	return emfile
}

func (t *Task) close(fd uint32) int64 {
	if t.descriptor(fd) == closedFD {
		return ebadf
	}
	t.fds[fd] = fdEntry{}
	return 0
}

func (t *Task) fcntl(fd, cmd uint32, arg uint64) int64 {
	if t.descriptor(fd) == closedFD {
		return ebadf
	}
	switch cmd {
	case 1: // F_GETFD
		if t.fds[fd].cloexec {
			return 1
		}
	case 2: // F_SETFD
		t.fds[fd].cloexec = arg&1 != 0
	default:
		return einval
	}
	return 0
}

func (t *Task) getdents64(fd uint32, addr uint64, size uint32) int64 {
	switch t.descriptor(fd) {
	case closedFD:
		return ebadf
	case rootFD:
	default:
		return enotdir
	}
	// 空根目录的两个目录项指向同一 inode。d_off 表示下一项的位置。
	names := [...]string{".", ".."}
	entry := &t.fds[fd]
	var done uint32
	for int(entry.cursor) < len(names) {
		var record [24]byte
		if size-done < uint32(len(record)) {
			if done == 0 {
				return einval
			}
			break
		}
		binary.LittleEndian.PutUint64(record[:], 1)
		binary.LittleEndian.PutUint64(record[8:], uint64(entry.cursor)+1)
		binary.LittleEndian.PutUint16(record[16:], uint16(len(record)))
		record[18] = 4 // DT_DIR
		copy(record[19:], names[entry.cursor])
		if err := t.Memory.Write(addr+uint64(done), record[:]); err != nil {
			if done == 0 {
				return efault
			}
			break
		}
		done += uint32(len(record))
		entry.cursor++
	}
	return int64(done)
}
