package linux

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/Sanjeever/lxnt/internal/cpu"
)

// 每个线程单独保留信号掩码和等待状态。地址空间和描述符表属于整个进程。
type thread struct {
	uid           uint32         // 线程的来宾用户编号
	gid           uint32         // 线程的来宾主组编号
	groups        *[]uint32      // 升序且不可变的来宾附加组，更新时替换
	tid           int32          // 来宾线程编号
	threadCPU     time.Duration  // 本线程累计的来宾用户时间，exec 后保留
	parentSignal  int            // 创建本线程的父线程退出时向进程投递的信号
	clearChildTID uint64         // 线程退出时清零并唤醒等待者的来宾地址
	blocked       uint64         // 当前生效的信号掩码
	waiting       bool           // 正在等待 futex 唤醒
	waitRegs      *cpu.Registers // futex 等待结束时写回系统调用结果
	waitUntil     time.Time      // futex 的绝对截止时间，零值表示无限等待
	directed      *signalQueue   // 指定此线程的待处理信号
	sigWait       *signalWait    // 同步等待指定集合中的一个信号
	exited        bool           // 调度器可回收该线程的 CPU 上下文
	waitKey       futexKey       // 等待注册时的地址或共享存储标识
	pollWait      *eventWait     // 待完成的 poll 或 epoll 调用
	sleep         *sleepWait     // 等待相对休眠到期或信号中断
	childWait     *childWait     // 待完成的 wait4 调用
	pipeRead      *pipeReadWait  // 等待其他进程写入或关闭管道或 Unix 流
	pipeWrite     *pipeWriteWait // 等待其他进程读取或关闭管道
	acceptWait    *cpu.Registers // 单线程进程等待监听队列时保留原系统调用寄存器
	restartIO     bool           // 信号帧应从被中断且尚未完成传输的系统调用恢复
	frame         *signalFrame   // 当前信号处理器的返回状态
	altStack      alternateStack // 线程专属的备用信号栈
	suspended     bool           // 正在临时掩码下等待信号
	savedMask     uint64         // 进入 rt_sigsuspend 前的掩码
}

const MaxThreads = 40

func (t *Task) SetThreadLimit(limit int) error {
	if limit < 1 || limit > MaxThreads {
		return fmt.Errorf("thread limit must be between 1 and %d", MaxThreads)
	}
	t.threadLimit = limit
	return nil
}

const (
	childClearTID = 0x200000
	childSetTID   = 0x1000000
)

var ErrStopped = errors.New("guest execution stopped by host")

func (t *Task) TID() int32         { return t.tid }
func (t *Task) Threaded() bool     { return len(t.threads) > 1 }
func (t *Task) ThreadExited() bool { return t.exited }

// ChargeInstructions 每个解释器计费步计一个虚拟纳秒。系统调用处理和等待不消耗来宾 CPU 时间。
func (t *Task) ChargeInstructions(steps uint64) {
	elapsed := time.Duration(steps) * time.Nanosecond
	t.threadCPU += elapsed
	t.processCPU += elapsed
}

func (t *Task) clone(args [6]uint64) int64 {
	const (
		shared       = 0x100 | 0x200 | 0x400 | 0x800 | 0x10000 | 0x40000 // VM、FS、FILES、SIGHAND、THREAD、SYSVSEM
		setTLS       = 0x80000
		parentSetTID = 0x100000
		detached     = 0x400000
	)
	flags, stack, parent, child, tls := args[0], args[1], args[2], args[3], args[4]
	if t.SpawnThread == nil || flags&^(detached|parentSetTID|childClearTID) != shared|setTLS {
		return enosys
	}
	if stack == 0 || stack >= 1<<47 || tls >= 1<<47-4096 {
		return eperm
	}
	if max(1, len(t.threads)) >= t.threadLimit {
		return eagain
	}
	id := t.lastID + 1
	var b [4]byte
	binary.LittleEndian.PutUint32(b[:], uint32(id))
	if flags&parentSetTID != 0 && t.Memory.Write(parent, b[:]) != nil {
		return efault
	}
	if flags&childClearTID == 0 {
		child = 0
	}
	t.lastID = id
	if len(t.threads) == 0 {
		t.threads = append(t.threads, t.thread)
	}
	t.threads = append(t.threads, &thread{tid: id, clearChildTID: child, blocked: t.blocked, uid: t.uid, gid: t.gid, groups: t.groups})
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
	if t.tid == t.pid {
		t.notifyChildren()
	}
	t.exited = true
	t.threads = slices.Delete(t.threads, i, i+1)
	return nil
}

func (t *Task) trackWait() {
	if len(t.threads) == 0 {
		t.threads = []*thread{t.thread}
	}
}

// PollThread 不阻塞宿主。返回 0 表示本进程暂时没有可运行的线程。
func (t *Task) PollThread() (int32, time.Time, error) {
	if !t.alarm.IsZero() && !time.Now().Before(t.alarm) {
		t.alarm = time.Time{}
		t.queueSignal(14, signalInfo{code: 128}) // SIGALRM, SI_KERNEL
	}
	until := t.alarm
	if timer := t.timer; timer != nil && !timer.until.IsZero() {
		if !time.Now().Before(timer.until) {
			t.expireTimer(timer)
		} else if until.IsZero() || timer.until.Before(until) {
			until = timer.until
		}
	}
	if t.setChildTID != 0 {
		// 运行器已复制地址空间。必须在子进程第一次返回用户态之前写入。
		var b [4]byte
		binary.LittleEndian.PutUint32(b[:], uint32(t.tid))
		if err := t.Memory.Write(t.setChildTID, b[:]); err != nil {
			return 0, until, fmt.Errorf("set child TID for process %d: %w", t.pid, err)
		}
		t.setChildTID = 0
	}
	if t.vforkChild != nil {
		return 0, until, nil
	}
	if len(t.threads) == 0 && !t.waiting {
		return t.tid, until, t.checkSignals()
	}
	start := slices.Index(t.threads, t.thread) + 1
	blocked := false
	for i := range t.threads {
		next := t.threads[(start+i)%len(t.threads)]
		if w := next.sigWait; w != nil && t.takeWaitSignal(next, w) {
			next.sigWait = nil
		}
		sig := t.nextSignal(next)
		if w := next.sleep; w != nil {
			left := time.Until(w.until)
			if left <= 0 {
				complete(w.regs, 0)
			} else if sig != 0 {
				t.interruptSleep(w, left)
			} else {
				blocked = true
				if until.IsZero() || w.until.Before(until) {
					until = w.until
				}
				continue
			}
			next.sleep = nil
		}
		if next.waiting {
			switch {
			case next.futexExpired():
				next.finishFutex(etimedout)
			case sig != 0:
				next.finishFutex(-4) // EINTR
			default:
				if !next.waitUntil.IsZero() {
					blocked = true
					if until.IsZero() || next.waitUntil.Before(until) {
						until = next.waitUntil
					}
				} else if next.waitKey.shared != nil && len(t.processes) > 1 {
					blocked = true
				}
				continue
			}
		}
		if sig != 0 {
			if w := next.sigWait; w != nil {
				complete(w.regs, -4) // EINTR，集合外的信号交给来宾处理器。
				next.sigWait = nil
			}
			if p := next.pollWait; p != nil && p.ppoll == nil {
				t.eventRemaining(p)
				complete(p.regs, -4)
				next.pollWait = nil
			}
			if p := next.childWait; p != nil {
				complete(p.regs, -4)
				next.childWait = nil
			}
			if next.acceptWait != nil || next.pipeRead != nil || next.pipeWrite != nil {
				next.interruptIO(t.actions[sig-1].flags&0x10000000 != 0) // SA_RESTART
			}
		} else if next.suspended || next.sigWait != nil {
			blocked = true
			continue
		}
		if regs := next.acceptWait; regs != nil {
			// 多个子进程可共享监听器。队列仍有连接时才重试接收。
			if t.fds[uint32(regs[cpu.RDI])].stream.events(in) == 0 {
				blocked = true
				continue
			}
			n, err := t.handleSocket(decode(regs))
			if err != nil {
				return 0, until, err
			}
			if n == eagain {
				blocked = true
				continue
			}
			complete(regs, n)
			next.acceptWait = nil
		}
		if p := next.pipeRead; p != nil {
			if p.pipe.data.Len() == 0 && p.pipe.writers != 0 {
				blocked = true
				continue
			}
			// 保留套接字读空队列后重置 epoll 边沿的行为。
			n, err := t.read(uint32(p.regs[cpu.RDI]), p.addr, p.count)
			if err != nil {
				return 0, until, err
			}
			complete(p.regs, n)
			next.pipeRead = nil
		}
		if p := next.pipeWrite; p != nil {
			before := p.written
			n, err := t.advancePipeWrite(p)
			if err != nil {
				return 0, until, err
			}
			if n == eagain {
				blocked = true
				// 较早轮询过的读进程可能仍在等数据。仅在本轮实际写入时重新调度。
				if before != p.written {
					until = time.Now()
				}
				continue
			}
			complete(p.regs, n)
			next.pipeWrite = nil
		}
		if p := next.childWait; p != nil {
			n := t.wait4(p.pid, p.addr, 0, 0)
			if n == eagain {
				blocked = true
				continue
			}
			complete(p.regs, n)
			next.childWait = nil
		}
		if p := next.pollWait; p != nil {
			var n int64
			waiting := p.until.IsZero() || time.Now().Before(p.until)
			if p.sets != nil {
				n = t.selectReady(p, waiting)
			} else if p.ppoll != nil {
				// 同一调度点既有信号又有就绪描述符时，优先交付就绪事件。
				n = t.pollEntries(p.addr, p.ppoll, waiting && sig == 0)
				if n == 0 && sig != 0 {
					n = -4 // EINTR
				}
			} else if p.poll {
				n = t.poll(p.addr, uint32(p.count), 0)
			} else {
				n = t.epollWait(p.fd, p.addr, p.count, 0)
			}
			if n == 0 && waiting {
				blocked = true
				if !p.until.IsZero() && (until.IsZero() || p.until.Before(until)) {
					until = p.until
				}
				continue
			}
			if p.ppoll != nil {
				t.eventRemaining(p)
			}
			complete(p.regs, n)
			next.pollWait = nil
		}
		t.thread = next
		return next.tid, until, t.checkSignals()
	}
	if !blocked {
		return 0, until, errors.New("all guest threads are waiting on futexes")
	}
	return 0, until, nil
}

func (th *thread) interruptIO(restart bool) {
	regs := th.acceptWait
	th.acceptWait = nil
	if p := th.pipeRead; p != nil {
		regs, th.pipeRead = p.regs, nil
	}
	if p := th.pipeWrite; p != nil {
		regs, th.pipeWrite = p.regs, nil
		if p.written != 0 {
			complete(regs, p.written)
			return
		}
	}
	if restart {
		th.restartIO = true
	} else {
		complete(regs, -4) // EINTR
	}
}

func (t *Task) WaitForEvent(until time.Time) error {
	var notify <-chan struct{}
	if t.Ingress != nil {
		notify = t.Ingress.Notify
	}
	var deadline <-chan time.Time
	if !until.IsZero() {
		timer := time.NewTimer(time.Until(until))
		defer timer.Stop()
		deadline = timer.C
	} else if notify == nil && t.Stop == nil && t.Signals == nil {
		return errors.New("no guest task can wake a blocked wait")
	}
	select {
	case sig := <-t.Signals:
		t.QueueSignal(sig)
	case <-t.Stop:
		return ErrStopped
	case <-notify:
	case <-deadline:
	}
	return nil
}

func (t *Task) NextThread() (int32, error) {
	for {
		id, until, err := t.PollThread()
		if id != 0 || err != nil {
			return id, err
		}
		if err := t.WaitForEvent(until); err != nil {
			return 0, err
		}
	}
}

type futexKey struct {
	addr    uint64 // 进程内键使用来宾虚拟地址
	private bool   // FUTEX_PRIVATE_FLAG 与普通等待互不匹配
	shared  *byte  // 共享映射按字的实际存储位置匹配，不解引用
}

func (t *Task) futexKey(addr uint64, private bool) futexKey {
	if !private {
		if word := t.Memory.SharedWord(addr); word != nil {
			return futexKey{shared: word}
		}
	}
	return futexKey{addr: addr, private: private}
}

const etimedout = -110

func (th *thread) futexExpired() bool {
	return !th.waitUntil.IsZero() && !time.Now().Before(th.waitUntil)
}

func (th *thread) finishFutex(result int64) {
	if th.waitRegs != nil {
		complete(th.waitRegs, result)
	}
	th.waiting, th.waitKey, th.waitUntil, th.waitRegs = false, futexKey{}, time.Time{}, nil
}

func (t *Task) futex(args [6]uint64) int64 {
	addr, op, value := args[0], uint32(args[1]), uint32(args[2])
	if addr%4 != 0 {
		return einval
	}
	private := op&128 != 0
	switch op &^ 128 {
	case 9, 9 | 256: // FUTEX_WAIT_BITSET，可选 FUTEX_CLOCK_REALTIME
		// 普通 FUTEX_WAKE 匹配所有非零掩码。
		if uint32(args[5]) == 0 {
			return einval
		}
		fallthrough
	case 0: // FUTEX_WAIT
		var until time.Time
		if args[3] != 0 {
			if op&^256 != 9|128 || uint32(args[5]) != 0xffffffff {
				return enosys
			}
			var raw [16]byte
			if t.Memory.Read(args[3], raw[:]) != nil {
				return efault
			}
			sec, ns := binary.LittleEndian.Uint64(raw[:]), binary.LittleEndian.Uint64(raw[8:])
			if int64(sec) < 0 || ns >= 1e9 {
				return einval
			}
			if sec > (math.MaxInt64-ns)/1e9 {
				return enosys
			}
			if op&256 != 0 {
				until = time.Unix(int64(sec), int64(ns))
			} else {
				// 与 clock_gettime(CLOCK_MONOTONIC) 共用原点。
				until = t.rootCreated.Add(time.Duration(sec*1e9 + ns))
			}
		}
		var b [4]byte
		if t.Memory.Read(addr, b[:]) != nil {
			return efault
		}
		if binary.LittleEndian.Uint32(b[:]) != value {
			return eagain
		}
		if !until.IsZero() {
			left := time.Until(until)
			if left <= 0 {
				return etimedout
			}
			if left > 30*time.Second && t.Stop == nil {
				return enosys
			}
		}
		t.waiting, t.waitKey, t.waitUntil = true, t.futexKey(addr, private), until
		t.trackWait()
		return 0
	case 1: // FUTEX_WAKE
		return t.wake(addr, private, value)
	default:
		return enosys
	}
}

func (t *Task) wake(addr uint64, private bool, limit uint32) int64 {
	key := t.futexKey(addr, private)
	n := t.wakeThreads(key, limit)
	if key.shared != nil {
		for _, p := range t.processes {
			if n == limit {
				break
			}
			if p != t {
				n += p.wakeThreads(key, limit-n)
			}
		}
	}
	return int64(n)
}

func (t *Task) wakeThreads(key futexKey, limit uint32) uint32 {
	var n uint32
	for _, th := range t.threads {
		if n == limit {
			break
		}
		if th.waiting && th.waitKey == key {
			// 当前线程可能一直运行到截止时间之后，尚未轮到等待者检查超时。
			if th.futexExpired() {
				th.finishFutex(etimedout)
				continue
			}
			th.finishFutex(0)
			n++
		}
	}
	return n
}
