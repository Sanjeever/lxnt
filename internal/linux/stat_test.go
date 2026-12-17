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
