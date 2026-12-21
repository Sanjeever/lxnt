package linux

import (
	"encoding/binary"
	"time"

	"github.com/Sanjeever/lxnt/internal/cpu"
)

type sleepWait struct {
	until  time.Time      // 相对休眠在宿主单调时钟上的截止时间
	remain uint64         // 被信号中断时接收剩余时间的来宾地址
	regs   *cpu.Registers // 恢复执行时写回系统调用结果
}

func (t *Task) clockNanosleep(r *cpu.Registers, args [6]uint64) {
	// CLOCK_REALTIME 和 CLOCK_MONOTONIC 的相对休眠都不受墙上时钟调整影响。
	if uint32(args[0]) > 1 || uint32(args[1]) != 0 {
		complete(r, enosys)
		return
	}
	var raw [16]byte
	if t.Memory.Read(args[2], raw[:]) != nil {
		complete(r, efault)
		return
	}
	sec, ns := binary.LittleEndian.Uint64(raw[:]), binary.LittleEndian.Uint64(raw[8:])
	if int64(sec) < 0 || ns >= 1e9 {
		complete(r, einval)
		return
	}
	if sec > 30 || sec == 30 && ns != 0 {
		complete(r, enosys)
		return
	}
	if sec == 0 && ns == 0 {
		complete(r, 0)
		return
	}
	t.trackWait()
	t.sleep = &sleepWait{time.Now().Add(time.Duration(sec)*time.Second + time.Duration(ns)), args[3], r}
}

func (t *Task) interruptSleep(w *sleepWait, left time.Duration) {
	if w.remain != 0 {
		var raw [16]byte
		binary.LittleEndian.PutUint64(raw[:], uint64(left/time.Second))
		binary.LittleEndian.PutUint64(raw[8:], uint64(left%time.Second))
		if t.Memory.Write(w.remain, raw[:]) != nil {
			complete(w.regs, efault)
			return
		}
	}
	complete(w.regs, -4) // EINTR，即使设置 SA_RESTART 也不重启休眠。
}

func (t *Task) AlarmArmed() bool {
	return !t.alarm.IsZero() || t.timer != nil && !t.timer.until.IsZero()
}

// 一个来宾进程可持有一个单次 CLOCK_BOOTTIME 计时器，独立于 ITIMER_REAL。
type threadTimer struct {
	id     uint32    // 进程内的计时器编号
	target *thread   // SIGEV_THREAD_ID 指定的来宾线程
	sig    int       // 到期信号编号
	value  uint64    // 交给信号处理器的来宾 sigval
	until  time.Time // 未启用时为零值
}

func (t *Task) timerCreate(clock int32, event, out uint64) int64 {
	if clock != 7 || event == 0 {
		return enosys
	}
	var raw [64]byte
	if t.Memory.Read(event, raw[:]) != nil {
		return efault
	}
	le := binary.LittleEndian
	if le.Uint32(raw[12:]) != 4 { // SIGEV_THREAD_ID
		return enosys
	}
	sig := int(le.Uint32(raw[8:]))
	target := t.findThread(int32(le.Uint32(raw[16:])))
	if sig < 1 || sig > 64 || target == nil {
		return einval
	}
	if t.timer != nil {
		return eagain
	}
	var id [4]byte
	le.PutUint32(id[:], t.nextTimer)
	if t.Memory.Write(out, id[:]) != nil {
		return efault
	}
	t.timer = &threadTimer{id: t.nextTimer, target: target, sig: sig, value: le.Uint64(raw[:])}
	t.nextTimer++
	return 0
}

func (t *Task) timerSettime(id, flags uint32, set, old uint64) int64 {
	if t.timer == nil || t.timer.id != id {
		return einval
	}
	if flags != 0 {
		return enosys
	}
	var raw [32]byte
	if set == 0 || t.Memory.Read(set, raw[:]) != nil {
		return efault
	}
	le := binary.LittleEndian
	sec, ns := le.Uint64(raw[16:]), le.Uint64(raw[24:])
	if int64(le.Uint64(raw[:])) < 0 || le.Uint64(raw[8:]) >= 1e9 || int64(sec) < 0 || ns >= 1e9 {
		return einval
	}
	limit := uint64(30)
	if t.Stop != nil {
		limit = 600
	}
	if [16]byte(raw[:16]) != [16]byte{} || sec > limit || sec == limit && ns != 0 {
		return enosys
	}
	now, previous := time.Now(), t.timer.until
	t.timer.until = time.Time{}
	if sec != 0 || ns != 0 {
		t.timer.until = now.Add(time.Duration(sec)*time.Second + time.Duration(ns))
	}
	if old != 0 {
		clear(raw[:])
		left := max(previous.Sub(now), 0)
		le.PutUint64(raw[16:], uint64(left/time.Second))
		le.PutUint64(raw[24:], uint64(left%time.Second))
		if t.Memory.Write(old, raw[:]) != nil {
			return efault
		}
	}
	return 0
}

func (t *Task) expireTimer(timer *threadTimer) {
	timer.until = time.Time{}
	th := timer.target
	if th.exited || t.actions[timer.sig-1].handler == 1 {
		return
	}
	if th.directed == nil {
		th.directed = &signalQueue{pid: t.pid}
	}
	bit := uint64(1) << (timer.sig - 1)
	if th.directed.pending&bit == 0 {
		th.directed.info[timer.sig-1] = signalInfo{code: siTimer, timerID: timer.id, value: timer.value}
		th.directed.pending |= bit
	}
}

// 单次 ITIMER_REAL 由调度器投递，不注册宿主信号，也不为每个进程创建定时线程。
func (t *Task) setitimer(which int32, set, old uint64) int64 {
	switch which {
	case 0:
	case 1, 2:
		return enosys
	default:
		return einval
	}
	var raw [32]byte
	if set != 0 && t.Memory.Read(set, raw[:]) != nil {
		return efault
	}
	le := binary.LittleEndian
	interval, usec := le.Uint64(raw[:]), le.Uint64(raw[8:])
	seconds, micros := le.Uint64(raw[16:]), le.Uint64(raw[24:])
	if int64(interval) < 0 || usec >= 1000000 || int64(seconds) < 0 || micros >= 1000000 {
		return einval
	}
	limit := uint64(30)
	if t.Stop != nil {
		limit = 60
	}
	if interval != 0 || usec != 0 || seconds > limit || seconds == limit && micros != 0 {
		return enosys
	}
	now, previous := time.Now(), t.alarm
	t.alarm = time.Time{}
	if seconds != 0 || micros != 0 {
		t.alarm = now.Add(time.Duration(seconds)*time.Second + time.Duration(micros)*time.Microsecond)
	}
	if old != 0 {
		clear(raw[:])
		if previous.After(now) {
			left := previous.Sub(now)
			le.PutUint64(raw[16:], uint64(left/time.Second))
			le.PutUint64(raw[24:], uint64(left%time.Second/time.Microsecond))
		}
		if t.Memory.Write(old, raw[:]) != nil {
			return efault
		}
	}
	return 0
}
