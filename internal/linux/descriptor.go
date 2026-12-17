package linux

type descriptor uint8

const (
	closedFD descriptor = iota
	stdinFD
	stdoutFD
	stderrFD
	rootFD
)

const (
	eisdir = -21
	emfile = -24
)

func (t *Task) descriptor(fd uint32) descriptor {
	if fd >= uint32(len(t.fds)) {
		return closedFD
	}
	return t.fds[fd]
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
	for fd, kind := range t.fds {
		if kind == closedFD {
			t.fds[fd] = rootFD
			return int64(fd)
		}
	}
	return emfile
}

func (t *Task) close(fd uint32) int64 {
	if t.descriptor(fd) == closedFD {
		return ebadf
	}
	t.fds[fd] = closedFD
	return 0
}
