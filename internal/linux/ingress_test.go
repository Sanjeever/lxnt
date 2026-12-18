package linux

import (
	"encoding/binary"
	"errors"
	"io"
	"testing"
)

func TestPublishedWildcard(t *testing.T) {
	mem := make(data, 64)
	mem[0], mem[32] = afInet, 16
	task := NewTask(mem, io.Discard, io.Discard)
	task.Ingress = &Ingress{GuestPort: 6379}
	if task.socket(afInet, sockStream, 0) != 3 || task.socket(afInet, sockStream, 0) != 4 {
		t.Fatal("socket")
	}
	s := task.fds[3].stream
	binary.BigEndian.PutUint16(mem[2:], 1234)
	if task.bind(s, 0, 16) != eaddrnotavail {
		t.Fatal("wildcard on unpublished port")
	}
	binary.BigEndian.PutUint16(mem[2:], 6379)
	if task.bind(s, 0, 16) != 0 || task.socketCall(call{sysGetsockname, [6]uint64{3, 40, 32}}) != 0 ||
		string(mem[40:56]) != string(mem[:16]) {
		t.Fatalf("published wildcard: %x", mem[40:56])
	}
	if task.connect(task.fds[4].openFile, 0, 16) != eaddrnotavail {
		t.Fatal("wildcard destination")
	}
	binary.BigEndian.PutUint32(mem[4:], loopback)
	if task.bind(task.fds[4].stream, 0, 16) != eaddrinuse {
		t.Fatal("loopback did not conflict with wildcard")
	}
}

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
