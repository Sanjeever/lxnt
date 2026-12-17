package linux

import (
	"encoding/binary"
	"io"
	"strings"
	"testing"
)

func TestGuestRoot(t *testing.T) {
	mem := make(data, 5000)
	task := NewTask(mem, io.Discard, io.Discard)
	for _, tc := range []struct {
		path string
		want int64
	}{
		{"/", 0}, {".", 0}, {"/../.././", 0}, {"", enoent}, {"missing/..", enoent},
		{"/etc/passwd", enoent}, {"C:\\Windows", enoent},
		{strings.Repeat("/", 4095), 0}, {strings.Repeat("/", 4096), enametoolong},
		{strings.Repeat("x", 256), enametoolong},
	} {
		copy(mem[256:], tc.path+"\x00")
		if got := task.stat(256, 8); got != tc.want {
			t.Errorf("path %.32q: %d", tc.path, got)
		}
	}
	if got := binary.LittleEndian.Uint32(mem[32:]); got != 0o040555 {
		t.Errorf("mode %#o", got)
	}
	if got := binary.LittleEndian.Uint64(mem[96:]); got != uint64(task.rootCreated.Unix()) {
		t.Errorf("mtime %d", got)
	}
	copy(mem[4998:], "/\x00")
	if task.stat(4998, 8) != 0 || task.stat(4998, 4999) != efault || task.stat(5000, 8) != efault {
		t.Fatal("incorrect mapping boundary")
	}
}

func TestDescriptorLifetime(t *testing.T) {
	task := NewTask(data("/\x00absent\x00"), io.Discard, io.Discard)
	if task.open(2, 0) != enoent || task.open(99, 0) != efault || task.open(0, 1) != eisdir {
		t.Fatal("open errors")
	}
	if task.open(0, 0) != 3 || task.open(0, 0x10000) != 4 {
		t.Fatal("directory numbers")
	}
	if task.close(1) != 0 || task.close(1) != ebadf || task.close(^uint32(0)) != ebadf {
		t.Fatal("close errors")
	}
	if task.open(0, 0) != 1 {
		t.Fatal("lowest unused descriptor")
	}
	if got, err := task.write(1, 0, 1); err != nil || got != ebadf {
		t.Fatalf("reused stdout: %d %v", got, err)
	}
	if got, err := task.read(1, 0, 1); err != nil || got != eisdir {
		t.Fatalf("read directory: %d %v", got, err)
	}
}
