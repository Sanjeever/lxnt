package linux

import (
	"fmt"
	"io"

	"github.com/Sanjeever/lxnt/internal/cpu"
)

const (
	sysWrite     = 1
	sysExit      = 60
	sysExitGroup = 231

	ebadf  = -9
	efault = -14
	enosys = -38
)

type Memory interface {
	Read(addr uint64, dst []byte) error
}

type Task struct {
	Memory         Memory
	Stdout, Stderr io.Writer
	buf            [32 << 10]byte
}

func (t *Task) Handle(r *cpu.Registers) (status uint8, exited bool, err error) {
	c := decode(r)
	switch c.number {
	case sysExit, sysExitGroup:
		return uint8(c.args[0]), true, nil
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
