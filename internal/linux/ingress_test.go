package linux

import (
	"encoding/binary"
	"errors"
	"io"
	"testing"
)

func TestPublishRequiresMatchingPort(t *testing.T) {
	mem := make(data, 16)
	mem[0] = afInet
	binary.BigEndian.PutUint16(mem[2:], 16379)
	binary.BigEndian.PutUint32(mem[4:], loopback)
	for _, port := range []uint16{0, 6379, 16379} {
		task := NewTask(mem, io.Discard, io.Discard)
		called := false
		if port != 0 {
			task.Ingress = &Ingress{GuestPort: port, Listen: func() (Listener, error) {
				called = true
				return nil, io.ErrClosedPipe
			}}
		}
		if task.socket(afInet, sockStream, 0) != 3 || task.bind(task.fds[3].stream, 0, 16) != 0 {
			t.Fatal("setup")
		}
		result, err := task.handleSocket(call{sysListen, [6]uint64{3, 1}})
		if port == 16379 {
			if !called || !errors.Is(err, io.ErrClosedPipe) {
				t.Fatalf("missing listener failure: %v", err)
			}
		} else if called || result != 0 || err != nil {
			t.Fatalf("mapping %d unexpectedly used: %d %v", port, result, err)
		}
		task.CloseDescriptors()
		if len(task.ports) != 0 {
			t.Fatal("bound port leaked")
		}
	}
}
