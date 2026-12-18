package linux

import (
	"encoding/binary"
	"io"
	"testing"
)

func TestEpollLifetime(t *testing.T) {
	mem := make(data, 96)
	task := NewTask(mem, io.Discard, io.Discard)
	if task.epollCreate(0x80000) != 3 || task.fcntl(3, 1, 0) != 1 || task.pipe(0) != 0 ||
		task.dup2(4, 6) != 6 || task.dup2(3, 7) != 7 {
		t.Fatal("setup")
	}
	mem[8] = 1
	binary.LittleEndian.PutUint64(mem[12:], 0xff00112233445566)
	if task.epollCtl(3, epollAdd, 4, 8) != 0 || task.epollCtl(7, epollAdd, 4, 8) != eexist ||
		task.close(3) != 0 || task.close(4) != 0 || task.epollWait(7, 32, 1, 0) != 0 {
		t.Fatal("duplicated event set")
	}
	if task.pipe(0) != 0 || task.descriptor(4) != pipeWriteFD || task.epollCtl(7, epollDel, 4, 0) != enoent {
		t.Fatal("reused number matched old registration")
	}
	if task.close(5) != 0 || task.epollWait(7, 32, 1, 0) != 1 || mem[32] != hup ||
		binary.LittleEndian.Uint64(mem[36:]) != 0xff00112233445566 {
		t.Fatal("registration lost before last copy closed")
	}
	if task.close(6) != 0 || len(task.fds[7].epoll.watches) != 0 || task.epollWait(7, 32, 1, 0) != 0 {
		t.Fatal("stale registration after final close")
	}
}

func TestStreamReadEdges(t *testing.T) {
	mem := make(data, 80)
	task := NewTask(mem, io.Discard, io.Discard)
	binary.LittleEndian.PutUint32(mem[8:], 0x80002001)
	if task.socketpair(afUnix, sockStream|sockNonblock, 0, 0) != 0 || task.epollCreate(0) != 5 ||
		task.epollCtl(5, epollAdd, 3, 8) != 0 {
		t.Fatal("edge registration")
	}
	for range 2 {
		if n, err := task.write(4, 0, 2); n != 2 || err != nil {
			t.Fatal("write")
		}
		if task.epollWait(5, 79, 1, 0) != efault || task.epollWait(5, 32, 1, 0) != 1 ||
			binary.LittleEndian.Uint32(mem[32:]) != 1 || task.epollWait(5, 32, 1, 0) != 0 {
			t.Fatal("missing or repeated input edge")
		}
		if n, err := task.read(3, 40, 2); n != 2 || err != nil {
			t.Fatal("drain")
		}
	}
	if task.close(4) != 0 || task.epollWait(5, 32, 1, 0) != 1 ||
		binary.LittleEndian.Uint32(mem[32:])&0x2001 != 0x2001 || task.epollWait(5, 32, 1, 0) != 0 {
		t.Fatal("peer-close edge")
	}
}

func TestEpollReadiness(t *testing.T) {
	mem := make(data, 80)
	task := NewTask(mem, io.Discard, io.Discard)
	if task.epollCreate(1) != einval || task.epollCreate(0) != 3 || task.pipe(0) != 0 || task.dup2(5, 6) != 6 {
		t.Fatal("setup")
	}
	if task.epollCtl(3, epollAdd, 3, 8) != einval || task.epollCtl(3, epollAdd, 9, 8) != ebadf ||
		task.epollCtl(3, epollAdd, 5, 70) != efault || task.epollCtl(3, epollMod, 5, 8) != enoent ||
		task.epollWait(3, 32, 0, 0) != einval || task.epollWait(3, 32, 1, -1) != enosys {
		t.Fatal("epoll argument checks")
	}
	mem[11] = 0x80
	if task.epollCtl(3, epollAdd, 5, 8) != enosys {
		t.Fatal("edge triggered registration accepted")
	}
	mem[11] = 0
	for _, fd := range []uint32{5, 6} {
		mem[8], mem[12] = 4, byte(fd)
		if task.epollCtl(3, epollAdd, fd, 8) != 0 {
			t.Fatal("register duplicate endpoint")
		}
	}
	if task.epollWait(3, 70, 1, 0) != efault {
		t.Fatal("invalid result buffer")
	}
	for _, want := range []byte{5, 6, 5} {
		if task.epollWait(3, 32, 1, 0) != 1 || mem[32] != 4 || mem[36] != want {
			t.Fatal("round robin")
		}
	}
	mem[8], mem[12] = 0, 99
	if task.epollCtl(3, epollMod, 6, 8) != 0 || task.epollCtl(3, epollDel, 5, 0) != 0 ||
		task.epollWait(3, 32, 2, 0) != 0 || task.close(4) != 0 ||
		task.epollWait(3, 32, 2, 0) != 1 || mem[32] != pollErr || mem[36] != 99 {
		t.Fatal("unrequested pipe error or modified data")
	}
	if task.close(3) != 0 || len(task.fds[6].watchedBy) != 0 {
		t.Fatal("closed epoll retained in endpoint")
	}
}
