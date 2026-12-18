package linux

import "encoding/binary"

type descriptor uint8

type File struct {
	Name string
	Data []byte
}

type fdEntry struct {
	*openFile
	cloexec bool
}

// 复制描述符时共享打开文件的偏移和状态，FD_CLOEXEC 仍由各描述符持有。
type openFile struct {
	kind    descriptor
	node    uint16
	cursor  uint32
	flags   uint32
	pipe    *pipe
	readErr error
}

const (
	closedFD descriptor = iota
	stdinFD
	stdoutFD
	stderrFD
	rootFD
	fileFD
	pipeReadFD
	pipeWriteFD
)

const (
	eacces  = -13
	eisdir  = -21
	emfile  = -24
	enotdir = -20
	enotty  = -25
)

func (t *Task) descriptor(fd uint32) descriptor {
	if fd >= uint32(len(t.fds)) || t.fds[fd].openFile == nil {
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
	file := &openFile{kind: kind, node: node, flags: flags&^cloexec | largefile}
	return t.install(0, file, flags&cloexec != 0)
}

func (t *Task) install(minFD uint32, file *openFile, cloexec bool) int64 {
	for fd := minFD; fd < uint32(len(t.fds)); fd++ {
		if t.fds[fd].openFile == nil {
			t.setFD(fd, fdEntry{file, cloexec})
			return int64(fd)
		}
	}
	return emfile
}

func (t *Task) setFD(fd uint32, entry fdEntry) {
	if old := t.fds[fd].openFile; old != nil && old.pipe != nil {
		old.pipe.ref(old.kind, -1)
	}
	t.fds[fd] = entry
	if entry.openFile != nil && entry.pipe != nil {
		entry.pipe.ref(entry.kind, 1)
	}
}

func (t *Task) dup2(old, newFD uint32) int64 {
	if t.descriptor(old) == closedFD || newFD >= uint32(len(t.fds)) {
		return ebadf
	}
	if old != newFD {
		t.setFD(newFD, fdEntry{openFile: t.fds[old].openFile})
	}
	return int64(newFD)
}

func (t *Task) close(fd uint32) int64 {
	if t.descriptor(fd) == closedFD {
		return ebadf
	}
	t.setFD(fd, fdEntry{})
	return 0
}

func (t *Task) fcntl(fd, cmd uint32, arg uint64) int64 {
	if t.descriptor(fd) == closedFD {
		return ebadf
	}
	switch cmd {
	case 0, 1030: // F_DUPFD, F_DUPFD_CLOEXEC
		if uint32(arg) >= uint32(len(t.fds)) {
			return einval
		}
		return t.install(uint32(arg), t.fds[fd].openFile, cmd == 1030)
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
