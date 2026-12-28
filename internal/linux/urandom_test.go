package linux

import (
	"bytes"
	"encoding/binary"
	"io"
	"testing"
)

func TestURandomDevice(t *testing.T) {
	files, err := MountURandom([]File{
		{Name: "dev", Directory: true, Owner: &Owner{}, Mode: 0755},
		{Name: "alias", Link: "/dev/urandom"},
	})
	if err != nil {
		t.Fatal(err)
	}
	mem := make(data, 65536)
	copy(mem, "/dev/urandom\x00alias\x00")
	task := NewTask(mem, io.Discard, io.Discard)
	task.LoadFiles(files)
	if task.open(13, 0, 0) != 3 || task.dup2(3, 4) != 4 {
		t.Fatal("open and duplicate random device via symlink")
	}
	if task.stat(0, 32) != 0 || binary.LittleEndian.Uint32(mem[56:]) != 0o020444 ||
		binary.LittleEndian.Uint64(mem[72:]) != 0x109 || binary.LittleEndian.Uint64(mem[80:]) != 0 {
		t.Fatal("expected read-only character device 1:9")
	}
	if task.access(0, 4) != 0 || task.access(0, 2) != eacces || task.access(0, 1) != eacces {
		t.Fatal("incorrect random device access")
	}
	for _, flags := range []uint32{1, 2, 0x200} {
		if got := task.open(0, flags, 0); got != eacces {
			t.Fatalf("open flags %#x: %d", flags, got)
		}
	}
	if n, err := task.write(3, 0, 1); n != ebadf || err != nil {
		t.Fatalf("write: %d, %v", n, err)
	}
	if got := task.mmap([6]uint64{0, 4096, 1, 2, 3}); got != enodev {
		t.Fatalf("device mapping returned %d", got)
	}
	if n, err := task.sendfile(1, 3, 0, 64); n != enosys || err != nil {
		t.Fatalf("unsupported sendfile: %d, %v", n, err)
	}
	for _, tc := range []struct {
		fd          uint32
		addr, count uint64
		want        int64
	}{
		{3, 256, 64, 64}, {4, 320, 64, 64},
		{3, ^uint64(0), 1, efault}, {4, ^uint64(0), 0, 0},
		{3, 65533, 64, 3}, {3, 512, 64000, 32 << 10},
	} {
		if n, err := task.read(tc.fd, tc.addr, tc.count); n != tc.want || err != nil {
			t.Fatalf("read %+v: %d, %v", tc, n, err)
		}
	}
	if bytes.Equal(mem[256:320], mem[320:384]) || mem[255] != 0 || mem[384] != 0 {
		t.Fatal("expected independent draws within the requested ranges")
	}
	if n, err := task.pread(3, 384, 64, 123); n != 64 || err != nil || task.seek(4, 123, io.SeekStart) != 0 {
		t.Fatalf("positioned read and seek: %d, %v", n, err)
	}
	if task.FilesChanged || task.written != 0 || files[2].CanMountOver() {
		t.Fatal("random device leaked into writable or bindable files")
	}
}

func TestURandomDirectory(t *testing.T) {
	files, err := MountURandom([]File{{Name: "dev", Directory: true, Owner: &Owner{}, Mode: 0755}})
	if err != nil {
		t.Fatal(err)
	}
	mem := make(data, 128)
	copy(mem, "/dev\x00")
	task := NewTask(mem, io.Discard, io.Discard)
	task.LoadFiles(files)
	if task.open(0, directoryFlag, 0) != 3 || task.getdents64(3, 0, 128) != 80 {
		t.Fatal("read /dev")
	}
	// 跳过 . 和 .. 两条 24 字节记录。
	if mem[48+18] != 2 || string(mem[48+19:48+27]) != "urandom\x00" {
		t.Fatal("expected DT_CHR for urandom")
	}
}

func TestURandomMountBoundaries(t *testing.T) {
	dev := File{Name: "dev", Directory: true, Owner: &Owner{}, Mode: 0755}
	for _, files := range [][]File{
		nil,
		{{Name: "dev", Link: "other"}},
		{dev, {Name: "dev/urandom", Link: "other"}},
		{dev, {Name: "dev/urandom", Data: []byte("image")}},
	} {
		got, err := MountURandom(files)
		if err != nil || len(got) != len(files) {
			t.Fatalf("unexpected device mount: %+v, %v", got, err)
		}
		if len(got) == 2 && got[1].Link != "other" && string(got[1].Data) != "image" {
			t.Fatal("existing node was replaced")
		}
	}
	full := make([]File, MaxFiles)
	full[0] = dev
	if _, err := MountURandom(full); err == nil {
		t.Fatal("mounted beyond the guest file limit")
	}
}
