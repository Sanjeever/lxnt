package linux

import (
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
	"time"
)

// 每个线程单独保留信号掩码和等待状态。地址空间和描述符表属于整个进程。
type thread struct {
	tid           int32
	clearChildTID uint64
	blocked       uint64
	waiting       bool
	exited        bool
	waitAddr      uint64
	private       bool
	pollWait      *eventWait
}

const maxThreads = 16

var ErrStopped = errors.New("guest execution stopped by host")

func (t *Task) TID() int32         { return t.tid }
func (t *Task) Threaded() bool     { return len(t.threads) > 1 }
func (t *Task) ThreadExited() bool { return t.exited }

func (t *Task) clone(args [6]uint64) int64 {
	const (
		shared        = 0x100 | 0x200 | 0x400 | 0x800 | 0x10000 | 0x40000 // VM、FS、FILES、SIGHAND、THREAD、SYSVSEM
		setTLS        = 0x80000
		parentSetTID  = 0x100000
		childClearTID = 0x200000
		detached      = 0x400000
	)
	flags, stack, parent, child, tls := args[0], args[1], args[2], args[3], args[4]
	if t.SpawnThread == nil || flags&^detached != shared|setTLS|parentSetTID|childClearTID {
		return enosys
	}
	if stack == 0 || stack >= 1<<47 || tls >= 1<<47-4096 {
		return eperm
	}
	if len(t.threads) >= maxThreads {
		return eagain
	}
	id := t.lastID + 1
	var b [4]byte
	binary.LittleEndian.PutUint32(b[:], uint32(id))
	if t.Memory.Write(parent, b[:]) != nil {
		return efault
	}
	t.lastID = id
	if len(t.threads) == 0 {
		t.threads = append(t.threads, t.thread)
	}
	t.threads = append(t.threads, &thread{tid: id, clearChildTID: child, blocked: t.blocked})
	t.SpawnThread(id, stack, tls)
	return int64(id)
}

func (t *Task) exitThread() error {
	if t.clearChildTID != 0 {
		if err := t.Memory.Write(t.clearChildTID, make([]byte, 4)); err != nil {
			return fmt.Errorf("clear child TID for thread %d: %w", t.tid, err)
		}
		t.wake(t.clearChildTID, false, 1)
	}
	i := slices.Index(t.threads, t.thread)
	t.exited = true
	t.threads = slices.Delete(t.threads, i, i+1)
	return nil
}

// NextThread 轮转至下一个可执行线程。所有线程都在等待时不伪造唤醒。
func (t *Task) NextThread() (int32, error) {
	if len(t.threads) == 0 && !t.waiting {
		return t.tid, t.checkSignals()
	}
	start := slices.Index(t.threads, t.thread) + 1
	for {
		var until time.Time
		for i := range t.threads {
			next := t.threads[(start+i)%len(t.threads)]
			if next.waiting {
				continue
			}
			if p := next.pollWait; p != nil {
				n := t.epollWait(p.fd, p.addr, p.count, 0)
				if n == 0 && time.Now().Before(p.until) {
					if until.IsZero() || p.until.Before(until) {
						until = p.until
					}
					continue
				}
				complete(p.regs, n)
				next.pollWait = nil
			}
			t.thread = next
			return next.tid, t.checkSignals()
		}
		if until.IsZero() {
			return 0, errors.New("all guest threads are waiting on futexes")
		}
		var notify <-chan struct{}
		if t.Ingress != nil {
			notify = t.Ingress.Notify
		}
		timer := time.NewTimer(time.Until(until))
		select {
		case <-t.Stop:
			timer.Stop()
			return 0, ErrStopped
		case <-notify:
			timer.Stop()
		case <-timer.C:
		}
	}
}

func (t *Task) futex(args [6]uint64) int64 {
	addr, op, value := args[0], uint32(args[1]), uint32(args[2])
	if addr%4 != 0 {
		return einval
	}
	private := op&128 != 0
	switch op &^ 128 {
	case 0: // FUTEX_WAIT
		if args[3] != 0 {
			return enosys
		}
		var b [4]byte
		if t.Memory.Read(addr, b[:]) != nil {
			return efault
		}
		if binary.LittleEndian.Uint32(b[:]) != value {
			return eagain
		}
		t.waiting, t.waitAddr, t.private = true, addr, private
		return 0
	case 1: // FUTEX_WAKE
		return t.wake(addr, private, value)
	default:
		return enosys
	}
}

func (t *Task) wake(addr uint64, private bool, limit uint32) int64 {
	var n uint32
	for _, th := range t.threads {
		if n == limit {
			break
		}
		if th.waiting && th.waitAddr == addr && th.private == private {
			th.waiting = false
			n++
		}
	}
	return int64(n)
}
