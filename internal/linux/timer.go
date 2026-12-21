package linux

import (
	"encoding/binary"
	"time"
)

func (t *Task) AlarmArmed() bool { return !t.alarm.IsZero() }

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
