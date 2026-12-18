package runner

import (
	"io"
	"testing"

	"github.com/Sanjeever/lxnt/internal/cpu"
	"github.com/Sanjeever/lxnt/internal/linux"
)

type spinLoop struct {
	cpu.Memory
	stop chan struct{}
}

func (m *spinLoop) Fetch(ip uint64, dst []byte) (int, error) {
	if m.stop != nil {
		close(m.stop)
		m.stop = nil
	}
	return copy(dst, []byte{0xeb, 0xfe}), nil
}

func TestStopWithoutSyscalls(t *testing.T) {
	mem := &spinLoop{stop: make(chan struct{})}
	task := linux.NewTask(nil, io.Discard, io.Discard)
	task.Stop = mem.stop
	if _, err := run(cpu.New(mem, 0, 0, 8192), task); err != linux.ErrStopped {
		t.Fatalf("stop during infinite loop: %v", err)
	}
}
