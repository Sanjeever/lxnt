package linux

import (
	"encoding/binary"
	"io"
	"testing"
	"time"

	"github.com/Sanjeever/lxnt/internal/cpu"
)

func TestFileTimes(t *testing.T) {
	mem := make(data, 512)
	copy(mem[8:], "vol\x00vol/file\x00file\x00alias\x00")
	task := NewTask(mem, io.Discard, io.Discard)
	task.LoadFiles([]File{
		{Name: "vol", Directory: true, Created: true, Mode: 0755},
		{Name: "alias", Link: "vol/file"},
	})
	if err := task.MountVolume("vol", func([]File) error { return nil }, true); err != nil {
		t.Fatal(err)
	}
	if task.open(12, 0x42, 0644) != 3 || task.open(8, 0, 0) != 4 {
		t.Fatal("open file and directory")
	}
	call := func(n, fd, path, times, flags uint64, want int64) {
		t.Helper()
		r := cpu.Registers{cpu.RAX: n, cpu.RDI: fd, cpu.RSI: path, cpu.RDX: times, cpu.R10: flags}
		if _, exit, err := task.Handle(&r); err != nil || exit || int64(r[cpu.RAX]) != want {
			t.Fatalf("syscall %d(%d,%d,%d,%d): %d %v, want %d", n, fd, path, times, flags, int64(r[cpu.RAX]), err, want)
		}
	}
	le := binary.LittleEndian
	set := func(atime, ansec, mtime, mnsec int64) {
		for i, v := range []int64{atime, ansec, mtime, mnsec} {
			le.PutUint64(mem[48+i*8:], uint64(v))
		}
	}
	check := func(off int, sec, nsec int64) {
		t.Helper()
		got, ns := int64(le.Uint64(mem[128+off:])), int64(le.Uint64(mem[136+off:]))
		if got != sec || ns != nsec {
			t.Fatalf("stat+%d: %d:%d, want %d:%d", off, got, ns, sec, nsec)
		}
	}

	task.FilesChanged = false
	set(-10, 999999999, 20, 12345)
	before := time.Now()
	call(280, 3, 0, 48, 0, 0)
	call(4, 12, 128, 0, 0, 0)
	check(72, -10, 999999999)
	check(88, 20, 12345)
	change := time.Unix(int64(le.Uint64(mem[232:])), int64(le.Uint64(mem[240:])))
	if !task.FilesChanged || change.Before(before) || change.After(time.Now()) {
		t.Fatalf("volume dirty=%v change=%v", task.FilesChanged, change)
	}
	const omit, now = 0x3ffffffe, 0x3fffffff
	set(0, omit, 42, 321)
	call(280, 4, 21, 48, 0x100, 0)
	call(5, 3, 128, 0, 0, 0)
	check(72, -10, 999999999)
	check(88, 42, 321)
	task.FilesChanged = false
	for _, bad := range []int64{-1, 1000000000} {
		set(1, 0, 2, bad)
		call(280, 3, 0, 48, 0, einval)
	}
	call(280, 3, 0, 500, 0, efault)
	call(280, 3, 0, 48, 0x100, einval)
	call(280, 0xffffff9c, 0, 0, 0, efault)
	call(280, 111, 0, 0, 0, ebadf)
	call(280, 3, 21, 0, 0, enotdir)
	call(280, 4, 21, 0, 0x800, einval)
	call(280, 0xffffff9c, 26, 0, 0x100, enosys)
	set(1, omit, 2, omit)
	call(280, 111, 999, 48, 0, 0)
	if task.FilesChanged {
		t.Fatal("invalid or omitted updates changed file")
	}
	call(5, 3, 128, 0, 0, 0)
	check(72, -10, 999999999)
	check(88, 42, 321)
	set(12, 34, 56, 78)
	call(280, 0xffffff9c, 26, 48, 0, 0)
	call(5, 3, 128, 0, 0, 0)
	check(72, 12, 34)
	check(88, 56, 78)
	call(280, 4, 0, 48, 0, 0)
	call(5, 4, 128, 0, 0, 0)
	check(72, 12, 34)
	check(88, 56, 78)

	task.uid++
	call(280, 3, 0, 48, 0, eperm)
	call(280, 3, 0, 0, 0, eacces)
	task.Files[2].Mode = 0666
	call(280, 3, 0, 48, 0, eperm)
	set(0, now, 0, omit)
	call(280, 3, 0, 48, 0, eperm)
	set(1, now, 2, now)
	call(280, 3, 0, 48, 0, 0)
	call(5, 3, 128, 0, 0, 0)
	check(72, int64(le.Uint64(mem[216:])), int64(le.Uint64(mem[224:])))
	task.uid = 0
	call(280, 3, 0, 0, 0, 0)
}
