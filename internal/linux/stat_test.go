package linux

import (
	"bytes"
	"encoding/binary"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/Sanjeever/lxnt/internal/cpu"
)

func TestStatPipeIdentity(t *testing.T) {
	mem := make(data, 192)
	task := NewTaskAs(mem, io.Discard, io.Discard, Owner{})
	stat := func(fd uint64, uid, gid uint32) uint64 {
		t.Helper()
		r := cpu.Registers{cpu.RAX: 5, cpu.RDI: fd, cpu.RSI: 16}
		if _, _, err := task.Handle(&r); err != nil || r[cpu.RAX] != 0 {
			t.Fatalf("fstat(%d): %d %v", fd, int64(r[cpu.RAX]), err)
		}
		b := mem[16:]
		le := binary.LittleEndian
		if le.Uint64(b) == 1 || le.Uint64(b[16:]) != 1 || le.Uint32(b[24:]) != 010600 ||
			le.Uint32(b[28:]) != uid || le.Uint32(b[32:]) != gid || le.Uint64(b[48:]) != 0 || le.Uint64(b[56:]) != 4096 {
			t.Fatalf("unexpected pipe metadata: %x", b[:72])
		}
		return le.Uint64(b[8:])
	}
	stdout := stat(1, 0, 0)
	if stdout == stat(2, 0, 0) || task.setID(&task.gid, 42) != 0 || task.setID(&task.uid, 7) != 0 || task.pipe(0) != 0 {
		t.Fatal("standard streams or pipe setup")
	}
	if task.dup2(3, 0) != 0 || task.dup2(1, 5) != 5 || task.close(1) != 0 || task.pipe(0) != 0 {
		t.Fatal("descriptor reuse")
	}
	ino := stat(0, 7, 42)
	if ino == stdout || stat(5, 0, 0) != stdout || stat(3, 7, 42) != ino || stat(4, 7, 42) != ino || stat(1, 7, 42) == ino {
		t.Fatal("pipe identity changed across dup or descriptor reuse")
	}
	r := cpu.Registers{cpu.RAX: 5, cpu.RDI: 0, cpu.RSI: 64}
	if _, _, err := task.Handle(&r); err != nil || int64(r[cpu.RAX]) != efault {
		t.Fatalf("invalid stat buffer: %d %v", int64(r[cpu.RAX]), err)
	}
}

func TestStatCurrentExecutable(t *testing.T) {
	mem := make(data, 512)
	copy(mem, "/app\x00/proc/self/exe\x00")
	task := NewTask(mem, io.Discard, io.Discard)
	task.LoadFiles([]File{{Name: "app", Data: []byte("image"), Mode: 0o6755, Owner: &Owner{UID: 42}, Executable: true}})
	task.ReplaceImage = func([]byte, []string, []string) error { return nil }
	if task.stat(5, 64) != enoent || task.execve(0, 0, 0) != 0 {
		t.Fatal("initial exec")
	}
	const cwd = 0xffffff9c
	for _, tc := range []struct {
		nr, dir, path, arg, flags uint64
		want                      int64
	}{
		{262, cwd, 5, 64, 0, 0}, {262, cwd, 5, 511, 0, efault}, {262, cwd, 5, 64, 1, enosys},
		{257, 3, 0, 0, 0, 3}, {257, cwd, 0, cloexecFlag, 0, 4},
	} {
		r := cpu.Registers{cpu.RAX: tc.nr, cpu.RDI: tc.dir, cpu.RSI: tc.path, cpu.RDX: tc.arg, cpu.R10: tc.flags}
		if _, _, err := task.Handle(&r); err != nil || int64(r[cpu.RAX]) != tc.want {
			t.Fatalf("%+v: %d %v", tc, int64(r[cpu.RAX]), err)
		}
	}
	if task.stat(0, 224) != 0 || !bytes.Equal(mem[64:208], mem[224:368]) || binary.LittleEndian.Uint32(mem[88:]) != 0o106755 || !task.fds[4].cloexec {
		t.Fatal("lost guest executable identity, special permissions or descriptor flags")
	}
}

func TestGuestReadlink(t *testing.T) {
	mem := make(data, 64)
	copy(mem, "link\x00dir\x00missing\x00")
	task := NewTask(mem, io.Discard, io.Discard)
	task.LoadFiles([]File{{Name: "dir", Directory: true}, {Name: "link", Link: "../dir"}})
	for _, tc := range []struct {
		path, buf, size uint64
		want            int64
	}{
		{0, 32, 0, einval}, {5, 32, 8, einval}, {9, 32, 8, enoent}, {0, 62, 6, efault}, {0, 32, 3, 3}, {0, 32, 16, 6},
	} {
		r := cpu.Registers{cpu.RAX: 89, cpu.RDI: tc.path, cpu.RSI: tc.buf, cpu.RDX: tc.size}
		copy(mem[32:], "XXXXXXXX")
		if _, _, err := task.Handle(&r); err != nil || int64(r[cpu.RAX]) != tc.want {
			t.Fatalf("readlink %+v: %d %v", tc, int64(r[cpu.RAX]), err)
		}
		if n := tc.want; n > 0 && (string(mem[32:32+n]) != "../dir"[:n] || mem[32+n] != 'X') {
			t.Fatalf("readlink wrote %q", mem[32:40])
		}
	}
}

func TestGuestAccess(t *testing.T) {
	mem := make(data, 64)
	task := NewTask(mem, io.Discard, io.Discard)
	task.LoadFiles([]File{
		{Name: "tool", Mode: 0755, Owner: &Owner{}, Executable: true},
		{Name: "link", Link: "tool"},
		{Name: "restricted", Mode: 0600, Owner: &Owner{}},
		{Name: "setid", Mode: 04755, Owner: &Owner{}},
		{Name: "private", Directory: true, Mode: 0700, Owner: &Owner{}},
		{Name: "writable", Mode: 0600, Created: true},
	})
	for _, tc := range []struct {
		path string
		mode uint64
		want int64
	}{
		{"tool", 5, 0}, {"link", 1, 0}, {"tool", 2, eacces}, {"restricted", 0, 0}, {"restricted", 4, eacces},
		{"private/child", 0, eacces}, {"missing", 0, enoent}, {"tool", 8, einval}, {"setid", 1, eacces},
		{"writable", 6, 0}, {"writable", 1, eacces}, {"/", 5, 0},
	} {
		copy(mem, tc.path+"\x00")
		r := cpu.Registers{cpu.RAX: 21, cpu.RDI: 0, cpu.RSI: tc.mode}
		if _, _, err := task.Handle(&r); err != nil || int64(r[cpu.RAX]) != tc.want {
			t.Fatalf("access %+v = %d %v", tc, int64(r[cpu.RAX]), err)
		}
	}
}

func TestStatAtNoFollow(t *testing.T) {
	mem := make(data, 256)
	copy(mem, "link\x00")
	task := NewTask(mem, io.Discard, io.Discard)
	task.LoadFiles([]File{{Name: "link", Link: "dir"}, {Name: "dir", Directory: true, Mode: 0700, Owner: &Owner{}}})
	for _, tc := range []struct {
		flags uint64
		kind  uint32
	}{{0, 040000}, {0x100, 0120000}, {0x800, 040000}, {0x900, 0120000}} {
		r := cpu.Registers{cpu.RAX: 262, cpu.RDI: 0xffffff9c, cpu.RSI: 0, cpu.RDX: 64, cpu.R10: tc.flags}
		if _, _, err := task.Handle(&r); err != nil || int64(r[cpu.RAX]) != 0 || binary.LittleEndian.Uint32(mem[88:])&0170000 != tc.kind {
			t.Fatalf("newfstatat flags %#x: %d %v", tc.flags, int64(r[cpu.RAX]), err)
		}
	}
}

func TestStatAtDirectoryDescriptor(t *testing.T) {
	mem := make(data, 256)
	task := NewTask(mem, io.Discard, io.Discard)
	task.LoadFiles([]File{
		{Name: "tree", Directory: true, Mode: 0755, Owner: &Owner{}},
		{Name: "tree/leaf", Mode: 0600, Owner: &Owner{UID: 999}},
		{Name: "tree/link", Link: "leaf", Mode: 0777, Owner: &Owner{}},
		{Name: "leaf", Mode: 0644, Owner: &Owner{}},
	})
	copy(mem, "tree\x00leaf\x00")
	if task.open(0, directoryFlag, 0) != 3 || task.open(5, 0, 0) != 4 {
		t.Fatal("open guest directory and regular file")
	}
	check := func(fd uint64, path string, flags uint64, want int64, mode uint32) {
		t.Helper()
		copy(mem, path+"\x00")
		clear(mem[64:])
		r := cpu.Registers{cpu.RAX: 262, cpu.RDI: fd, cpu.RDX: 64, cpu.R10: flags}
		if _, _, err := task.Handle(&r); err != nil || int64(r[cpu.RAX]) != want || binary.LittleEndian.Uint32(mem[88:]) != mode {
			t.Fatalf("newfstatat(%d, %q, %#x): result %d mode %#o err %v", fd, path, flags, int64(r[cpu.RAX]), binary.LittleEndian.Uint32(mem[88:]), err)
		}
	}
	check(3, "leaf", 0x100, 0, 0100600)
	if uid := binary.LittleEndian.Uint32(mem[92:]); uid != 999 {
		t.Fatalf("child owner: %d", uid)
	}
	check(3, "link", 0, 0, 0100600)
	check(3, "link", 0x900, 0, 0120777)
	check(3, "../leaf", 0, 0, 0100644)
	check(0xffffff9c, "leaf", 0, 0, 0100644)
	check(3, "missing", 0, enoent, 0)
	check(4, "leaf", 0, enotdir, 0)
	check(4, "/leaf", 0, 0, 0100644)
	task.Files[0].Mode = 0744
	check(3, "leaf", 0x100, eacces, 0)
	if task.close(3) != 0 {
		t.Fatal("close directory")
	}
	check(3, "leaf", 0, ebadf, 0)
	check(3, "/leaf", 0, 0, 0100644)
}

func TestOpenAtDirectoryDescriptor(t *testing.T) {
	mem := make(data, 128)
	task := NewTask(mem, io.Discard, io.Discard)
	task.LoadFiles([]File{
		{Name: "tree", Directory: true, Mode: 0755, Owner: &Owner{}},
		{Name: "tree/child", Directory: true, Mode: 0777, Owner: &Owner{}},
		{Name: "tree/alias", Link: "child"},
		{Name: "tree/child/item", Data: []byte("content")},
	})
	open := func(fd uint64, path string, flags uint64, want int64) {
		t.Helper()
		copy(mem, path+"\x00")
		r := cpu.Registers{cpu.RAX: 257, cpu.RDI: fd, cpu.RDX: flags, cpu.R10: 0600}
		if _, _, err := task.Handle(&r); err != nil || int64(r[cpu.RAX]) != want || task.CWD != (Directory{}) {
			t.Fatalf("openat(%d, %q, %#x): result %d cwd %+v err %v", fd, path, flags, int64(r[cpu.RAX]), task.CWD, err)
		}
	}
	open(0xffffff9c, "tree", directoryFlag, 3)
	open(3, "child", 0xb0900, 4)
	if task.fcntl(4, 1, 0) != 1 || task.fcntl(4, 3, 0) != 0x38800 {
		t.Fatal("directory descriptor flags")
	}
	open(3, "alias", 0xb0900, enotdir)
	open(4, "item", 0, 5)
	if n, err := task.read(5, 64, 7); n != 7 || err != nil || string(mem[64:71]) != "content" {
		t.Fatalf("read child: %d %v", n, err)
	}
	open(5, "item", 0, enotdir)
	open(3, "new", 0x41, eacces)
	open(4, "new", 0xc1, 6)
	open(3, "child/new", 0xc1, eexist)
	open(3, "child/item", 0x201, eacces)
	task.Files[0].Mode = 0744
	open(3, "child", 0xb0900, eacces)
	if task.close(3) != 0 {
		t.Fatal("close directory")
	}
	open(3, "child", 0xb0900, ebadf)
	open(3, "/tree", directoryFlag, 3)
}

func TestOpenDirectoryNoFollow(t *testing.T) {
	mem := make(data, 128)
	task := NewTask(mem, io.Discard, io.Discard)
	task.LoadFiles([]File{
		{Name: "dir", Directory: true, Mode: 0755, Owner: &Owner{}},
		{Name: "dir/child", Directory: true, Mode: 0755, Owner: &Owner{}},
		{Name: "alias", Link: "dir"},
		{Name: "plain"},
	})
	for _, tc := range []struct {
		path  string
		flags uint64
		want  int64
	}{
		{"/alias", 0x20000, -40}, {"/alias", 0x30900, enotdir},
		{"/plain", 0x30900, enotdir}, {"/alias/child", 0x30900, 3},
		{"/alias/", 0x30900, 4}, {"/plain", 0x100, 5},
	} {
		copy(mem, tc.path+"\x00")
		r := cpu.Registers{cpu.RAX: 257, cpu.RDI: 0xffffff9c, cpu.RSI: 0, cpu.RDX: tc.flags}
		if _, _, err := task.Handle(&r); err != nil || int64(r[cpu.RAX]) != tc.want {
			t.Fatalf("openat %+v = %d %v", tc, int64(r[cpu.RAX]), err)
		}
	}
	if got := task.fcntl(3, 3, 0); got != 0x38800 {
		t.Fatalf("F_GETFL = %#x", got)
	}
	for _, tc := range []struct {
		fd   uint64
		want int64
		cwd  string
	}{{3, 0, "/dir/child"}, {5, enotdir, "/dir/child"}, {6, ebadf, "/dir/child"}, {4, 0, "/dir"}} {
		r := cpu.Registers{cpu.RAX: 81, cpu.RDI: tc.fd}
		if _, _, err := task.Handle(&r); err != nil || int64(r[cpu.RAX]) != tc.want ||
			task.getcwd(32, 96) != int64(len(tc.cwd)+1) || string(mem[32:32+len(tc.cwd)]) != tc.cwd {
			t.Fatalf("fchdir %+v: %d %v", tc, int64(r[cpu.RAX]), err)
		}
	}
	task.Files[1].Mode = 0644
	if task.fchdir(3) != eacces || task.CWD.node != 1 {
		t.Fatal("entered directory without search permission")
	}
}

func TestWallTime(t *testing.T) {
	mem := make(data, 64)
	task := NewTask(mem, io.Discard, io.Discard)
	call := func(nr, addr uint64) int64 {
		t.Helper()
		r := cpu.Registers{cpu.RAX: nr, cpu.RDI: addr}
		if _, exit, err := task.Handle(&r); exit || err != nil {
			t.Fatalf("syscall %d: %v %v", nr, exit, err)
		}
		return int64(r[cpu.RAX])
	}
	if call(96, 0) != 0 || call(96, 49) != efault || call(201, 57) != efault {
		t.Fatal("unexpected null or invalid pointer handling")
	}
	start := time.Now().UnixMicro()
	if got := call(96, 48); got != 0 {
		t.Fatalf("gettimeofday = %d", got)
	}
	sec := int64(binary.LittleEndian.Uint64(mem[48:]))
	us := int64(binary.LittleEndian.Uint64(mem[56:]))
	if us < 0 || us >= 1e6 || sec*1e6+us < start || sec*1e6+us > time.Now().UnixMicro() {
		t.Fatalf("invalid timeval %d %d", sec, us)
	}
	for _, addr := range []uint64{0, 56} {
		got := call(201, addr)
		if got < sec || got > time.Now().Unix() || addr != 0 && binary.LittleEndian.Uint64(mem[addr:]) != uint64(got) {
			t.Fatalf("time(%d) = %d", addr, got)
		}
	}
}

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
	if got := binary.LittleEndian.Uint32(mem[32:]); got != 0o040755 {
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

func TestChdirRoot(t *testing.T) {
	mem := make(data, 128)
	task := NewTask(mem, io.Discard, io.Discard)
	task.Files = []File{{Name: "file"}}
	for path, want := range map[string]int64{
		".": 0, "/": 0, ".././..": 0, "": enoent, "absent/..": enoent,
		"file": enotdir, "./file/..": enotdir, "C:/": enoent,
	} {
		copy(mem, path+"\x00")
		if got := task.chdir(0); got != want || task.getcwd(64, 2) != 2 || string(mem[64:66]) != "/\x00" {
			t.Errorf("chdir(%q) = %d, cwd %q", path, got, mem[64:66])
		}
	}
	if task.chdir(128) != efault {
		t.Fatal("accepted invalid address")
	}
}

func TestWorkingDirectory(t *testing.T) {
	mem := make(data, 128)
	task := NewTask(mem, io.Discard, io.Discard)
	task.LoadFiles([]File{
		{Name: "work", Directory: true, Owner: &Owner{}, Mode: 0777},
		{Name: "link", Link: "/work"},
		{Name: "closed", Directory: true, Owner: &Owner{}, Mode: 0700},
	})
	copy(mem, "/link\x00")
	if task.chdir(0) != 0 || task.getcwd(64, 5) != erange || task.getcwd(64, 6) != 6 || string(mem[64:70]) != "/work\x00" {
		t.Fatalf("chdir through link: %q", mem[64:70])
	}
	copy(mem, "../closed\x00")
	if task.chdir(0) != eacces {
		t.Fatal("entered non-searchable directory")
	}
	copy(mem, "item\x00")
	if task.open(0, 0x241, 0666) != 3 || task.Files[3].Name != "work/item" {
		t.Fatal("creation after failed chdir")
	}
	task.RunChild = func(child *Task) (uint8, error) {
		child.Memory = mem
		if node, _, errno := child.lookup(0); errno != 0 || node != 4 {
			t.Fatal("child did not inherit cwd")
		}
		copy(mem, "/\x00")
		if child.chdir(0) != 0 || child.getcwd(64, 2) != 2 {
			t.Fatal("absolute chdir")
		}
		return 0, nil
	}
	if pid, err := task.fork(); err != nil || pid < 1 || task.getcwd(64, 6) != 6 {
		t.Fatal("child changed parent cwd")
	}
}

func TestImportedMetadata(t *testing.T) {
	mem := make(data, 512)
	task := NewTask(mem, io.Discard, io.Discard)
	link := &HardLink{Inode: 2, Count: 2}
	task.LoadFiles([]File{
		{Name: "a", HardLink: link}, {Name: "b", HardLink: link},
		{Name: "dir", Directory: true, Mode: 02777, Owner: &Owner{GID: 42}},
	})
	copy(mem, "/\x00dir/item\x00")
	if task.open(0, 0, 0) != 3 || task.getdents64(3, 64, 256) != 120 ||
		binary.LittleEndian.Uint64(mem[112:]) != 2 || binary.LittleEndian.Uint64(mem[136:]) != 2 {
		t.Fatal("different directory inode numbers for hard links")
	}
	if task.statNode(2, 64) != 0 || binary.LittleEndian.Uint64(mem[72:]) != 2 || binary.LittleEndian.Uint64(mem[80:]) != 2 {
		t.Fatal("stat inode or link count")
	}
	if task.open(2, 0x41, 0600) != 4 || task.statNode(4, 64) != 0 || binary.LittleEndian.Uint32(mem[96:]) != 42 {
		t.Fatal("new file did not inherit group from setgid directory")
	}
}

func TestGuestTree(t *testing.T) {
	mem := make(data, 1024)
	task := NewTask(mem, io.Discard, io.Discard)
	task.LoadFiles([]File{
		{Name: "etc", Directory: true, Owner: &Owner{}, Mode: 0755},
		{Name: "etc/info", Link: "../data", Owner: &Owner{}, Mode: 0777},
		{Name: "data", Owner: &Owner{GID: 42}, Mode: 0666, Data: []byte("value")},
		{Name: "tmp", Directory: true, Owner: &Owner{}, Mode: 01777},
		{Name: "secret", Directory: true, Owner: &Owner{}, Mode: 0700},
		{Name: "loop", Link: "/loop"},
	})
	for path, want := range map[string]int64{
		"/etc/missing": eacces, "secret/file": eacces, "/tmp/missing/file": enoent,
		"/loop": -40, "etc/info": eacces, "tmp/../etc/info": eacces,
	} {
		copy(mem, path+"\x00")
		if got := task.open(0, 0x241, 0666); got != want {
			t.Errorf("create %q = %d, want %d", path, got, want)
		}
	}
	copy(mem, "/etc/info\x00")
	if task.stat(0, 64) != 0 || binary.LittleEndian.Uint32(mem[88:]) != 0100666 ||
		binary.LittleEndian.Uint32(mem[96:]) != 42 || string(task.Files[2].Data) != "value" {
		t.Fatal("symlink target metadata or read-only protection")
	}
	if node, _, err := task.lookupPath(0, false); node != 2 || err != 0 || task.statNode(node, 64) != 0 ||
		binary.LittleEndian.Uint32(mem[88:]) != 0120777 || binary.LittleEndian.Uint64(mem[112:]) != 7 {
		t.Fatal("symlink metadata")
	}
	copy(mem, "/tmp/result\x00")
	if task.open(0, 0x241, 0666) != 3 || task.Files[6].Name != "tmp/result" {
		t.Fatal("create under writable directory")
	}
	copy(mem, "/etc\x00")
	if task.open(0, 0x10000, 0) != 4 || task.getdents64(4, 64, 512) != 72 ||
		mem[64+48+18] != 10 || string(mem[64+48+19:64+48+24]) != "info\x00" {
		t.Fatal("directory must enumerate direct children with link type")
	}
	copy(mem, "/\x00")
	if task.open(0, 0, 0) != 5 || task.getdents64(5, 64, 512) != 176 || mem[64+48+18] != 4 {
		t.Fatal("root leaked nested entries or omitted directory type")
	}
}

func TestRegularFile(t *testing.T) {
	mem := make(data, 512)
	copy(mem, "name\x00name/..\x00")
	var out bytes.Buffer
	task := NewTask(mem, &out, io.Discard)
	task.Files = []File{{Name: "name", Data: []byte("test")}}
	if task.open(0, 1, 0) != eacces || task.open(5, 0, 0) != enotdir || task.open(0, 0x10000, 0) != enotdir {
		t.Fatal("wrong file access")
	}
	if task.open(0, 0, 0) != 3 || task.open(0, 0, 0) != 4 {
		t.Fatal("open")
	}
	if n, err := task.read(3, 511, 4); err != nil || n != 1 || mem[511] != 't' {
		t.Fatalf("partial read: %d %v", n, err)
	}
	if n, err := task.sendfile(1, 3, 0, 100); err != nil || n != 3 || out.String() != "est" {
		t.Fatalf("sendfile: %d %q %v", n, out.String(), err)
	}
	if n, err := task.read(3, 32, 4); err != nil || n != 0 {
		t.Fatalf("EOF: %d %v", n, err)
	}
	if n, err := task.read(4, 32, 4); err != nil || n != 4 || string(mem[32:36]) != "test" {
		t.Fatal("shared cursor")
	}
	if task.stat(0, 64) != 0 || binary.LittleEndian.Uint64(mem[112:]) != 4 || binary.LittleEndian.Uint32(mem[88:]) != 0o100444 {
		t.Fatal("metadata")
	}
	if task.open(256, 0, 0) != enoent {
		t.Fatal("empty path")
	}
}

func TestDescriptorLifetime(t *testing.T) {
	task := NewTask(data("/\x00absent\x00"), io.Discard, io.Discard)
	if task.open(2, 0, 0) != enoent || task.open(99, 0, 0) != efault || task.open(0, 1, 0) != eisdir {
		t.Fatal("open errors")
	}
	if task.open(0, 0, 0) != 3 || task.open(0, 0x10000, 0) != 4 {
		t.Fatal("directory numbers")
	}
	if task.close(1) != 0 || task.close(1) != ebadf || task.close(^uint32(0)) != ebadf {
		t.Fatal("close errors")
	}
	if task.open(0, 0, 0) != 1 {
		t.Fatal("lowest unused descriptor")
	}
	if got, err := task.write(1, 0, 1); err != nil || got != ebadf {
		t.Fatalf("reused stdout: %d %v", got, err)
	}
	if got, err := task.read(1, 0, 1); err != nil || got != eisdir {
		t.Fatalf("read directory: %d %v", got, err)
	}
}

func TestDuplicateDescriptors(t *testing.T) {
	mem := make(data, 32)
	copy(mem, "name\x00")
	task := NewTask(mem, io.Discard, io.Discard)
	task.Files = []File{{Name: "name", Data: []byte("test")}}
	if task.open(0, 0x80000, 0) != 3 || task.dup2(3, 3) != 3 || task.fcntl(3, 1, 0) != 1 {
		t.Fatal("dup2 to self lost close-on-exec")
	}
	if task.dup2(3, 1) != 1 || task.fcntl(1, 1, 0) != 0 || task.dup2(4, 1) != ebadf ||
		task.dup2(3, 1024) != ebadf || task.dup2(4, 4) != ebadf {
		t.Fatal("dup2 replacement or invalid descriptor")
	}
	if task.fcntl(1, 1030, 10) != 10 || task.fcntl(10, 1, 0) != 1 ||
		task.fcntl(10, 0, 10) != 11 || task.fcntl(11, 1, 0) != 0 {
		t.Fatal("fcntl duplication flags")
	}
	if task.fcntl(1, 0, 1024) != einval || task.fcntl(1, 0, 1023) != 1023 || task.fcntl(1, 0, 1023) != emfile {
		t.Fatal("descriptor limit")
	}
	if task.close(3) != 0 {
		t.Fatal("close original")
	}
	for i, fd := range []uint32{1, 10, 11, 1023} {
		if n, err := task.read(fd, uint64(8+i), 1); err != nil || n != 1 {
			t.Fatalf("read fd %d: %d, %v", fd, n, err)
		}
	}
	if string(mem[8:12]) != "test" {
		t.Fatalf("shared offset: %q", mem[8:12])
	}
}

func TestDup3(t *testing.T) {
	mem := data("file\x00")
	task := NewTask(mem, io.Discard, io.Discard)
	task.LoadFiles([]File{{Name: "file", Data: []byte("AB")}})
	if task.open(0, 0, 0) != 3 {
		t.Fatal("open file")
	}
	call := func(old, dst, flags uint64, want int64) {
		t.Helper()
		r := cpu.Registers{cpu.RAX: 292, cpu.RDI: old, cpu.RSI: dst, cpu.RDX: flags}
		if _, exit, err := task.Handle(&r); exit || err != nil || int64(r[cpu.RAX]) != want {
			t.Fatalf("dup3(%d,%d,%#x): %d, %v", old, dst, flags, int64(r[cpu.RAX]), err)
		}
	}
	call(3, 2, cloexecFlag, 2)
	call(2, 2, 0, einval)
	call(99, 99, 0, einval)
	call(1, 2, 1, einval)
	call(99, 2, 0, ebadf)
	call(3, 1024, 0, ebadf)
	if task.fcntl(2, 1, 0) != 1 || task.fcntl(3, 1, 0) != 0 {
		t.Fatal("unexpected close-on-exec flags")
	}
	if n, err := task.read(2, 0, 1); n != 1 || err != nil || mem[0] != 'A' {
		t.Fatalf("replaced stderr: %d, %v", n, err)
	}
	call(3, 2, 0, 2)
	if n, err := task.read(2, 0, 1); n != 1 || err != nil || mem[0] != 'B' || task.fcntl(2, 1, 0) != 0 {
		t.Fatalf("shared offset and cleared close-on-exec: %d, %v", n, err)
	}
}

func TestRealtime(t *testing.T) {
	mem := make(data, 16)
	task := NewTask(mem, io.Discard, io.Discard)
	start := time.Now()
	if task.clockGettime(0, 0) != 0 {
		t.Fatal("CLOCK_REALTIME")
	}
	sec := int64(binary.LittleEndian.Uint64(mem))
	ns := int64(binary.LittleEndian.Uint64(mem[8:]))
	got := time.Unix(sec, ns)
	if ns < 0 || ns >= 1e9 || got.Before(start) || got.After(time.Now()) {
		t.Fatalf("timespec %d %d", sec, ns)
	}
	if task.clockGettime(0, 1) != efault || task.clockGettime(999, 0) != einval {
		t.Fatal("clock errors")
	}
}

func TestDirectoryCursor(t *testing.T) {
	mem := make(data, 64)
	copy(mem, ".\x00")
	task := NewTask(mem, io.Discard, io.Discard)
	if task.open(0, 0x90000, 0) != 3 || task.open(0, 0, 0) != 4 {
		t.Fatal("open")
	}
	if task.fcntl(3, 1, 0) != 1 || task.fcntl(3, 2, 0) != 0 || task.fcntl(3, 1, 0) != 0 {
		t.Fatal("descriptor flags")
	}
	if task.getdents64(3, 8, 23) != einval || task.getdents64(3, 60, 24) != efault {
		t.Fatal("entry errors")
	}
	if task.getdents64(3, 8, 24) != 24 || string(mem[27:29]) != ".\x00" {
		t.Fatal("first entry")
	}
	if task.getdents64(3, 8, 48) != 24 || string(mem[27:30]) != "..\x00" || task.getdents64(3, 8, 48) != 0 {
		t.Fatal("second entry and EOF")
	}
	if task.getdents64(4, 8, 48) != 48 || task.close(3) != 0 || task.getdents64(3, 8, 48) != ebadf {
		t.Fatal("independent handles")
	}
	if task.open(0, 0, 0) != 3 || task.getdents64(3, 8, 48) != 48 {
		t.Fatal("stale cursor")
	}
}
