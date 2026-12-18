package linux

import (
	"encoding/binary"
	"slices"
	"time"

	"github.com/Sanjeever/lxnt/internal/cpu"
)

const (
	epollAdd  = 1
	epollDel  = 2
	epollMod  = 3
	eexist    = -17
	eventSize = 12 // x86-64 epoll_event 按紧凑格式排列。
)

type eventSet struct {
	refs, next int
	watches    []watch
}

type watch struct {
	file   *openFile
	fd     uint32
	events uint16
	data   uint64
}

// 同一打开文件的最后一个引用关闭时，移除所有关联注册。
func (f *openFile) ref(delta int) {
	if f.stream != nil {
		f.stream.ref(delta)
		if f.stream.refs == 0 {
			f.unwatch()
		}
	}
	if p := f.pipe; p != nil {
		p.ref(f.kind, delta)
		if f.kind == pipeReadFD && p.readers == 0 || f.kind == pipeWriteFD && p.writers == 0 {
			f.unwatch()
		}
	}
	if set := f.epoll; set != nil {
		set.refs += delta
		if set.refs == 0 {
			for _, w := range set.watches {
				delete(w.file.watchedBy, set)
			}
		}
	}
}

func (f *openFile) unwatch() {
	for set := range f.watchedBy {
		set.watches = slices.DeleteFunc(set.watches, func(w watch) bool { return w.file == f })
	}
	f.watchedBy = nil
}

func (t *Task) epollCreate(flags uint32) int64 {
	const cloexec = 0x80000
	if flags&^cloexec != 0 {
		return einval
	}
	return t.install(0, &openFile{kind: epollFD, flags: 2, epoll: new(eventSet)}, flags != 0)
}

func (t *Task) epollCtl(epfd, op, fd uint32, addr uint64) int64 {
	if t.descriptor(epfd) == closedFD || t.descriptor(fd) == closedFD {
		return ebadf
	}
	set := t.fds[epfd].epoll
	file := t.fds[fd].openFile
	if set == nil || file.epoll == set || op < epollAdd || op > epollMod {
		return einval
	}
	if file.kind == fileFD || file.kind == rootFD {
		return eperm
	}
	if file.pipe == nil && file.stream == nil {
		return enosys
	}
	var raw [eventSize]byte
	if op != epollDel && t.Memory.Read(addr, raw[:]) != nil {
		return efault
	}
	events := binary.LittleEndian.Uint32(raw[:])
	if events&^(in|out|pollErr|hup|0x2000) != 0 {
		return enosys
	}
	i := slices.IndexFunc(set.watches, func(w watch) bool { return w.fd == fd && w.file == file })
	if op != epollAdd && i < 0 {
		return enoent
	}
	w := watch{file, fd, uint16(events), binary.LittleEndian.Uint64(raw[4:])}
	switch op {
	case epollAdd:
		if i >= 0 {
			return eexist
		}
		if len(set.watches) >= maxFDs {
			return enospc
		}
		if file.watchedBy == nil {
			file.watchedBy = make(map[*eventSet]struct{})
		}
		file.watchedBy[set] = struct{}{}
		set.watches = append(set.watches, w)
	case epollMod:
		set.watches[i] = w
	case epollDel:
		set.watches = slices.Delete(set.watches, i, i+1)
		if !slices.ContainsFunc(set.watches, func(w watch) bool { return w.file == file }) {
			delete(file.watchedBy, set)
		}
	}
	return 0
}

type eventWait struct {
	fd    uint32
	addr  uint64
	count int32
	until time.Time
	regs  *cpu.Registers
}

func (t *Task) waitEvents(r *cpu.Registers, args [6]uint64) {
	fd, addr, count, timeout := uint32(args[0]), args[1], int32(args[2]), int32(args[3])
	n := t.epollWait(fd, addr, count, timeout)
	if n != enosys || timeout == 0 || timeout > 30000 {
		complete(r, n)
		return
	}
	var until time.Time
	if timeout > 0 {
		until = time.Now().Add(time.Duration(timeout) * time.Millisecond)
	}
	t.pollWait = &eventWait{fd, addr, count, until, r}
	t.trackWait()
}

func (t *Task) epollWait(fd uint32, addr uint64, maxEvents, timeout int32) int64 {
	if t.descriptor(fd) == closedFD {
		return ebadf
	}
	set := t.fds[fd].epoll
	if set == nil || maxEvents <= 0 || maxEvents > (1<<31-1)/eventSize {
		return einval
	}
	var raw [eventSize]byte
	var count int32
	n := len(set.watches)
	start := set.next
	for j := 0; j < n && count < maxEvents; j++ {
		i := (start + j) % n
		w := set.watches[i]
		ready := w.file.events(w.events)
		if ready == 0 {
			continue
		}
		binary.LittleEndian.PutUint32(raw[:], uint32(ready))
		binary.LittleEndian.PutUint64(raw[4:], w.data)
		if err := t.Memory.Write(addr, raw[:]); err != nil {
			if count == 0 {
				return efault
			}
			break
		}
		addr += eventSize
		count++
		set.next = i + 1
	}
	if count == 0 && timeout != 0 {
		return enosys
	}
	return int64(count)
}
