package linux

import (
	"encoding/binary"
	"math"
	"math/bits"
	"slices"
	"time"

	"github.com/Sanjeever/lxnt/internal/cpu"
)

type fdSelection struct {
	addr [3]uint64           // readfds、writefds 和 exceptfds 的来宾地址
	sets [3][maxFDs / 8]byte // 初始请求位图，等待期间保持不变
}

func (t *Task) eventDeadline(w *eventWait, allowLong bool) int64 {
	if w.timeout == 0 {
		return 0
	}
	var tv [16]byte
	if t.Memory.Read(w.timeout, tv[:]) != nil {
		return efault
	}
	sec, sub := binary.LittleEndian.Uint64(tv[:]), binary.LittleEndian.Uint64(tv[8:])
	if int64(sec) < 0 || int64(sub) < 0 || w.unit == time.Nanosecond && sub >= 1e9 {
		return einval
	}
	if !allowLong && (sec > 30 || sub > (30-sec)*uint64(time.Second/w.unit)) {
		return enosys
	}
	ns := sub * uint64(w.unit)
	if sec > (math.MaxInt64-ns)/1e9 {
		return enosys
	}
	w.until = time.Now().Add(time.Duration(sec*1e9 + ns))
	return 0
}

func (t *Task) ppoll(r *cpu.Registers, args [6]uint64) {
	w := &eventWait{addr: args[0], timeout: args[2], unit: time.Nanosecond, regs: r}
	if errno := t.eventDeadline(w, t.Stop != nil); errno != 0 {
		complete(r, errno)
		return
	}
	if args[3] != 0 {
		complete(r, enosys)
		return
	}
	count := uint32(args[1])
	if count > t.nofile.soft {
		complete(r, einval)
		return
	}
	raw := t.buf[:count*8]
	if count != 0 && t.Memory.Read(w.addr, raw) != nil {
		complete(r, efault)
		return
	}
	waiting := w.until.IsZero() || time.Now().Before(w.until)
	n := t.pollEntries(w.addr, raw, waiting)
	if n == 0 && waiting {
		w.ppoll = slices.Clone(raw)
		t.parkEvents(w, 0)
		return
	}
	t.eventRemaining(w)
	complete(r, n)
}

func (t *Task) selectFDs(r *cpu.Registers, c call) {
	args := c.args
	unit := time.Microsecond
	if c.number == sysPselect6 {
		unit = time.Nanosecond
		if args[5] != 0 {
			// x86-64 的第六个参数指向掩码地址和长度，空地址表示沿用当前掩码。
			var mask [16]byte
			if t.Memory.Read(args[5], mask[:]) != nil {
				complete(r, efault)
				return
			}
			if binary.LittleEndian.Uint64(mask[:]) != 0 {
				complete(r, enosys)
				return
			}
		}
	}
	n := int32(args[0])
	if n < 0 || n > maxFDs {
		complete(r, einval)
		return
	}
	s := &fdSelection{addr: [3]uint64(args[1:4])}
	w := &eventWait{sets: s, count: n, regs: r, timeout: args[4], unit: unit}
	if errno := t.eventDeadline(w, false); errno != 0 {
		complete(r, errno)
		return
	}
	for i, addr := range s.addr {
		if addr != 0 && n > 0 && t.Memory.Read(addr, s.sets[i][:(n+63)/64*8]) != nil {
			complete(r, efault)
			return
		}
	}
	waiting := w.until.IsZero() || time.Now().Before(w.until)
	result := t.selectReady(w, waiting)
	if result == 0 && waiting {
		t.parkEvents(w, 0)
		return
	}
	complete(r, result)
}

func (t *Task) selectReady(w *eventWait, waiting bool) int64 {
	s := w.sets
	var ready [3][maxFDs / 8]byte
	var total int64
	for i := 0; i*8 < int(w.count); i++ {
		remaining := s.sets[0][i] | s.sets[1][i] | s.sets[2][i]
		for remaining != 0 {
			b := bits.TrailingZeros8(remaining)
			fd := uint32(i*8 + b)
			if fd >= uint32(w.count) {
				break
			}
			bit := byte(1 << b)
			remaining &^= bit
			var events uint16
			switch t.descriptor(fd) {
			case closedFD:
				return ebadf
			case fileFD:
				events = in | out
			case signalFD, pipeReadFD, pipeWriteFD, socketFD:
				events = t.fileEvents(t.fds[fd].openFile, in|out)
			default:
				return enosys
			}
			// exceptfds 只报告带外数据。挂断和错误会唤醒普通读写等待。
			if s.sets[0][i]&bit != 0 && events&(in|hup|pollErr) != 0 {
				ready[0][i] |= bit
				total++
			}
			if s.sets[1][i]&bit != 0 && events&(out|pollErr) != 0 {
				ready[1][i] |= bit
				total++
			}
		}
	}
	if total == 0 && waiting {
		return 0
	}
	for i, addr := range s.addr {
		if addr != 0 && w.count > 0 && t.Memory.Write(addr, ready[i][:(w.count+63)/64*8]) != nil {
			return efault
		}
	}
	t.eventRemaining(w)
	return total
}

func (t *Task) eventRemaining(w *eventWait) {
	if w.timeout == 0 {
		return
	}
	left := max(time.Until(w.until), 0)
	var tv [16]byte
	binary.LittleEndian.PutUint64(tv[:], uint64(left/time.Second))
	binary.LittleEndian.PutUint64(tv[8:], uint64(left%time.Second/w.unit))
	// Linux 允许只读超时参数，无法写回时仍返回就绪结果。
	_ = t.Memory.Write(w.timeout, tv[:])
}
