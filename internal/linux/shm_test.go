package linux

import (
	"io"
	"testing"

	"github.com/Sanjeever/lxnt/internal/cpu"
	"github.com/Sanjeever/lxnt/internal/loader"
)

func TestSharedFileMapping(t *testing.T) {
	m := new(loader.Memory)
	task := NewTask(m, io.Discard, io.Discard)
	task.LoadFiles([]File{{Name: "dev", Directory: true, Owner: &Owner{}, Mode: 0755}})
	if err := task.MountSharedMemory(8192); err != nil {
		t.Fatal(err)
	}
	path, ok := m.MapAnonymous(0, 4096, true, true, false)
	if !ok || m.Write(path, []byte("dev/shm/a\x00")) != nil || task.open(path, 0x42, 0600) != 3 ||
		task.fallocate(3, 0, 0, 4097) != 0 || task.open(path, 0, 0) != 4 {
		t.Fatal("create file")
	}
	if task.mmap([6]uint64{0, 1, 3, 1, 4}) != eacces || task.mmap([6]uint64{0, 1, 7, 1, 3}) != eacces ||
		task.mmap([6]uint64{0, 4098, 3, 1, 3}) >= 0 {
		t.Fatal("invalid mapping accepted")
	}
	base := task.mmap([6]uint64{0, 4097, 3, 1, 3})
	alias := task.mmap([6]uint64{0, 1, 3, 1, 3, 4096})
	if base < 0 || alias < 0 || task.pwrite(3, path, 1, 4096) != 1 {
		t.Fatalf("mapping or file write: %d %d", base, alias)
	}
	var b [2]byte
	if m.Read(uint64(alias), b[:]) != nil || b != [2]byte{'d', 0} ||
		m.Write(uint64(base)+4096, []byte("XY")) != nil || task.Files[task.fds[4].node-1].Data[4096] != 'X' ||
		task.seek(4, 0, io.SeekEnd) != 4097 {
		t.Fatal("file and page must share bytes without extending EOF")
	}
	if task.open(path, 0x201, 0) >= 0 || task.pwrite(3, path, 1, 4097) >= 0 || task.fallocate(3, 0, 0, 4098) >= 0 ||
		task.ftruncate(3, 0) != enosys || task.ftruncate(3, 4098) != enosys || task.ftruncate(3, 4097) != 0 {
		t.Fatal("resized mapped file")
	}
	var child *Task
	task.RunChild = func(c *Task) (uint8, error) { child = c; c.Memory = m.Fork(); return 0, ErrChildRunning }
	if _, err := task.fork(); err != nil {
		t.Fatal(err)
	}
	if task.unlink(path) != 0 || task.close(3) != 0 || task.close(4) != 0 || child.close(3) != 0 || child.close(4) != 0 ||
		!m.Unmap(uint64(base), 4097) || !m.Unmap(uint64(alias), 1) || task.open(path, 0x42, 0600) != 3 {
		t.Fatal("unlink, close and recreate")
	}
	if child.Memory.Read(uint64(alias), b[:]) != nil || string(b[:]) != "XY" || task.fallocate(3, 0, 0, 1) != enospc {
		t.Fatal("child mapping lost its backing or quota")
	}
	task.FinishChild(child, 0)
	if task.fallocate(3, 0, 0, 1) != 0 || task.shmWritten != 4096 {
		t.Fatal("last mapping did not release file quota")
	}
}

func TestSharedSegmentLimits(t *testing.T) {
	task := NewTask(new(loader.Memory), io.Discard, io.Discard)
	if task.shmget(0, 0, 0600) != einval || task.shmget(0, 4097, 0600) != einval || task.shmget(0, 1, 0666) != enosys {
		t.Fatal("accepted unsupported segment")
	}
	for range 16 {
		if task.shmget(0, 4096, 0600) < 0 {
			t.Fatal("private allocation")
		}
	}
	if task.shmget(0, 1, 0600) != enospc || task.shmctl(1, 0) != 0 || task.shmget(0, 1, 0600) < 0 {
		t.Fatal("segment limit or reclamation")
	}
	other := NewTask(new(loader.Memory), io.Discard, io.Discard)
	if other.shmat(2, 0, 0) != einval {
		t.Fatal("shared segment escaped its process tree")
	}
}

func TestSharedSegment(t *testing.T) {
	m := new(loader.Memory)
	task := NewTask(m, io.Discard, io.Discard)
	call := func(nr, a, b, c uint64) int64 {
		t.Helper()
		r := cpu.Registers{cpu.RAX: nr, cpu.RDI: a, cpu.RSI: b, cpu.RDX: c}
		if _, _, err := task.Handle(&r); err != nil {
			t.Fatal(err)
		}
		return int64(r[cpu.RAX])
	}
	const key = 1234
	id := call(29, key, 48, 03600)
	if id < 0 {
		t.Fatalf("shmget = %d", id)
	}
	if call(29, key, 48, 03600) != eexist || call(29, key, 49, 0600) != einval || call(29, key, 0, 0600) != id {
		t.Fatal("segment key and size")
	}
	addr := uint64(call(30, uint64(id), 0, 0))
	if int64(addr) < 0 || m.Write(addr, []byte("ok")) != nil {
		t.Fatal("attach")
	}
	var child *Task
	task.RunChild = func(c *Task) (uint8, error) { child = c; c.Memory = m.Fork(); return 0, ErrChildRunning }
	if _, err := task.fork(); err != nil {
		t.Fatal(err)
	}
	if err := child.Memory.Write(addr, []byte("ab")); err != nil {
		t.Fatal(err)
	}
	other := uint64(call(30, uint64(id), 0, 0))
	var buf [2]byte
	if addr == other || m.Read(other, buf[:]) != nil || string(buf[:]) != "ab" {
		t.Fatal("shared writes not visible")
	}
	task.uid++
	if call(30, uint64(id), 0, 0) != eacces || call(31, uint64(id), 0, 0) != eperm {
		t.Fatal("foreign user accessed segment")
	}
	task.uid--
	if call(31, uint64(id), 0, 0) != 0 || call(29, key, 0, 0600) != enoent || m.Read(other, buf[:]) != nil {
		t.Fatal("removal while attached")
	}
	if call(67, addr+1, 0, 0) != einval || call(67, addr, 0, 0) != 0 || m.Read(addr, buf[:]) == nil || child.Memory.Read(addr, buf[:]) != nil {
		t.Fatal("independent detach")
	}
	if call(67, other, 0, 0) != 0 {
		t.Fatal("second detach")
	}
	task.FinishChild(child, 0)
	if call(30, uint64(id), 0, 0) != einval {
		t.Fatal("stale segment ID")
	}
	next := call(29, key, 48, 03600)
	if next < 0 || next == id {
		t.Fatal("reuse key")
	}
	addr = uint64(call(30, uint64(next), 0, 0))
	if _, ok := m.MapAnonymous(addr, 4096, true, true, true); !ok || call(67, addr, 0, 0) != einval || m.Read(addr, buf[:]) != nil {
		t.Fatal("detach removed replacement mapping")
	}
}
