package linux

import (
	"bytes"
	"encoding/binary"
	"io"
	"strconv"
	"testing"

	"github.com/Sanjeever/lxnt/internal/cpu"
)

type liveFile struct{ *bytes.Reader }

func TestFileContentID(t *testing.T) {
	task := NewTask(data("file\x00"), io.Discard, io.Discard)
	if task.open(0, 0x42, 0600) != 3 || task.pwrite(3, 0, 4, 0) != 4 {
		t.Fatal("create file")
	}
	id := task.Files[0].ContentID()
	if id == nil || task.Files[0].ContentID() != id || task.pwrite(3, 99, 1, 0) != efault || task.Files[0].ContentID() != id {
		t.Fatal("failed write changed file identity")
	}
	check := func(operation string, ok bool) {
		t.Helper()
		next := task.Files[0].ContentID()
		if !ok || next == nil || next == id {
			t.Fatalf("%s failed to invalidate the cached data", operation)
		}
		id = next
	}
	check("overwrite", task.pwrite(3, 1, 1, 0) == 1)
	check("partial write", task.writeFile(task.fds[3].openFile, []buffer{{0, 1}, {99, 1}}) == 1)
	check("truncate", task.ftruncate(3, 2) == 0)
	check("grow", task.fallocate(3, 0, 0, 4) == 0)
	check("open O_TRUNC", task.open(0, 0x202, 0) == 4)
	check("reuse", task.close(4) == 0 && task.close(3) == 0 && task.unlink(0) == 0 && task.open(0, 0x42, 0600) == 3)
	if (&File{shm: true}).ContentID() != nil {
		t.Fatal("shared mapping received a reusable identity")
	}
}

func TestFileContentPartID(t *testing.T) {
	task := NewTask(data("file\x00"), io.Discard, io.Discard)
	const size = 3*ContentPartSize + 1
	if task.open(0, 0x42, 0600) != 3 || task.ftruncate(3, size) != 0 {
		t.Fatal("create file")
	}
	parts := func() [4]*byte {
		f := &task.Files[0]
		return [4]*byte{f.ContentPartID(0), f.ContentPartID(1), f.ContentPartID(2), f.ContentPartID(3)}
	}
	before := parts()
	if task.pwrite(3, 0, 2, ContentPartSize-1) != 2 {
		t.Fatal("cross-boundary write")
	}
	after := parts()
	if before[0] == after[0] || before[1] == after[1] || before[2] != after[2] || before[3] != after[3] {
		t.Fatal("wrong invalidation range")
	}
	if task.positionedWrite(task.fds[3].openFile, 3*ContentPartSize-1, []buffer{{1, 1}, {99, 1}}) != 1 {
		t.Fatal("partial vector write")
	}
	partial := parts()
	if partial[2] == after[2] || partial[3] != after[3] {
		t.Fatal("partially failed write must invalidate only bytes written")
	}
	if task.ftruncate(3, 1) != 0 || task.fallocate(3, 0, 0, size) != 0 {
		t.Fatal("truncate and extend")
	}
	for i, id := range parts() {
		if id == nil || id == partial[i] {
			t.Fatalf("reused truncated part %d", i)
		}
	}
	if task.pwrite(3, 0, 1, size+ContentPartSize) != 1 || task.Files[0].ContentPartID(4) == nil {
		t.Fatal("write beyond end did not grow the index")
	}
}

func TestOpenUnusedFlagBits(t *testing.T) {
	task := NewTask(data("probe\x00"), io.Discard, io.Discard)
	if fd := task.openAt(atFDCWD, 0, 0x1e8, 0640); fd != 3 {
		t.Fatalf("exclusive read-only create: %d", fd)
	}
	if task.fcntl(3, 3, 0) != largefileFlag || task.Files[0].Mode != 0640 || task.open(0, 0x1e8, 0640) != eexist {
		t.Fatal("unexpected file status, permissions or exclusive create")
	}
	if n, err := task.write(3, 0, 1); err != nil || n != ebadf {
		t.Fatalf("write through read-only descriptor: %d %v", n, err)
	}
	if task.open(0, 0x3c|2, 0) != 4 || task.fcntl(4, 3, 0) != largefileFlag|2 {
		t.Fatal("unused flags changed access mode")
	}
	if task.open(0, 0x3c|3, 0) != einval || task.open(0, 0x3c|0x4000, 0) != einval {
		t.Fatal("accepted unsupported access mode or O_DIRECT")
	}
}

func TestExclusiveCreate(t *testing.T) {
	mem := data("lock\x00dangling\x00file\x00/\x00")
	task := NewTask(mem, io.Discard, io.Discard)
	task.LoadFiles([]File{{Name: "dangling", Link: "missing"}, {Name: "file", Data: []byte("image")}})
	if got := task.open(0, 0x80c2, 0600); got != 3 {
		t.Fatalf("exclusive open = %d", got)
	}
	if task.fcntl(3, 3, 0) != 0x8002 || task.pwrite(3, 0, 4, 0) != 4 {
		t.Fatal("status flags or write")
	}
	for _, path := range []uint64{0, 5, 14, 19} {
		if got := task.open(path, 0x2c2, 0600); got != eexist {
			t.Fatalf("existing path %d = %d", path, got)
		}
	}
	if len(task.Files) != 3 || string(task.Files[2].Data) != "lock" || string(task.Files[1].Data) != "image" {
		t.Fatal("created a symlink target or truncated existing data")
	}
	if task.unlink(5) != eacces || task.unlink(14) != eacces || task.unlink(19) != eisdir {
		t.Fatal("removed image data or directory")
	}
	r := cpu.Registers{cpu.RAX: 87, cpu.RDI: 0}
	if _, _, err := task.Handle(&r); err != nil || int64(r[cpu.RAX]) != 0 || task.open(0, 0, 0) != enoent ||
		task.open(0, 0xc2, 0600) != 4 || task.written != 4 {
		t.Fatalf("unlink while open: %d %v", int64(r[cpu.RAX]), err)
	}
	if n, err := task.read(3, 0, 4); n != 4 || err != nil || string(mem[:4]) != "lock" || task.close(3) != 0 || task.written != 0 {
		t.Fatal("unlinked descriptor lifetime or quota")
	}
}

func TestUnlinkStickyDirectory(t *testing.T) {
	task := NewTask(data("tmp/lock\x00"), io.Discard, io.Discard)
	task.LoadFiles([]File{{Name: "tmp", Directory: true, Mode: 01777, Owner: &Owner{}}, {Name: "tmp/lock", Created: true, Owner: &Owner{UID: 42}}})
	if task.unlink(0) != eperm || task.FilesChanged {
		t.Fatal("removed another user's file")
	}
	task.uid = 42
	if task.unlink(0) != 0 || task.unlink(0) != enoent {
		t.Fatal("owner could not unlink file")
	}
}

func TestUnlinkAt(t *testing.T) {
	mem := make(data, 128)
	task := NewTask(mem, io.Discard, io.Discard)
	task.LoadFiles([]File{
		{Name: "run", Directory: true, Mode: 01777, Owner: &Owner{}},
		{Name: "run/link", Link: "pid"},
		{Name: "run/pid", Mode: 0600, Created: true, Data: []byte("42")},
		{Name: "run/other", Created: true, Owner: &Owner{UID: 42}},
	})
	copy(mem, "run\x00")
	if task.open(0, directoryFlag, 0) != 3 {
		t.Fatal("open directory")
	}
	copy(mem, "pid\x00")
	if task.openAt(3, 0, 0, 0) != 4 {
		t.Fatal("open file")
	}
	check := func(fd int32, path string, flags uint32, want int64) {
		t.Helper()
		copy(mem, path+"\x00")
		r := cpu.Registers{cpu.RAX: 263, cpu.RDI: uint64(fd), cpu.RSI: 0, cpu.RDX: uint64(flags)}
		if _, exit, err := task.Handle(&r); err != nil || exit || int64(r[cpu.RAX]) != want {
			t.Fatalf("unlinkat(%d, %q, %#x): %d, want %d, %v", fd, path, flags, int64(r[cpu.RAX]), want, err)
		}
	}
	check(atFDCWD, "/run/missing.pid", 0, enoent)
	check(-1, "pid", 0, ebadf)
	check(4, "pid", 0, enotdir)
	check(3, "", 0, enoent)
	check(3, "pid/", 0, enotdir)
	check(3, "pid", 0x100, einval)
	check(3, ".", 0x200, enosys)
	check(atFDCWD, "run", 0, eisdir)
	check(3, "link", 0, eacces)
	check(3, "other", 0, eperm)
	task.Files[0].Mode = 0555
	check(3, "pid", 0, eacces)
	if task.FilesChanged {
		t.Fatal("failed unlinkat changed files")
	}
	task.Files[0].Mode = 0777
	check(3, "pid", 0, 0)
	check(-1, "/run/pid", 0, enoent)
	if n, err := task.read(4, 0, 2); n != 2 || err != nil || string(mem[:2]) != "42" || !task.FilesChanged {
		t.Fatal("unlinkat lost open file or did not mark volume dirty")
	}
	check(-1, "/run/other", 0, 0)
}

func TestGuestOwnerAccess(t *testing.T) {
	task := NewTaskAs(data("cache/tmp\x00cache/file\x00"), io.Discard, io.Discard, Owner{})
	task.LoadFiles([]File{
		{Name: "cache", Directory: true, Mode: 0700, Owner: &Owner{}},
		{Name: "cache/file", Mode: 0600, Owner: &Owner{}},
	})
	if task.mkdir(0, 0700) != 0 || task.Files[2].Owner.UID != 0 || task.open(10, 0, 0) != 3 {
		t.Fatal("guest owner could not use private directory")
	}
	if task.open(10, 0x201, 0) != eacces {
		t.Fatal("truncated read-only image file")
	}
}

func TestGuestRootImageSearch(t *testing.T) {
	mem := make(data, 256)
	copy(mem, "store\x00store/private\x00store/new\x00")
	task := NewTaskAs(mem, io.Discard, io.Discard, Owner{})
	owner := &Owner{UID: 42, GID: 77}
	task.LoadFiles([]File{
		{Name: "store", Directory: true, Mode: 0750, Owner: owner, RootSearch: true},
		{Name: "store/private", Mode: 0600, Owner: owner},
	})
	if task.open(0, directoryFlag, 0) != 3 || task.getdents64(3, 64, 192) != 80 || task.stat(6, 64) != 0 {
		t.Fatal("guest root could not list or search image directory")
	}
	if task.open(6, 0, 0) != eacces || task.mkdir(20, 0700) != eacces || task.chmod(0, 0777) != enosys ||
		task.FilesChanged || task.Files[0].Mode != 0750 {
		t.Fatal("directory search granted private file access or changed the image")
	}
	if task.setID(&task.uid, 1000) != 0 || task.open(0, directoryFlag, 0) != eacces ||
		task.fchdir(3) != eacces || task.stat(6, 64) != eacces {
		t.Fatal("retained image search after dropping guest UID 0")
	}
}

func TestGuestRootSearchCreatedDirectories(t *testing.T) {
	mem := make(data, 272)
	copy(mem, "vol/db\x00")
	copy(mem[16:], "vol/db/base\x00")
	copy(mem[32:], "vol/db/base/item\x00")
	copy(mem[64:], "vol/db/new\x00")
	copy(mem[80:], "image\x00")
	owner := &Owner{UID: 999, GID: 999}
	task := NewTaskAs(mem, io.Discard, io.Discard, Owner{})
	task.LoadFiles([]File{
		{Name: "vol", Directory: true, Mode: 0755, Owner: &Owner{}},
		{Name: "vol/db", Directory: true, Created: true, Mode: 0700, Owner: &Owner{UID: 999}},
		{Name: "vol/db/base", Directory: true, Created: true, Mode: 0700, Owner: owner},
		{Name: "vol/db/base/item", Created: true, Mode: 0700, Owner: owner},
		{Name: "image", Directory: true, Mode: 0700, Owner: owner},
	})
	if err := task.MountVolume("vol", func([]File) error { return nil }, true); err != nil {
		t.Fatal(err)
	}
	if got := task.open(0, directoryFlag, 0); got != 3 {
		t.Fatalf("open restored directory: %d", got)
	}
	if n := task.getdents64(3, 128, 144); n != 72 || string(mem[195:200]) != "base\x00" {
		t.Fatalf("directory listing: %d %q", n, mem[195:200])
	}
	if task.access(16, 5) != 0 || task.stat(16, 128) != 0 || binary.LittleEndian.Uint32(mem[152:]) != 040700 ||
		binary.LittleEndian.Uint32(mem[156:]) != 999 || binary.LittleEndian.Uint32(mem[160:]) != 999 || task.stat(32, 128) != 0 {
		t.Fatal("nested directory search or metadata")
	}
	if task.access(0, 2) != eacces || task.open(64, 0x41, 0600) != eacces || task.mkdir(64, 0700) != eacces ||
		task.unlink(32) != eacces || task.FilesChanged {
		t.Fatal("search granted directory writes")
	}
	if task.open(32, 0, 0) != eacces || task.open(32, 1, 0) != eacces || task.access(32, 1) != eacces ||
		task.open(80, directoryFlag, 0) != eacces || task.chdir(80) != eacces {
		t.Fatal("search granted access to a private file or image directory")
	}
	if task.setID(&task.uid, 1000) != 0 || task.open(0, directoryFlag, 0) != eacces ||
		task.fchdir(3) != eacces || task.stat(16, 128) != eacces {
		t.Fatal("retained directory access after dropping guest UID 0")
	}
}

func TestRenameRequiresWritableParents(t *testing.T) {
	task := NewTaskAs(data("dir/a\x00b\x00"), io.Discard, io.Discard, Owner{})
	task.LoadFiles([]File{
		{Name: "dir", Directory: true, Created: true, Mode: 0711, Owner: &Owner{UID: 999}},
		{Name: "dir/a", Created: true},
		{Name: "b", Created: true},
	})
	if got := task.rename(0, 6); got != eacces || task.FilesChanged {
		t.Fatalf("rename from unwritable directory: %d", got)
	}
	if got := task.rename(6, 0); got != eacces || task.FilesChanged {
		t.Fatalf("rename over file in unwritable directory: %d", got)
	}
}

func TestGuestDirectoryChown(t *testing.T) {
	mem := make(data, 256)
	copy(mem, "tmp\x00alias\x00image\x00")
	task := NewTaskAs(mem, io.Discard, io.Discard, Owner{})
	task.LoadFiles([]File{{Name: "alias", Link: "tmp"}, {Name: "image", Directory: true, Owner: &Owner{}, Mode: 0755}})
	if task.mkdir(0, 0700) != 0 {
		t.Fatal("mkdir")
	}
	change := func(path, uid, gid uint64, want int64) {
		t.Helper()
		r := cpu.Registers{cpu.RAX: 92, cpu.RDI: path, cpu.RSI: uid, cpu.RDX: gid}
		if _, exit, err := task.Handle(&r); err != nil || exit || int64(r[cpu.RAX]) != want {
			t.Fatalf("chown: %d, %v", int64(r[cpu.RAX]), err)
		}
	}
	change(4, 101, 0xffffffff, 0)
	change(0, ^uint64(0), 42, 0)
	change(10, 101, 42, enosys)
	task.uid = 101
	change(0, 102, 42, eperm)
	if task.stat(0, 32) != 0 || binary.LittleEndian.Uint32(mem[60:]) != 101 ||
		binary.LittleEndian.Uint32(mem[64:]) != 42 || task.chdir(0) != 0 || *task.Files[1].Owner != (Owner{}) {
		t.Fatal("directory ownership or access")
	}
}

func TestChmodRegularFile(t *testing.T) {
	mem := data("config\x00import\x00")
	task := NewTask(mem, io.Discard, io.Discard)
	task.LoadFiles([]File{{Name: "import", Mode: 0644, Owner: &Owner{}}})
	if task.open(0, 0x42, 0644) != 3 || task.close(3) != 0 {
		t.Fatal("create config")
	}
	task.SyncVolume = func([]File) error { return nil }
	task.FilesChanged = false
	change := func(path, mode uint64, want int64) {
		t.Helper()
		r := cpu.Registers{cpu.RAX: 90, cpu.RDI: path, cpu.RSI: mode}
		if _, _, err := task.Handle(&r); err != nil || int64(r[cpu.RAX]) != want {
			t.Fatalf("chmod(%d, %o) = %d, %v", path, mode, int64(r[cpu.RAX]), err)
		}
	}
	change(7, 0600, enosys)
	change(0, 04755, enosys)
	change(0, 0666, enosys)
	task.uid++
	change(0, 0600, eperm)
	if task.FilesChanged || task.Files[1].Mode != 0644 {
		t.Fatal("failed chmod changed volume")
	}
	task.uid--
	change(0, 0600, 0)
	if !task.FilesChanged || task.Files[1].Mode != 0600 {
		t.Fatal("missing volume change")
	}
	task.uid++
	if task.open(0, 0, 0) != eacces {
		t.Fatal("non-owner could read private file")
	}
	task.uid = 0
	change(0, 0755, 0)
	if task.Files[1].canExecute(task.Identity()) {
		t.Fatal("chmod granted executable import status")
	}
}

func TestDescriptorMetadata(t *testing.T) {
	mem := make(data, 256)
	copy(mem, "vol/item\x00vol/dir\x00image\x00/\x00")
	task := NewTaskAs(mem, io.Discard, io.Discard, Owner{})
	task.LoadFiles([]File{
		{Name: "vol", Directory: true, Mode: 0755, Owner: &Owner{}},
		{Name: "image", Mode: 0644, Owner: &Owner{}},
	})
	if err := task.MountVolume("vol", func([]File) error { return nil }, true); err != nil {
		t.Fatal(err)
	}
	if task.open(0, 0x42, 0600) != 3 || task.mkdir(9, 0700) != 0 || task.open(9, directoryFlag, 0) != 4 ||
		task.open(17, 0, 0) != 5 || task.open(23, directoryFlag, 0) != 6 {
		t.Fatal("open file, directory, snapshot and root")
	}
	call := func(nr, fd, a, b uint64, want int64) {
		t.Helper()
		r := cpu.Registers{cpu.RAX: nr, cpu.RDI: fd, cpu.RSI: a, cpu.RDX: b}
		if _, exit, err := task.Handle(&r); err != nil || exit || int64(r[cpu.RAX]) != want {
			t.Fatalf("syscall %d fd %d: %d %v, want %d", nr, fd, int64(r[cpu.RAX]), err, want)
		}
	}
	check := func(fd uint64, mode, uid, gid uint32) {
		t.Helper()
		call(5, fd, 64, 0, 0)
		le := binary.LittleEndian
		if le.Uint32(mem[88:]) != mode || le.Uint32(mem[92:]) != uid || le.Uint32(mem[96:]) != gid {
			t.Fatalf("fstat %d: mode %o uid %d gid %d", fd, le.Uint32(mem[88:]), le.Uint32(mem[92:]), le.Uint32(mem[96:]))
		}
	}
	task.FilesChanged = false
	for _, nr := range []uint64{91, 93} {
		call(nr, ^uint64(0), 0, 0, ebadf)
		for _, fd := range []uint64{1, 5, 6} {
			call(nr, fd, 0, 0, enosys)
		}
	}
	call(91, 3, 04755, 0, enosys)
	call(91, 3, 0666, 0, enosys)
	if task.FilesChanged {
		t.Fatal("failed operation changed volume")
	}
	call(93, 3, 33, 33, 0)
	if !task.FilesChanged {
		t.Fatal("fchown did not mark volume dirty")
	}
	task.FilesChanged = false
	call(91, 3, 0644, 0, 0)
	if !task.FilesChanged {
		t.Fatal("fchmod did not mark volume dirty")
	}
	check(3, 0100644, 33, 33)
	call(93, 4, 33, ^uint64(0), 0)
	call(91, 4, 01755, 0, 0)
	check(4, 041755, 33, 0)
	task.uid, task.gid = 33, 33
	call(93, 3, 34, 33, eperm)
	call(93, 3, ^uint64(0), 42, eperm)
	call(93, 3, ^uint64(0), 33, 0)
	call(91, 3, 0755, 0, 0)
	if task.Files[2].canExecute(task.Identity()) {
		t.Fatal("fchmod granted executable import status")
	}
	task.uid = 34
	task.FilesChanged = false
	call(91, 3, 0600, 0, eperm)
	call(93, 3, 34, 33, eperm)
	check(3, 0100755, 33, 33)
	if task.FilesChanged {
		t.Fatal("non-owner changed volume")
	}
}

func TestDirectoryMetadataAt(t *testing.T) {
	mem := data("data\x00image\x00")
	task := NewTaskAs(mem, io.Discard, io.Discard, Owner{})
	task.LoadFiles([]File{{Name: "image", Directory: true, Owner: &Owner{}, Mode: 0755}})
	if task.mkdir(0, 0755) != 0 {
		t.Fatal("mkdir")
	}
	for _, tc := range []struct {
		nr, dir, path, id, group, flags uint64
		want                            int64
	}{
		{268, 0xffffff9c, 0, 0700, 0, 0, 0},
		{268, 0xffffff9c, 5, 0700, 0, 0, enosys},
		{260, 0xffffff9c, 0, 999, 0xffffffff, 0x100, 0},
		{260, 0xffffff9c, 0, 88, 0xffffffff, 0x200, einval},
		{452, 0xffffff9c, 0, 0700, 0x100, 0, 0},
		{452, 0xffffff9c, 0, 0777, 0x200, 0, einval},
		{260, 0xffffff9c, 0, 999, 0xffffffff, 0, 0},
		{268, 3, 0, 0777, 0, 0, ebadf},
	} {
		r := cpu.Registers{cpu.RAX: tc.nr, cpu.RDI: tc.dir, cpu.RSI: tc.path, cpu.RDX: tc.id, cpu.R10: tc.group, cpu.R8: tc.flags}
		if _, _, err := task.Handle(&r); err != nil || int64(r[cpu.RAX]) != tc.want {
			t.Fatalf("%+v: %d %v", tc, int64(r[cpu.RAX]), err)
		}
	}
	if task.Files[1].Mode != 0700 || task.Files[1].Owner.UID != 999 || task.Files[1].Owner.GID != 0 || task.Files[0].Mode != 0755 {
		t.Fatalf("metadata: %+v", task.Files)
	}
	task.uid = 1000
	r := cpu.Registers{cpu.RAX: 268, cpu.RDI: 0xffffff9c, cpu.RDX: 0777}
	if _, _, err := task.Handle(&r); err != nil || int64(r[cpu.RAX]) != eperm || task.Files[1].Mode != 0700 {
		t.Fatalf("changed another user's directory %d %v", int64(r[cpu.RAX]), err)
	}
	task.uid = 999
	r = cpu.Registers{cpu.RAX: 90, cpu.RDI: 0, cpu.RSI: 0750}
	if _, _, err := task.Handle(&r); err != nil || int64(r[cpu.RAX]) != 0 || task.Files[1].Mode != 0750 {
		t.Fatalf("chmod by directory owner: %d %v", int64(r[cpu.RAX]), err)
	}
}

func TestNoFollowMetadataAt(t *testing.T) {
	mem := data("dir\x00file\x00link\x00\x00/dir/file\x00")
	task := NewTaskAs(mem, io.Discard, io.Discard, Owner{})
	task.LoadFiles([]File{
		{Name: "dir", Directory: true, Mode: 0755, Owner: &Owner{}},
		{Name: "dir/link", Link: "file"},
		{Name: "dir/file", Created: true, Mode: 0600},
	})
	if task.open(0, directoryFlag, 0) != 3 {
		t.Fatal("open directory")
	}
	for _, tc := range []struct {
		nr, fd, path, value, arg4, arg5 uint64
		want                            int64
	}{
		{452, 3, 4, 0644, 0x100, 0, 0},
		{260, 3, 4, 33, 33, 0x100, 0},
		{452, 3, 9, 0700, 0x100, 0, -95},
		{260, 3, 9, 0, 0, 0x100, enosys},
		{452, 3, 14, 0700, 0, 0, enoent},
		{452, 99, 15, 0644, 0, 0, 0},
		{452, 3, 9, 0640, 0, 0, 0},
	} {
		r := cpu.Registers{cpu.RAX: tc.nr, cpu.RDI: tc.fd, cpu.RSI: tc.path, cpu.RDX: tc.value, cpu.R10: tc.arg4, cpu.R8: tc.arg5}
		if _, _, err := task.Handle(&r); err != nil || int64(r[cpu.RAX]) != tc.want {
			t.Fatalf("%+v: %d %v", tc, int64(r[cpu.RAX]), err)
		}
	}
	if f := task.Files[2]; f.Mode != 0640 || f.Owner.UID != 33 || f.Owner.GID != 33 {
		t.Fatalf("target: %+v", f)
	}
}

func TestGuestMkdir(t *testing.T) {
	mem := make(data, 256)
	task := NewTask(mem, io.Discard, io.Discard)
	task.LoadFiles([]File{
		{Name: "cache", Directory: true, Mode: 0755, Owner: &Owner{}},
		{Name: "work", Directory: true, Mode: 02777, Owner: &Owner{GID: 42}},
		{Name: "alias", Link: "missing"},
	})
	check := func(path string, want int64) {
		t.Helper()
		copy(mem, path+"\x00")
		r := cpu.Registers{cpu.RAX: 83, cpu.RDI: 0, cpu.RSI: 0777}
		if _, exit, err := task.Handle(&r); err != nil || exit || int64(r[cpu.RAX]) != want {
			t.Fatalf("mkdir %q: %d, %v", path, int64(r[cpu.RAX]), err)
		}
	}
	check("/cache/tmp", eacces)
	check("/missing/tmp", enoent)
	check("/alias", eexist)
	check("/", eexist)
	check("/work/tmp/", 0)
	check("/work/tmp", eexist)
	if len(task.Files) != 4 || task.Files[3].Mode != 02755 || task.Files[3].Owner.GID != 42 || task.chdir(0) != 0 {
		t.Fatal("missing directory, umask or inherited group")
	}
	copy(mem, "item\x00")
	if task.open(0, 0x41, 0600) != 3 || task.Files[4].Name != "work/tmp/item" {
		t.Fatal("create file in new directory")
	}
	task.Files = append(task.Files, make([]File, MaxFiles-len(task.Files))...)
	for i := 5; i < MaxFiles; i++ {
		task.Files[i].Name = strconv.Itoa(i)
	}
	check("full", enospc)
}

func TestMkdirAt(t *testing.T) {
	mem := make(data, 128)
	copy(mem, "store\x00")
	task := NewTask(mem, io.Discard, io.Discard)
	task.LoadFiles([]File{{Name: "store", Directory: true, Mode: 02777, Owner: &Owner{GID: 42}}})
	if task.open(0, 0, 0) != 3 {
		t.Fatal("open directory")
	}
	check := func(fd int32, path string, want int64) {
		t.Helper()
		copy(mem, path+"\x00")
		r := cpu.Registers{cpu.RAX: 258, cpu.RDI: uint64(fd), cpu.RSI: 0, cpu.RDX: 0777}
		if _, exit, err := task.Handle(&r); err != nil || exit || int64(r[cpu.RAX]) != want {
			t.Fatalf("mkdirat(%d, %q): %d, %v", fd, path, int64(r[cpu.RAX]), err)
		}
	}
	check(-1, "absent", ebadf)
	check(1, "file", enotdir)
	check(3, "", enoent)
	check(3, "nested/", 0)
	check(atFDCWD, "store/nested", eexist)
	check(-1, "/store/absolute", 0)
	if len(task.Files) != 3 || task.Files[1].Name != "store/nested" || task.Files[1].Mode != 02755 || task.Files[1].Owner.GID != 42 {
		t.Fatal("wrong parent, mask or inherited group")
	}
	task.Files[0].Mode = 0700
	check(3, "denied", eacces)
}

func TestPositionedWriteVectors(t *testing.T) {
	mem := make(data, 64)
	copy(mem[48:], "abcd\x00")
	for i, v := range []uint64{48, 2, ^uint64(0), 0, 50, 2} {
		binary.LittleEndian.PutUint64(mem[i*8:], v)
	}
	task := NewTask(mem, io.Discard, io.Discard)
	if task.open(48, 0x42, 0600) != 3 || task.dup2(3, 4) != 4 || task.open(48, 0x401, 0) != 5 || task.open(48, 0, 0) != 6 {
		t.Fatal("open file")
	}
	write := func(fd, count, offset uint64, want int64) {
		t.Helper()
		r := cpu.Registers{cpu.RAX: 296, cpu.RDI: fd, cpu.RDX: count, cpu.R10: offset}
		if _, exit, err := task.Handle(&r); err != nil || exit || int64(r[cpu.RAX]) != want {
			t.Fatalf("pwritev(%d, %d, %d) = %d, %v", fd, count, offset, int64(r[cpu.RAX]), err)
		}
	}
	write(4, 3, 1, 4)
	write(5, 1, 1, 2)
	write(3, 3, 1<<32, enospc)
	write(3, 3, ^uint64(0), einval)
	write(3, 1025, 0, einval)
	write(3, 5, 0, efault)
	write(3, 0, 0, 0)
	write(6, 1, 0, ebadf)
	write(7, 1, 0, ebadf)
	write(2, 1, 0, espipe)
	binary.LittleEndian.PutUint64(mem[32:], 64)
	write(3, 3, 7, 2)
	if task.fds[3].cursor != 0 || task.fds[5].cursor != 0 || task.written != 9 || string(task.Files[0].Data) != "\x00abcdabab" {
		t.Fatalf("pwritev data %q, quota %d", task.Files[0].Data, task.written)
	}
	binary.LittleEndian.PutUint64(mem[32:], 50)
	task.written = MaxWritten - 3
	write(4, 3, 9, 3)
	write(4, 1, 12, enospc)
	if task.written != MaxWritten || string(task.Files[0].Data[9:]) != "abc" || task.fds[3].cursor != 0 {
		t.Fatal("partial vector write at quota")
	}
}

func TestPositionedWrite(t *testing.T) {
	mem := data("pid\x00abc")
	task := NewTask(mem, io.Discard, io.Discard)
	if task.open(0, 0x42, 0600) != 3 || task.dup2(3, 4) != 4 || task.open(0, 0x401, 0) != 5 || task.open(0, 0, 0) != 6 {
		t.Fatal("open file")
	}
	for _, tc := range []struct {
		fd, addr, offset uint64
		want             int64
	}{
		{4, 4, 1, 3}, {5, 4, 0, 3}, {3, 4, 1 << 32, enospc}, {3, 4, ^uint64(0), einval},
		{3, 7, 0, efault}, {6, 4, 0, ebadf}, {7, 4, 0, ebadf}, {2, 4, 0, -29},
	} {
		r := cpu.Registers{cpu.RAX: 18, cpu.RDI: tc.fd, cpu.RSI: tc.addr, cpu.RDX: 3, cpu.R10: tc.offset}
		if _, exit, err := task.Handle(&r); err != nil || exit || int64(r[cpu.RAX]) != tc.want {
			t.Fatalf("pwrite %+v: %d, %v", tc, int64(r[cpu.RAX]), err)
		}
	}
	if task.fds[3].cursor != 0 || task.fds[5].cursor != 0 || task.written != 7 || string(task.Files[0].Data) != "\x00abcabc" {
		t.Fatalf("pwrite data %q, quota %d", task.Files[0].Data, task.written)
	}
}

func TestFileSeek(t *testing.T) {
	mem := data("passwd\x00--")
	task := NewTask(mem, io.Discard, io.Discard)
	task.LoadFiles([]File{{Name: "passwd", Data: []byte("root")}})
	if task.open(0, 0, 0) != 3 || task.dup2(3, 4) != 4 || task.open(0, 0, 0) != 5 {
		t.Fatal("open")
	}
	for _, tc := range []struct {
		fd     uint64
		offset int64
		whence uint64
		want   int64
	}{
		{3, 0, 0, 0}, {3, -1, 2, 3}, {4, -2, 1, 1}, {5, 0, 1, 0},
		{4, -2, 1, einval}, {3, 0, 3, enosys}, {3, 0, 1, 1}, {4, 1 << 40, 0, 1 << 40},
		{3, 1<<63 - 1, 1, einval}, {4, 0, 1, 1 << 40}, {3, 0, 0, 0}, {6, 0, 0, ebadf}, {1, 0, 0, -29},
	} {
		r := cpu.Registers{cpu.RAX: 8, cpu.RDI: tc.fd, cpu.RSI: uint64(tc.offset), cpu.RDX: tc.whence}
		if _, _, err := task.Handle(&r); err != nil || int64(r[cpu.RAX]) != tc.want {
			t.Fatalf("lseek %+v: %d %v", tc, int64(r[cpu.RAX]), err)
		}
	}
	if n, err := task.read(4, 7, 2); n != 2 || err != nil || string(mem[7:]) != "ro" || task.fds[3].cursor != 2 || task.fds[5].cursor != 0 {
		t.Fatalf("read after seek: %q %v", mem[7:], err)
	}
}

func TestPositionedRead(t *testing.T) {
	mem := make(data, 32)
	copy(mem, "config\x00")
	task := NewTask(mem, io.Discard, io.Discard)
	task.LoadFiles([]File{{Name: "config", Data: []byte("abcdef")}})
	if task.open(0, 0, 0) != 3 || task.dup2(3, 4) != 4 {
		t.Fatal("open and duplicate")
	}
	if n, err := task.read(3, 8, 1); n != 1 || err != nil {
		t.Fatalf("read: %d, %v", n, err)
	}
	for _, tc := range []struct {
		fd, addr, offset uint64
		want             int64
	}{
		{4, 9, 3, 3}, {3, 31, 1, 1}, {4, 32, 0, efault}, {4, 12, 1 << 32, 0},
		{3, 12, ^uint64(0), einval}, {5, 12, 0, ebadf}, {0, 12, 0, -29},
	} {
		r := cpu.Registers{cpu.RAX: 17, cpu.RDI: tc.fd, cpu.RSI: tc.addr, cpu.RDX: 5, cpu.R10: tc.offset}
		if _, exit, err := task.Handle(&r); err != nil || exit || int64(r[cpu.RAX]) != tc.want {
			t.Fatalf("pread %+v: %d, %v", tc, int64(r[cpu.RAX]), err)
		}
	}
	if n, err := task.read(4, 12, 1); n != 1 || err != nil || string(mem[8:13]) != "adefb" || mem[31] != 'b' {
		t.Fatalf("shared offset or data: %q, %v", mem, err)
	}
}

func TestOpenStandardOutputLinks(t *testing.T) {
	var out, errout bytes.Buffer
	task := NewTask(data("log\x00/dev/stdout\x00/dev/stderr\x00"), &out, &errout)
	task.LoadFiles([]File{
		{Name: "dev", Directory: true, Mode: 0755, Owner: &Owner{}},
		{Name: "log", Link: "/dev/stderr"},
	})
	if task.open(0, 0x80441, 0644) != 3 || task.fcntl(3, 1, 0) != 1 ||
		task.dup2(1, 2) != 2 || task.open(16, 1, 0) != 4 || task.open(4, 1, 0) != 5 {
		t.Fatal("open output links before and after redirect")
	}
	for fd := uint32(3); fd <= 5; fd++ {
		if n, err := task.write(fd, 0, 3); n != 3 || err != nil {
			t.Fatalf("write fd %d: %d, %v", fd, n, err)
		}
	}
	if errout.String() != "log" || out.String() != "loglog" || task.FilesChanged {
		t.Fatalf("stdout %q, stderr %q", out.String(), errout.String())
	}
	if task.close(2) != 0 || task.open(0, 0x41, 0644) != enoent || task.open(4, 0x10000, 0) != enotdir {
		t.Fatal("closed output or directory lookup")
	}
	task.Files = append(task.Files, File{Name: "dev/stdout"})
	if task.open(4, 1, 0) != eacces {
		t.Fatal("bypassed an existing read-only node")
	}
}

func TestNullDevice(t *testing.T) {
	mem := make(data, 256)
	copy(mem, "/dev/null\x00alias\x00")
	task := NewTask(mem, io.Discard, io.Discard)
	files, err := MountNull([]File{
		{Name: "dev", Directory: true, Owner: &Owner{}, Mode: 0755},
		{Name: "alias", Link: "dev/null"},
	})
	if err != nil {
		t.Fatal(err)
	}
	task.LoadFiles(files)
	if task.open(0, 0x241, 0666) != 3 || task.dup2(3, 2) != 2 || task.close(3) != 0 || task.open(10, 0, 0) != 3 {
		t.Fatal("redirect stderr and open device via symlink")
	}
	if n, err := task.write(2, 0, 9); n != 9 || err != nil || task.FilesChanged || task.written != 0 {
		t.Fatalf("discard: %d, %v", n, err)
	}
	if n, err := task.read(3, 0, 9); n != 0 || err != nil {
		t.Fatalf("expected EOF: %d, %v", n, err)
	}
	if n, _ := task.write(3, 0, 1); n != ebadf {
		t.Fatal("write to read-only descriptor")
	}
	if task.stat(0, 32) != 0 || binary.LittleEndian.Uint32(mem[56:]) != 0o020666 ||
		binary.LittleEndian.Uint64(mem[72:]) != 0x103 || binary.LittleEndian.Uint64(mem[80:]) != 0 {
		t.Fatal("expected empty character device 1:3")
	}
	if got := task.mmap([6]uint64{0, 4096, 1, 2, 3}); got != enodev {
		t.Fatalf("device mapping returned %d", got)
	}
}

func TestNullMountBoundaries(t *testing.T) {
	files := make([]File, MaxFiles)
	files[0] = File{Name: "dev", Directory: true}
	if _, err := MountNull(files); err == nil {
		t.Fatal("mounted beyond the guest file limit")
	}
	files[1] = File{Name: "dev/null", Link: "/target"}
	if got, err := MountNull(files[:2]); err != nil || len(got) != 2 || got[1].Link != "/target" {
		t.Fatal("existing dev/null was replaced")
	}
}

func TestLargeGuestTree(t *testing.T) {
	files := make([]File, MaxLargeFiles-3)
	for i := range files {
		files[i].Name = strconv.Itoa(i)
	}
	files[0] = File{Name: "dev", Directory: true, Owner: &Owner{}, Mode: 0755}
	files[1] = File{Name: "etc", Directory: true, Owner: &Owner{}, Mode: 0755}
	files, err := MountHosts(files, "127.0.0.1 localhost\n")
	if err != nil {
		t.Fatal(err)
	}
	files, err = MountNull(files)
	if err != nil {
		t.Fatal(err)
	}
	task := NewTask(data("dev/null\x00last\x00extra\x00"), io.Discard, io.Discard)
	task.LoadFiles(files)
	if task.open(0, 0, 0) != 3 || task.close(3) != 0 {
		t.Fatal("open and close device beyond default limit")
	}
	if task.open(9, 0x42, 0600) != 3 || task.close(3) != 0 || len(task.Files) != MaxLargeFiles {
		t.Fatal("create and close last file")
	}
	if got := task.open(14, 0x42, 0600); got != enospc {
		t.Fatalf("create over limit = %d", got)
	}
}

func TestWritableFileBudget(t *testing.T) {
	task := NewTask(data("wal\x00"), io.Discard, io.Discard)
	if task.open(0, 0x42, 0600) != 3 || task.fallocate(3, 0, 0, MaxWritten+1) != enospc {
		t.Fatal("default quota")
	}
	if task.SetWritableMiB(225) == nil || task.SetWritableMiB(-1) == nil || task.SetWritableMiB(17) != nil {
		t.Fatal("budget range")
	}
	if task.fallocate(3, 0, 0, 17<<20) != 0 || task.pwrite(3, 0, 1, 17<<20) != enospc ||
		task.SetWritableMiB(16) == nil || task.written != 17<<20 {
		t.Fatal("file limit or existing usage")
	}
	if task.SetWritableMiB(48) != nil || task.pwrite(3, 0, 2, 48<<20-1) != 1 ||
		task.written != 48<<20 || task.pwrite(3, 0, 1, 48<<20) != enospc {
		t.Fatal("short write at 48 MiB")
	}
	if task.SetWritableMiB(144) != nil || task.writeLimit != 144<<20 || task.fallocate(3, 0, 0, 144<<20+1) != enospc {
		t.Fatal("144 MiB writable budget")
	}
	if task.SetWritableMiB(192) != nil || task.writeLimit != 192<<20 || task.fallocate(3, 0, 0, 192<<20+1) != enospc {
		t.Fatal("192 MiB writable budget")
	}
	if task.SetWritableMiB(224) != nil || task.writeLimit != 224<<20 || task.fallocate(3, 0, 0, 224<<20+1) != enospc {
		t.Fatal("maximum writable budget")
	}
}

func TestFtruncate(t *testing.T) {
	task := NewTask(data("session\x00image\x00"), io.Discard, io.Discard)
	task.LoadFiles([]File{{Name: "image", Data: []byte("original")}})
	call := func(fd uint64, size int64) int64 {
		t.Helper()
		r := cpu.Registers{cpu.RAX: 77, cpu.RDI: fd, cpu.RSI: uint64(size)}
		if _, exit, err := task.Handle(&r); exit || err != nil {
			t.Fatalf("ftruncate: exit=%v err=%v", exit, err)
		}
		return int64(r[cpu.RAX])
	}
	if task.open(0, 0x42, 0600) != 3 || task.open(0, 0, 0) != 4 || task.open(8, 0, 0) != 5 || task.dup2(3, 6) != 6 {
		t.Fatal("open session")
	}
	if n, err := task.write(3, 0, 7); n != 7 || err != nil {
		t.Fatalf("write session: %d %v", n, err)
	}
	task.FilesChanged = false
	if got := call(6, 2); got != 0 {
		t.Fatalf("shrink via dup: %d", got)
	}
	if !task.FilesChanged || task.written != 2 || task.seek(3, 0, io.SeekCurrent) != 7 || task.seek(4, 0, io.SeekEnd) != 2 {
		t.Fatal("size, accounting or offset after shrink")
	}
	task.FilesChanged = false
	if call(7, 0) != ebadf || call(7, -1) != einval || call(1, 0) != einval || call(3, -1) != einval ||
		call(4, 0) != einval || call(5, 0) != einval || call(3, 1<<63-1) != enospc || call(3, 2) != 0 {
		t.Fatal("invalid or unchanged size")
	}
	if task.FilesChanged || task.written != 2 || string(task.Files[0].Data) != "original" || string(task.Files[1].Data) != "se" {
		t.Fatal("failed truncate modified data or quota")
	}
	if call(3, 5) != 0 || !task.FilesChanged || task.written != 5 || string(task.Files[1].Data) != "se\x00\x00\x00" ||
		task.seek(6, 0, io.SeekCurrent) != 7 || task.seek(4, 0, io.SeekCurrent) != 2 {
		t.Fatal("zero extension or offset")
	}
	if call(3, 0) != 0 || task.written != 0 || task.seek(4, 0, io.SeekEnd) != 0 || task.pwrite(3, 0, 7, 0) != 7 {
		t.Fatal("truncate and rewrite")
	}
	if task.unlink(0) != 0 || call(6, 1) != 0 || task.written != 1 || task.close(3) != 0 ||
		task.close(4) != 0 || task.close(6) != 0 || task.written != 0 {
		t.Fatal("unlinked file quota")
	}
}

func TestFallocate(t *testing.T) {
	task := NewTask(data("dev/shm/a\x00out\x00"), io.Discard, io.Discard)
	task.LoadFiles([]File{{Name: "dev", Directory: true, Owner: &Owner{}, Mode: 0755}})
	if err := task.MountSharedMemory(8192); err != nil {
		t.Fatal(err)
	}
	call := func(fd, mode, off, size uint64) int64 {
		t.Helper()
		r := cpu.Registers{cpu.RAX: 285, cpu.RDI: fd, cpu.RSI: mode, cpu.RDX: off, cpu.R10: size}
		if _, _, err := task.Handle(&r); err != nil {
			t.Fatal(err)
		}
		return int64(r[cpu.RAX])
	}
	if task.open(0, 0x42, 0600) != 3 || task.open(0, 0, 0) != 4 || task.open(10, 0x41, 0600) != 5 {
		t.Fatal("open files")
	}
	if call(6, 0, 0, 1) != ebadf || call(4, 0, 0, 1) != ebadf || call(3, 1, 0, 1) != -95 ||
		call(3, 0, 0, 0) != einval || call(3, 0, ^uint64(0), 1) != einval || call(3, 0, 1, 1<<63-1) != -27 {
		t.Fatal("invalid fallocate")
	}
	if task.pwrite(3, 0, 3, 0) != 3 || call(3, 0, 4095, 2) != 0 || call(3, 0, 0, 2) != 0 ||
		call(3, 0, 8192, 1) != enospc || call(5, 0, 0, 7) != 0 {
		t.Fatal("allocation or quota")
	}
	b := task.Files[task.fds[4].node-1].Data
	if len(b) != 4097 || string(b[:3]) != "dev" || !bytes.Equal(b[3:], make([]byte, 4094)) ||
		task.shmWritten != 8192 || task.written != 7 || task.fds[3].cursor != 0 {
		t.Fatal("data, accounting or offset changed")
	}
}

func TestSharedMemoryFiles(t *testing.T) {
	mem := data("dev/shm/a\x00dev/shm/b\x00out\x00")
	files := []File{{Name: "dev", Directory: true, Owner: &Owner{}, Mode: 0755}}
	task := NewTask(mem, io.Discard, io.Discard)
	task.LoadFiles(files)
	if err := task.MountSharedMemory(4096); err != nil {
		t.Fatal(err)
	}
	if task.open(0, 0x42, 0600) != 3 || task.open(10, 0x42, 0600) != 4 || task.open(20, 0x42, 0600) != 5 {
		t.Fatal("create files")
	}
	if task.ftruncate(3, 1) != 0 || task.shmWritten != 4096 || task.ftruncate(4, 1) != enospc ||
		task.ftruncate(3, 0) != 0 || task.shmWritten != 0 || task.written != 0 {
		t.Fatal("truncate shared memory quota")
	}
	if task.pwrite(3, 0, 1, 0) != 1 || task.pwrite(4, 0, 1, 0) != enospc || task.pwrite(5, 0, 1, 0) != 1 {
		t.Fatal("shared memory must charge whole pages independently of regular files")
	}
	if task.pwrite(3, 0, 2, 4095) != 1 || task.pwrite(3, 0, 1, 4096) != enospc {
		t.Fatal("partial write at mount limit")
	}
	if task.rename(0, 20) != -18 || task.rename(20, 10) != -18 {
		t.Fatal("cross-mount rename")
	}
	if task.rename(10, 0) != 0 || task.pwrite(4, 0, 1, 0) != enospc || task.close(3) != 0 || task.pwrite(4, 0, 1, 0) != 1 {
		t.Fatal("unlinked open file must hold quota until last close")
	}
	if task.open(0, 0x201, 0) != 3 || task.shmWritten != 0 || task.written != 1 {
		t.Fatal("truncate charged the wrong mount")
	}
	next := NewTask(mem, io.Discard, io.Discard)
	next.LoadFiles(task.Files)
	if err := next.MountSharedMemory(4096); err != nil || next.open(0, 0, 0) != enoent || next.open(20, 0, 0) != 3 {
		t.Fatalf("temporary mount after restart: %v", err)
	}
}

func TestImageVolumeAfterUserSwitch(t *testing.T) {
	for _, imageMetadata := range []bool{true, false} {
		task := NewTaskAs(data("store/item\x00"), io.Discard, io.Discard, Owner{})
		task.LoadFiles([]File{{Name: "store", Directory: true, Mode: 0700, Owner: &Owner{UID: 42, GID: 7}}})
		if err := task.MountVolume("store", func([]File) error { return nil }, imageMetadata); err != nil {
			t.Fatal(err)
		}
		if task.setID(&task.gid, 8) != 0 || task.setID(&task.uid, 42) != 0 {
			t.Fatal("could not drop guest privileges")
		}
		fd := task.open(0, 0x41, 0600)
		if !imageMetadata {
			if fd != eacces {
				t.Fatalf("unexpected access to private root volume: %d", fd)
			}
			continue
		}
		if fd != 3 || task.Files[1].Owner.UID != 42 || task.Files[1].Owner.GID != 8 {
			t.Fatalf("volume file after user switch: fd=%d files=%+v", fd, task.Files)
		}
	}
}

func TestMountedRootMetadata(t *testing.T) {
	task := NewTaskAs(data("vol\x00.\x00/image\x00config\x00"), io.Discard, io.Discard, Owner{})
	task.LoadFiles([]File{
		{Name: "vol", Directory: true, Owner: &Owner{UID: 33}, Mode: 0755},
		{Name: "image", Directory: true, Owner: &Owner{}, Mode: 0755},
	})
	save := func([]File) error { return nil }
	if task.chmod(0, 0700) != enosys || task.MountVolume("vol", save, true) != nil || task.chdir(0) != 0 {
		t.Fatal("mount volume")
	}
	task.uid = 42
	if task.chmod(4, 0700) != eperm || task.FilesChanged || task.Files[0].Created {
		t.Fatal("failed update persisted volume root")
	}
	task.uid = 0
	if task.utimensat(atFDCWD, 4, 0, 0) != 0 || !task.FilesChanged || !task.Files[0].Created || task.Files[0].Times == nil {
		t.Fatal("missing volume root timestamps")
	}
	task.FilesChanged = false
	if task.chown(4, 34, 35) != 0 || !task.FilesChanged || *task.Files[0].Owner != (Owner{UID: 34, GID: 35}) {
		t.Fatal("missing volume root owner")
	}
	task.FilesChanged = false
	if task.chmod(4, 0750) != 0 || !task.FilesChanged || task.Files[0].Mode != 0750 {
		t.Fatal("missing volume root permissions")
	}
	if task.chmod(6, 0700) != enosys || task.Files[1].Mode != 0755 {
		t.Fatal("changed unrelated image directory")
	}
	if task.access(4, 2) != 0 || task.open(13, 0x41, 0600) != 3 || task.Files[2].Owner.UID != 0 {
		t.Fatal("guest root could not initialize the mounted volume after chown")
	}
	task.uid = 42
	if task.access(4, 2) != eacces || task.mkdir(13, 0700) != eacces {
		t.Fatal("kept volume root privileges after dropping uid")
	}
	task.uid = 0
	if task.MountVolume("vol", save, false) != nil || task.chmod(4, 0755) != enosys {
		t.Fatal("changed private mount permissions")
	}
}

func TestMountedVolumeDirectories(t *testing.T) {
	mem := data("vol/19\x00vol/19/data\x00vol/19/data/file\x00outside\x00vol/next\x00")
	task := NewTaskAs(mem, io.Discard, io.Discard, Owner{})
	task.LoadFiles([]File{{Name: "vol", Directory: true, Mode: 01777, Owner: &Owner{UID: 999, GID: 999}}})
	saves := 0
	if err := task.MountVolume("vol", func([]File) error { saves++; return nil }, true); err != nil {
		t.Fatal(err)
	}
	if task.mkdir(0, 0755) != 0 || task.mkdir(7, 0700) != 0 || !task.FilesChanged {
		t.Fatal("failed to create volume subdirectories")
	}
	if task.open(7, 0, 0) != 3 || task.syncFile(3) != 0 || saves != 1 || task.FilesChanged {
		t.Fatal("sync volume subdirectory")
	}
	if task.open(19, 0x42, 0600) != 4 || task.syncFile(4) != 0 || saves != 2 {
		t.Fatal("sync nested file")
	}
	if task.rename(19, 36) != -18 || task.rename(19, 44) != 0 || task.rename(7, 36) != eacces {
		t.Fatal("unexpected cross-mount or directory rename")
	}
	if task.syncFile(3) != 0 || task.chown(7, 999, 999) != 0 || !task.FilesChanged {
		t.Fatal("directory ownership change not persisted")
	}
	if task.setID(&task.uid, 999) != 0 {
		t.Fatal("switch to the new directory owner")
	}
	for i := 3; i < 256; i++ {
		task.Files = append(task.Files, File{Name: "vol/19/" + strconv.Itoa(i), Created: true})
	}
	if task.mkdir(19, 0700) != enospc || task.open(19, 0x42, 0600) != enospc {
		t.Fatal("nested entries exceeded volume limit")
	}
	if task.SetVolumeEntries(5121) == nil || task.SetVolumeEntries(5120) != nil || task.SetVolumeEntries(257) != nil || task.open(19, 0x42, 0600) < 0 {
		t.Fatal("explicit entry budget")
	}
	copy(mem, "vol/new\x00")
	if task.mkdir(0, 0700) != enospc {
		t.Fatal("exceeded explicit volume limit")
	}
}

func TestMountedVolume(t *testing.T) {
	mem := data("work/item\x00outside\x00work\x00/\x00")
	task := NewTask(mem, io.Discard, io.Discard)
	task.LoadFiles([]File{{Name: "work", Directory: true, Mode: 0755, Owner: &Owner{UID: 999, GID: 1000}}})
	if task.open(0, 0x41, 0600) != eacces {
		t.Fatal("unmounted image directory was writable")
	}
	if err := task.MountVolume("work", func([]File) error { return nil }, true); err != nil {
		t.Fatal(err)
	}
	if dir := task.Files[0]; dir.Mode != 0755 || dir.Owner.UID != 999 || dir.Owner.GID != 1000 || task.open(0, 0x41, 0600) != eacces {
		t.Fatalf("image directory permissions lost: %+v", dir)
	}
	if err := task.MountVolume("work", func([]File) error { return nil }, false); err != nil {
		t.Fatal(err)
	}
	if dir := task.Files[0]; dir.Mode != 0700 || dir.Owner.UID != task.uid || dir.Owner.GID != task.gid {
		t.Fatalf("unexpected volume root: %+v", dir)
	}
	if task.open(0, 0x41, 0600) != 3 || task.open(10, 0x41, 0600) != 4 ||
		task.open(18, 0, 0) != 5 || task.open(23, 0, 0) != 6 {
		t.Fatal("open volume and temporary files")
	}
	if task.syncFile(4) != 0 || task.syncFile(6) != enosys || task.syncFile(3) != 0 || task.syncFile(5) != 0 {
		t.Fatal("sync outside mount or failure to sync inside mount")
	}
	if task.rename(0, 10) != -18 || task.rename(10, 0) != -18 {
		t.Fatal("cross-mount rename")
	}
}

func TestTemporaryFileSync(t *testing.T) {
	mem := data("vol/data\x00run/lock\x00run/image\x00dev/shm/a\x00")
	task := NewTask(mem, io.Discard, io.Discard)
	task.LoadFiles([]File{
		{Name: "vol", Directory: true},
		{Name: "run", Directory: true, Mode: 0777, Owner: &Owner{}},
		{Name: "run/image"},
		{Name: "dev", Directory: true, Mode: 0755, Owner: &Owner{}},
	})
	if err := task.MountSharedMemory(4096); err != nil {
		t.Fatal(err)
	}
	if task.open(28, 0x42, 0600) != 3 || task.syncFile(3) != 0 {
		t.Fatal("sync private shared memory file")
	}
	saves := 0
	if err := task.MountVolume("vol", func([]File) error { saves++; return io.ErrShortWrite }, false); err != nil {
		t.Fatal(err)
	}
	if task.open(0, 0x42, 0600) != 4 || task.open(9, 0xc2, 0600) != 5 || task.open(18, 0, 0) != 6 {
		t.Fatal("open persistent, temporary and imported files")
	}
	if n, err := task.write(5, 9, 8); n != 8 || err != nil {
		t.Fatalf("write temporary file: %d, %v", n, err)
	}
	for _, nr := range []uint64{sysFsync, sysFdatasync} {
		r := cpu.Registers{cpu.RAX: nr, cpu.RDI: 5}
		if _, exit, err := task.Handle(&r); err != nil || exit || r[cpu.RAX] != 0 {
			t.Fatalf("sync %d: %d, %v", nr, int64(r[cpu.RAX]), err)
		}
	}
	if saves != 0 || !task.FilesChanged || task.syncFile(6) != enosys {
		t.Fatal("temporary sync interfered with pending volume changes")
	}
	if task.syncFile(4) != -5 || saves != 1 || !task.FilesChanged {
		t.Fatal("volume sync did not report the storage error")
	}
}

func TestVolumeSync(t *testing.T) {
	mem := data("new\x00.\x00image\x00x")
	task := NewTask(mem, io.Discard, io.Discard)
	task.LoadFiles([]File{{Name: "image"}})
	if task.open(0, 0x41, 0600) != 3 || task.open(4, 0, 0) != 4 || task.open(6, 0, 0) != 5 {
		t.Fatal("open file, directory and image")
	}
	check := func(nr, fd uint64, want int64) {
		t.Helper()
		r := cpu.Registers{cpu.RAX: nr, cpu.RDI: fd}
		if _, exit, err := task.Handle(&r); err != nil || exit || int64(r[cpu.RAX]) != want {
			t.Fatalf("sync %d fd %d: %d, %v", nr, fd, int64(r[cpu.RAX]), err)
		}
	}
	check(74, 3, enosys)
	var snapshots []string
	task.SyncVolume = func(files []File) error {
		snapshots = append(snapshots, string(files[1].Data))
		if len(snapshots) == 1 {
			return io.ErrShortWrite
		}
		return nil
	}
	check(74, 6, ebadf)
	check(74, 1, einval)
	check(74, 5, enosys)
	check(74, 3, -5)
	if !task.FilesChanged {
		t.Fatal("lost pending edits on failed sync")
	}
	check(74, 3, 0)
	check(75, 4, 0)
	if n, err := task.write(3, 12, 1); n != 1 || err != nil {
		t.Fatalf("write: %d %v", n, err)
	}
	check(75, 4, 0)
	if task.FilesChanged || len(snapshots) != 3 || snapshots[0] != "" || snapshots[1] != "" || snapshots[2] != "x" {
		t.Fatalf("snapshots %q, dirty %v", snapshots, task.FilesChanged)
	}
}

func (f liveFile) Size() (int64, error) { return f.Reader.Size(), nil }

func TestRenameOpenDestination(t *testing.T) {
	mem := make(data, 256)
	copy(mem, "tmp\x00out\x00.\x00")
	task := NewTask(mem, io.Discard, io.Discard)
	task.LoadFiles([]File{
		{Name: "out", Created: true, Mode: 0600, Data: []byte("old")},
		{Name: "tmp", Created: true, Mode: 0600, Data: []byte("new")},
	})
	if task.open(4, 0, 0) != 3 || task.dup2(3, 4) != 4 || task.open(0, 0, 0) != 5 {
		t.Fatal("open source and duplicate destination")
	}
	r := cpu.Registers{cpu.RAX: 82, cpu.RDI: 0, cpu.RSI: 4}
	if _, exit, err := task.Handle(&r); err != nil || exit || r[cpu.RAX] != 0 || !task.FilesChanged {
		t.Fatalf("rename: %d %v", int64(r[cpu.RAX]), err)
	}
	if task.open(0, 0, 0) != enoent || task.open(4, 0, 0) != 6 || task.close(3) != 0 || task.written != 6 {
		t.Fatal("replacement lost an open file")
	}
	if task.statNode(task.fds[4].node, 32) != 0 || binary.LittleEndian.Uint64(mem[48:]) != 0 {
		t.Fatal("replaced file still linked")
	}
	for fd, want := range map[uint32]string{4: "old", 5: "new", 6: "new"} {
		if n, err := task.read(fd, 32, 3); n != 3 || err != nil || string(mem[32:35]) != want {
			t.Fatalf("fd %d: %q %v", fd, mem[32:35], err)
		}
	}
	if task.open(8, 0, 0) != 3 || task.getdents64(3, 32, 192) != 72 || string(mem[99:102]) != "out" {
		t.Fatal("unexpected directory after rename")
	}
	if task.close(4) != 0 || task.written != 3 || task.open(0, 0x41, 0600) != 4 || len(task.Files) != 2 {
		t.Fatal("did not reclaim replaced data and node")
	}
}

func TestRenamePaths(t *testing.T) {
	task := NewTask(data("a\x00b\x00ro\x00.\x00bad/b\x00"), io.Discard, io.Discard)
	task.LoadFiles([]File{{Name: "a", Created: true}, {Name: "ro"}})
	for _, tc := range []struct {
		from, to uint64
		want     int64
	}{
		{0, 0, 0}, {2, 0, enoent}, {4, 2, eacces}, {0, 4, eacces},
		{0, 7, -16}, {7, 0, -16}, {0, 9, enoent}, {0, 99, efault}, {99, 0, efault},
	} {
		if got := task.rename(tc.from, tc.to); got != tc.want || task.FilesChanged || task.Files[0].Name != "a" {
			t.Fatalf("rename %+v: %d, files %+v", tc, got, task.Files)
		}
	}
	if task.rename(0, 2) != 0 || !task.FilesChanged || task.Files[0].Name != "b" {
		t.Fatal("rename to new name")
	}
	for range 300 {
		if task.open(0, 0x41, 0600) != 3 || task.close(3) != 0 || task.rename(0, 2) != 0 {
			t.Fatal("replacement leaked a node")
		}
	}
}

func TestReadOnlyMount(t *testing.T) {
	mem := make(data, 256)
	copy(mem, "file\x00")
	var out bytes.Buffer
	task := NewTask(mem, &out, io.Discard)
	src := liveFile{bytes.NewReader([]byte("first"))}
	task.Files = []File{{Name: "file", Source: src}}
	if task.open(0, 1, 0) != eacces || task.open(0, 0x200, 0) != eacces || task.open(0, 0, 0) != 3 {
		t.Fatal("mount permissions")
	}
	if n, err := task.read(3, 8, 2); n != 2 || err != nil || string(mem[8:10]) != "fi" {
		t.Fatalf("initial read: %d %v", n, err)
	}
	src.Reset([]byte("changed"))
	if task.stat(0, 64) != 0 || binary.LittleEndian.Uint64(mem[112:]) != 7 {
		t.Fatal("stale file size")
	}
	if n, err := task.sendfile(1, 3, 0, 8); n != 5 || err != nil || out.String() != "anged" {
		t.Fatalf("sendfile: %d %q %v", n, out.String(), err)
	}
	if task.mmap([6]uint64{0, 4096, 1, 2, 3}) != enosys {
		t.Fatal("mapped an unsupported live file")
	}
}

func TestGuestFileRedirection(t *testing.T) {
	mem := make(data, 256)
	copy(mem, "out\x00ro\x00missing/out\x00")
	copy(mem[32:], "abXY")
	task := NewTask(mem, io.Discard, io.Discard)
	task.Files = []File{{Name: "ro", Data: []byte("input")}}
	if task.open(4, 0x241, 0o666) != eacces || task.open(4, 0x200, 0) != eacces ||
		string(task.Files[0].Data) != "input" || task.open(7, 0x241, 0o666) != enoent {
		t.Fatal("snapshot or missing parent")
	}
	if task.open(0, 0x8241, 0o666) != 3 || task.fcntl(3, 3, 0) != 0x8001 {
		t.Fatal("open output")
	}
	if n, err := task.read(3, 0, 1); err != nil || n != ebadf {
		t.Fatal("read write-only file")
	}
	if n, err := task.write(3, 32, 2); n != 2 || err != nil || task.stat(0, 64) != 0 ||
		binary.LittleEndian.Uint32(mem[88:]) != 0o100644 || binary.LittleEndian.Uint64(mem[112:]) != 2 {
		t.Fatal("output metadata")
	}
	if task.open(0, 0, 0) != 4 || task.open(0, 0x401, 0) != 5 {
		t.Fatal("reopen")
	}
	if n, err := task.write(5, 34, 2); n != 2 || err != nil || task.written != 4 {
		t.Fatal("append")
	}
	if n, err := task.read(4, 40, 8); n != 4 || err != nil || string(mem[40:44]) != "abXY" {
		t.Fatal("read back")
	}
	if task.open(0, 0x201, 0) != 6 || task.written != 0 {
		t.Fatal("truncate")
	}
	if n, err := task.read(4, 40, 8); n != 0 || err != nil {
		t.Fatal("read past truncated EOF")
	}
	if n, err := task.write(3, 32, 2); n != 2 || err != nil || string(task.Files[1].Data) != "\x00\x00ab" {
		t.Fatal("write at old offset")
	}
	if NewTask(mem, io.Discard, io.Discard).open(0, 0, 0) != enoent {
		t.Fatal("output leaked across runs")
	}
}

func TestGuestFileLimit(t *testing.T) {
	task := NewTask(data("out\x00"), io.Discard, io.Discard)
	if task.open(0, 0x41, 0o600) != 3 {
		t.Fatal("create")
	}
	task.written = MaxWritten - 1
	if n, err := task.write(3, 4, 1); err != nil || n != efault || task.written != MaxWritten-1 {
		t.Fatal("fault charged to quota")
	}
	if n, err := task.write(3, 0, 2); err != nil || n != 1 || task.written != MaxWritten {
		t.Fatal("short write at quota")
	}
	if n, err := task.write(3, 0, 1); err != nil || n != enospc {
		t.Fatal("quota exceeded")
	}
}

func TestRestoredQuota(t *testing.T) {
	task := NewTask(data("saved\x00"), io.Discard, io.Discard)
	task.LoadFiles([]File{{Name: "app", Data: []byte("image")}, {Name: "saved", Data: []byte("old"), Created: true, Mode: 0600}})
	if task.FilesChanged || task.written != 3 || task.open(0, 0x201, 0) != 3 || task.written != 0 || !task.FilesChanged {
		t.Fatalf("incorrect charge after truncate: %d", task.written)
	}
}

func TestVolumeChanges(t *testing.T) {
	task := NewTask(data("file\x00"), io.Discard, io.Discard)
	if task.open(0, 0x41, 0600) != 3 || !task.FilesChanged {
		t.Fatal("empty file creation not recorded")
	}
	task = NewTask(data("file\x00"), io.Discard, io.Discard)
	task.LoadFiles([]File{{Name: "file", Data: []byte("old"), Created: true, Mode: 0600}})
	if task.open(0, 1, 0) != 3 || task.FilesChanged {
		t.Fatal("opening for write changed the file")
	}
	if n, err := task.write(3, 0, 0); n != 0 || err != nil || task.FilesChanged {
		t.Fatalf("empty write: %d %v", n, err)
	}
	if n, err := task.write(3, 0, 1); n != 1 || err != nil || !task.FilesChanged {
		t.Fatalf("in-place overwrite: %d %v", n, err)
	}
}
