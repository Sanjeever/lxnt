package linux

import (
	"encoding/binary"
	"fmt"
	"io"
	"time"

	"github.com/Sanjeever/lxnt/internal/cpu"
)

const (
	sysWrite         = 1
	sysStat          = 4
	sysMmap          = 9
	sysMunmap        = 11
	sysBrk           = 12
	sysRtSigprocmask = 14
	sysGetpid        = 39
	sysExit          = 60
	sysGetuid        = 102
	sysGetgid        = 104
	sysSetuid        = 105
	sysSetgid        = 106
	sysGeteuid       = 107
	sysGetegid       = 108
	sysArchPrctl     = 158
	sysGettid        = 186
	sysSetTidAddress = 218
	sysExitGroup     = 231

	archSetFS    = 0x1002
	archGetFS    = 0x1003
	eperm        = -1
	enoent       = -2
	enametoolong = -36
	ebadf        = -9
	enomem       = -12
	efault       = -14
	einval       = -22
	enosys       = -38
)

type Memory interface {
	Brk(addr uint64) uint64
	MapAnonymous(addr, length uint64, read, write, fixed bool) (uint64, bool)
	Unmap(addr, length uint64) bool
	Read(addr uint64, dst []byte) error
	Write(addr uint64, src []byte) error
}

type Task struct {
	tid            int32
	uid, gid       uint32
	clearChildTID  uint64
	blocked        uint64
	rootCreated    time.Time
	Memory         Memory
	Stdout, Stderr io.Writer
	buf            [32 << 10]byte
}

// 每次执行都有独立的来宾进程编号空间。首个任务也是唯一的线程组组长。
func NewTask(mem Memory, stdout, stderr io.Writer) *Task {
	return &Task{tid: 1, uid: 1000, gid: 1000, rootCreated: time.Now(), Memory: mem, Stdout: stdout, Stderr: stderr}
}

func (t *Task) Handle(r *cpu.Registers) (status uint8, exited bool, err error) {
	c := decode(r)
	switch c.number {
	case sysExit, sysExitGroup:
		return uint8(c.args[0]), true, nil
	case sysGetpid, sysGettid:
		complete(r, int64(t.tid))
	case sysGetuid, sysGeteuid:
		complete(r, int64(t.uid))
	case sysGetgid, sysGetegid:
		complete(r, int64(t.gid))
	case sysSetuid:
		complete(r, checkID(t.uid, uint32(c.args[0])))
	case sysSetgid:
		complete(r, checkID(t.gid, uint32(c.args[0])))
	case sysSetTidAddress:
		t.clearChildTID = c.args[0]
		complete(r, int64(t.tid))
	case sysArchPrctl:
		complete(r, t.archPrctl(r, uint32(c.args[0]), c.args[1]))
	case sysRtSigprocmask:
		complete(r, t.sigprocmask(uint32(c.args[0]), c.args[1], c.args[2], c.args[3]))
	case sysStat:
		complete(r, t.stat(c.args[0], c.args[1]))
	case sysBrk:
		complete(r, int64(t.Memory.Brk(c.args[0])))
	case sysMmap:
		complete(r, t.mmap(c.args))
	case sysMunmap:
		if t.Memory.Unmap(c.args[0], c.args[1]) {
			complete(r, 0)
		} else {
			complete(r, einval)
		}
	case sysWrite:
		result, err := t.write(uint32(c.args[0]), c.args[1], c.args[2])
		if err != nil {
			return 0, false, err
		}
		complete(r, result)
	default:
		complete(r, enosys)
	}
	return 0, false, nil
}

// 单任务来宾没有提权能力，真实、有效和保存的身份相同。
func checkID(current, requested uint32) int64 {
	if requested == ^uint32(0) {
		return einval
	}
	if requested != current {
		return eperm
	}
	return 0
}

func (t *Task) mmap(args [6]uint64) int64 {
	const (
		private   = 0x02
		fixed     = 0x10
		anonymous = 0x20
	)
	addr, size, prot, flags := args[0], args[1], args[2], args[3]
	if size == 0 || args[5]%4096 != 0 || flags&fixed != 0 && addr%4096 != 0 {
		return einval
	}
	if flags&anonymous == 0 {
		return ebadf
	}
	if flags&^fixed != private|anonymous || prot&^3 != 0 {
		return einval
	}
	// x86-64 用户态可读写权限包含读取能力。
	base, ok := t.Memory.MapAnonymous(addr, size, prot != 0, prot&2 != 0, flags&fixed != 0)
	if !ok {
		return enomem
	}
	return int64(base)
}

func (t *Task) archPrctl(r *cpu.Registers, op uint32, addr uint64) int64 {
	switch op {
	case archSetFS:
		if addr >= 1<<47-4096 {
			return eperm
		}
		r[cpu.FSBase] = addr
	case archGetFS:
		var b [8]byte
		binary.LittleEndian.PutUint64(b[:], r[cpu.FSBase])
		if err := t.Memory.Write(addr, b[:]); err != nil {
			return efault
		}
	default:
		return einval
	}
	return 0
}

func (t *Task) write(fd uint32, addr, count uint64) (int64, error) {
	var dst io.Writer
	switch fd {
	case 1:
		dst = t.Stdout
	case 2:
		dst = t.Stderr
	default:
		return ebadf, nil
	}
	var done uint64
	for done < count {
		b := t.buf[:min(count-done, uint64(len(t.buf)))]
		if err := t.Memory.Read(addr+done, b); err != nil {
			if done > 0 {
				break
			}
			return efault, nil
		}
		n, err := dst.Write(b)
		if n > 0 {
			done += uint64(n)
		}
		if err != nil && done == 0 {
			return 0, fmt.Errorf("write guest fd %d: %w", fd, err)
		}
		if n != len(b) || err != nil {
			break
		}
	}
	return int64(done), nil
}
