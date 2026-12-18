package linux

import (
	"encoding/binary"
	"io"
	"testing"
)

func TestPipeLifetime(t *testing.T) {
	mem := make(data, 64)
	task := NewTask(mem, io.Discard, io.Discard)
	if task.pipe(57) != efault || task.pipe(0) != 0 ||
		binary.LittleEndian.Uint32(mem) != 3 || binary.LittleEndian.Uint32(mem[4:]) != 4 {
		t.Fatal("pipe allocation or rollback")
	}
	if task.fcntl(3, 3, 0) != 0 || task.fcntl(4, 3, 0) != 1 || task.dup2(4, 1) != 1 || task.close(4) != 0 {
		t.Fatal("copy write end")
	}
	if _, err := task.read(3, 0, 1); err == nil {
		t.Fatal("empty pipe with a live writer")
	}
	copy(mem[8:], "abxy")
	for i, v := range []uint64{8, 2, 10, 2} {
		binary.LittleEndian.PutUint64(mem[16+i*8:], v)
	}
	if n, err := task.writev(1, 16, 2); err != nil || n != 4 {
		t.Fatalf("writev: %d %v", n, err)
	}
	if n, err := task.read(3, 64, 4); n != efault || err != nil {
		t.Fatalf("bad buffer: %d %v", n, err)
	}
	if n, err := task.read(3, 62, 4); n != 2 || err != nil || string(mem[62:]) != "ab" {
		t.Fatalf("short read: %d %v", n, err)
	}
	if task.dup2(2, 1) != 1 {
		t.Fatal("replace last writer")
	}
	if n, err := task.read(3, 0, 4); n != 2 || err != nil || string(mem[:2]) != "xy" {
		t.Fatalf("drain: %d %v", n, err)
	}
	if n, err := task.read(3, 0, 4); n != 0 || err != nil {
		t.Fatalf("EOF: %d %v", n, err)
	}
}

func TestPipeLimits(t *testing.T) {
	mem := make(data, pipeCapacity)
	task := NewTask(mem, io.Discard, io.Discard)
	if task.pipe(0) != 0 {
		t.Fatal("pipe")
	}
	if n, err := task.write(4, 1, pipeCapacity); n != efault || err != nil {
		t.Fatalf("bad source: %d %v", n, err)
	}
	if n, err := task.write(4, 0, pipeCapacity); n != pipeCapacity || err != nil {
		t.Fatalf("fill pipe: %d %v", n, err)
	}
	if _, err := task.write(4, 0, 1); err == nil {
		t.Fatal("exceeded pipe capacity")
	}
	if task.close(3) != 0 {
		t.Fatal("close reader")
	}
	if _, err := task.write(4, 0, 1); err == nil || err.Error() != "guest pipe write requires SIGPIPE delivery" {
		t.Fatalf("missing reader: %v", err)
	}
	for fd := uint32(5); fd < uint32(len(task.fds)); fd++ {
		if task.dup2(0, fd) != int64(fd) {
			t.Fatal("fill table")
		}
	}
	if task.pipe(0) != emfile || task.descriptor(3) != closedFD {
		t.Fatal("leaked read end")
	}
}
