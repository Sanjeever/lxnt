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
	epollEdge = 1 << 31
	eexist    = -17
	eventSize = 12 // x86-64 epoll_event 按紧凑格式排列。
)

type eventSet struct {
	refs, next int
	watches    []watch
}

type watch struct {
	file      *openFile // 注册时引用的打开文件
	fd        uint32    // 和打开文件一起标识注册项的来宾描述符
	events    uint16    // 监听的就绪事件掩码
	data      uint64    // 就绪时原样返回的来宾数据
	edge      bool      // 是否采用边沿触发
	delivered uint16    // 已交付且尚未重新就绪的事件
}

// 两次等待之间可能先耗尽再恢复就绪，按打开文件重置所有重复描述符的边沿。
func (f *openFile) drained(mask uint16) {
	for set := range f.watchedBy {
		for i := range set.watches {
			w := &set.watches[i]
			if w.file == f {
				w.delivered &^= mask
			}
		}
	}
}

// 同一打开文件的最后一个引用关闭时，移除所有关联注册。
func (f *openFile) ref(delta int) {
	if f.kind == signalFD {
		f.sigRefs += delta
		if f.sigRefs == 0 {
			f.unwatch()
		}
	}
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
	if file.pipe == nil && file.stream == nil && file.kind != signalFD {
		return enosys
	}
	var raw [eventSize]byte
	if op != epollDel && t.Memory.Read(addr, raw[:]) != nil {
		return efault
	}
	events := binary.LittleEndian.Uint32(raw[:])
	edge := events&epollEdge != 0
	if edge && (file.stream == nil || file.stream.rx == nil && file.stream.host == nil) {
		return enosys
	}
	if events&^(in|out|pollErr|hup|0x2000|epollEdge) != 0 {
		return enosys
	}
	i := slices.IndexFunc(set.watches, func(w watch) bool { return w.fd == fd && w.file == file })
	if op != epollAdd && i < 0 {
		return enoent
	}
	w := watch{file: file, fd: fd, events: uint16(events), data: binary.LittleEndian.Uint64(raw[4:]), edge: edge}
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
	sets    *fdSelection   // select 在等待前保存的三个描述符集合
	ppoll   []byte         // ppoll 在等待前保存的 pollfd 数组
	timeout uint64         // select、pselect6 和 ppoll 的剩余时间写回地址
	unit    time.Duration  // select 使用微秒，pselect6 和 ppoll 使用纳秒
	poll    bool           // 使用 pollfd 数组而非 epoll 实例
	fd      uint32         // 等待中的 epoll 描述符
	addr    uint64         // 结果数组的来宾地址
	count   int32          // 数组容量
	until   time.Time      // 等待截止时间，零值表示无限等待
	regs    *cpu.Registers // 返回等待结果的寄存器
}

func (t *Task) waitEvents(r *cpu.Registers, args [6]uint64) {
	fd, addr, count, timeout := uint32(args[0]), args[1], int32(args[2]), int32(args[3])
	n := t.epollWait(fd, addr, count, timeout)
	// 服务可由宿主随时取消。没有停止通道的调用仍限制定时等待，避免长期占用 CLI。
	if n != enosys || timeout == 0 || timeout > 30000 && t.Stop == nil {
		complete(r, n)
		return
	}
	t.parkEvents(&eventWait{fd: fd, addr: addr, count: count, regs: r}, timeout)
}

func (t *Task) parkEvents(wait *eventWait, timeout int32) {
	if timeout > 0 {
		wait.until = time.Now().Add(time.Duration(timeout) * time.Millisecond)
	}
	t.pollWait = wait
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
		w := &set.watches[i]
		ready := t.fileEvents(w.file, w.events)
		if w.edge {
			w.delivered &= ready
			ready &^= w.delivered
		}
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
		if w.edge {
			w.delivered |= ready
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
