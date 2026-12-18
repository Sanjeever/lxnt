package linux

import "encoding/binary"

type descriptor uint8

type File struct {
	Name string
	Data []byte
}

type fdEntry struct {
	kind    descriptor
	cloexec bool
	node    uint16
	cursor  uint32
	flags   uint32
}

const (
	closedFD descriptor = iota
	stdinFD
	stdoutFD
	stderrFD
	rootFD
	fileFD
)

const (
	eacces  = -13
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
	node, errno := t.lookup(addr)
	if errno != 0 {
		return errno
	}
	kind := rootFD
	if node != 0 {
		if flags&directory != 0 {
			return enotdir
		}
		if flags&3 != 0 {
			return eacces
		}
		kind = fileFD
	} else if flags&3 != 0 {
		return eisdir
	}
	for fd := range t.fds {
		if t.fds[fd].kind == closedFD {
			t.fds[fd] = fdEntry{kind: kind, node: node, cloexec: flags&cloexec != 0, flags: flags&^cloexec | largefile}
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
	case 3: // F_GETFL
		return int64(t.fds[fd].flags)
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
	entry := &t.fds[fd]
	var done uint32
	for int(entry.cursor) < len(t.Files)+2 {
		name, ino, kind := ".", uint64(1), byte(4)
		if entry.cursor == 1 {
			name = ".."
		}
		if entry.cursor >= 2 {
			name = t.Files[entry.cursor-2].Name
			ino, kind = uint64(entry.cursor), 8
		}
		record := t.buf[:(20+len(name)+7)&^7]
		if size-done < uint32(len(record)) {
			if done == 0 {
				return einval
			}
			break
		}
		clear(record)
		binary.LittleEndian.PutUint64(record, ino)
		binary.LittleEndian.PutUint64(record[8:], uint64(entry.cursor)+1)
		binary.LittleEndian.PutUint16(record[16:], uint16(len(record)))
		record[18] = kind
		copy(record[19:], name)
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
