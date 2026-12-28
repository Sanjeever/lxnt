package linux

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"testing"

	"github.com/Sanjeever/lxnt/internal/cpu"
	"github.com/Sanjeever/lxnt/internal/loader"
)

type data []byte

func (d data) WritablePrefix(addr uint64, size int) int {
	if addr >= uint64(len(d)) {
		return 0
	}
	return min(size, len(d)-int(addr))
}

func TestInputBounds(t *testing.T) {
	mem := make(data, 4)
	input := bytes.NewReader([]byte{1, 0, 255, 2})
	task := NewTask(mem, io.Discard, io.Discard)
	task.Stdin = input
	for _, tc := range []struct {
		fd        uint32
		addr, n   uint64
		want      int64
		remaining int
	}{
		{2, 0, 4, -9, 4}, {0, ^uint64(0), 1, -14, 4}, {0, 4, 0, 0, 4},
		{0, 2, 4, 2, 2}, {0, 0, 2, 2, 0}, {0, 0, 1, 0, 0},
	} {
		n, err := task.read(tc.fd, tc.addr, tc.n)
		if err != nil || n != tc.want || input.Len() != tc.remaining {
			t.Fatalf("%+v: %d, %d left, %v", tc, n, input.Len(), err)
		}
	}
	if !bytes.Equal(mem, []byte{255, 2, 1, 0}) {
		t.Fatalf("buffer %x", mem)
	}
}

func TestSocketNonblockingIoctl(t *testing.T) {
	mem := data{0, 0, 0, 0x80}
	task := NewTask(mem, io.Discard, io.Discard)
	if task.socket(afInet, sockStream, 0) != 3 || task.dup2(3, 4) != 4 {
		t.Fatal("socket setup")
	}
	check := func(fd, addr uint64, want, flags int64) {
		t.Helper()
		r := cpu.Registers{cpu.RAX: 16, cpu.RDI: fd, cpu.RSI: 0x5421, cpu.RDX: addr}
		if _, exit, err := task.Handle(&r); err != nil || exit || int64(r[cpu.RAX]) != want || task.fcntl(3, 3, 0) != flags {
			t.Fatalf("FIONBIO: %d, flags %#x, %v", int64(r[cpu.RAX]), task.fcntl(3, 3, 0), err)
		}
	}
	check(4, 0, 0, 2|nonblockFlag)
	clear(mem)
	check(4, 1, efault, 2|nonblockFlag)
	check(5, 1, ebadf, 2|nonblockFlag)
	check(4, 0, 0, 2)
}

func TestFileStatusFlags(t *testing.T) {
	task := NewTask(data(".\x00file\x00"), io.Discard, io.Discard)
	task.Files = []File{{Name: "file"}}
	if task.open(0, 0x90800, 0) != 3 || task.open(2, 0, 0) != 4 || task.fcntl(4, 2, 1) != 0 {
		t.Fatal("open or set close-on-exec")
	}
	for fd, want := range []int64{0, 1, 1, 0x18800, 0x8000, ebadf} {
		r := cpu.Registers{cpu.RAX: 72, cpu.RDI: uint64(fd), cpu.RSI: 3}
		if _, exit, err := task.Handle(&r); err != nil || exit || int64(r[cpu.RAX]) != want {
			t.Errorf("F_GETFL(%d) = %#x, want %#x, %v", fd, r[cpu.RAX], want, err)
		}
	}
	if task.close(1) != 0 || task.open(2, 0, 0) != 1 || task.fcntl(1, 3, 0) != 0x8000 {
		t.Fatal("reused stdout retained write access")
	}
}

func TestReadVectors(t *testing.T) {
	mem := make(data, 96)
	copy(mem[80:], "input\x00")
	task := NewTask(mem, io.Discard, io.Discard)
	task.LoadFiles([]File{{Name: "input", Data: []byte("abcdef")}})
	if task.open(80, 0, 0) != 3 || task.dup2(3, 4) != 4 {
		t.Fatal("open and duplicate")
	}
	// 首段覆盖后续向量表。最后一段不可写，返回前两段已读的字节数。
	for i, v := range []uint64{16, 2, 60, 2, 96, 1} {
		binary.LittleEndian.PutUint64(mem[i*8:], v)
	}
	if n, err := task.readv(3, 0, 3); err != nil || n != 4 || string(mem[16:18]) != "ab" || string(mem[60:62]) != "cd" {
		t.Fatalf("partial readv: %d %v %q", n, err, mem)
	}
	if n, err := task.readv(4, 32, 1); err != nil || n != efault {
		t.Fatalf("bad destination: %d %v", n, err)
	}
	if n, err := task.read(4, 64, 4); err != nil || n != 2 || string(mem[64:66]) != "ef" {
		t.Fatalf("shared offset: %d %v %q", n, err, mem[64:66])
	}
}

func TestWriteVectors(t *testing.T) {
	mem := make(data, 64)
	var out bytes.Buffer
	tk := NewTask(mem, &out, shortWriter(3))
	copy(mem[48:], "abcd")
	for i, v := range []uint64{48, 2, ^uint64(0), 0, 50, 2} {
		binary.LittleEndian.PutUint64(mem[i*8:], v)
	}
	if n, err := tk.writev(1, 0, 3); err != nil || n != 4 || out.String() != "abcd" {
		t.Fatalf("writev: %d %q %v", n, out.String(), err)
	}
	if n, err := tk.writev(2, 0, 3); err != nil || n != 3 {
		t.Fatalf("short: %d %v", n, err)
	}
	out.Reset()
	binary.LittleEndian.PutUint64(mem[32:], 64)
	if n, err := tk.writev(1, 0, 3); err != nil || n != 2 || out.String() != "ab" {
		t.Fatalf("partial: %d %q %v", n, out.String(), err)
	}
	binary.LittleEndian.PutUint64(mem[40:], ^uint64(0))
	for _, tc := range []struct {
		addr, count uint64
		want        int64
	}{{0, 3, einval}, {0, 1025, einval}, {64, 1, efault}, {64, 0, 0}} {
		if n, err := tk.writev(1, tc.addr, tc.count); err != nil || n != tc.want {
			t.Errorf("%+v: %d %v", tc, n, err)
		}
	}
}

func (data) Brk(uint64) uint64 { panic("unexpected brk on a fixed test buffer") }
func (data) MapFile(uint64, uint64, bool, bool, bool, bool, []byte) (uint64, bool) {
	panic("unexpected file mapping on a fixed test buffer")
}
func (data) MapAnonymous(uint64, uint64, bool, bool, bool) (uint64, bool) {
	panic("unexpected mmap on a fixed test buffer")
}
func (data) MapExecutableAnonymous(uint64, uint64, bool, bool, bool) (uint64, bool) {
	panic("unexpected executable mmap on a fixed test buffer")
}
func (data) AttachPage([]byte) (uint64, bool) { panic("unexpected segment attach") }
func (data) HasPage([]byte) bool              { panic("unexpected segment query") }
func (data) DetachPage(uint64) bool           { panic("unexpected segment detach") }

func (data) MapSharedFile(uint16, []byte, bool, bool) (uint64, bool) {
	panic("unexpected shared file mapping")
}
func (data) HasSharedFile(uint16) bool { panic("unexpected shared file query") }
func (data) SharedWord(uint64) *byte   { return nil }

func (data) MapSharedAnonymous(uint64, uint64, bool, bool, bool) (uint64, bool) {
	panic("unexpected shared mmap on a fixed test buffer")
}
func (data) Unmap(uint64, uint64) bool { panic("unexpected munmap on a fixed test buffer") }
func (data) Protect(uint64, uint64, bool, bool) bool {
	panic("unexpected mprotect on a fixed test buffer")
}

func (d data) Write(addr uint64, src []byte) error {
	if addr > uint64(len(d)) || uint64(len(src)) > uint64(len(d))-addr {
		return io.EOF
	}
	copy(d[addr:], src)
	return nil
}

func TestFileMappingArguments(t *testing.T) {
	task := NewTask(data("input\x00"), io.Discard, io.Discard)
	task.Files = []File{{Name: "input"}}
	if task.open(0, 0, 0) != 3 {
		t.Fatal("open")
	}
	for _, tc := range []struct {
		fd, prot, flags, offset uint64
		want                    int64
	}{
		{4, 1, 2, 0, ebadf}, {1, 1, 2, 0, enodev}, {3, 1, 2, 1, einval},
		{3, 5, 2, 0, eacces}, {3, 1, 1, 0, enosys},
	} {
		if got := task.mmap([6]uint64{0, 4096, tc.prot, tc.flags, tc.fd, tc.offset}); got != tc.want {
			t.Errorf("%+v: got %d", tc, got)
		}
	}
}

func TestAnonymousStackMapping(t *testing.T) {
	mem := new(loader.Memory)
	task := NewTask(mem, io.Discard, io.Discard)
	const size = 9 * 4096
	base := task.mmap([6]uint64{0, size, 3, 0x20022, 0xffffffff})
	if base < 0 {
		t.Fatalf("stack mapping: %d", base)
	}
	top := uint64(base) + size
	if err := mem.Write(top-8, []byte("stacktop")); err != nil || mem.Write(top, []byte{1}) == nil {
		t.Fatalf("stack boundary: %v", err)
	}
	if n := task.mmap([6]uint64{0, size, 7, 0x20022, 0xffffffff}); n != einval {
		t.Fatalf("executable stack: %d", n)
	}
}

func TestPrivateAnonymousCode(t *testing.T) {
	mem := new(loader.Memory)
	task := NewTask(mem, io.Discard, io.Discard)
	base := task.mmap([6]uint64{0, 65536, 7, 0x22, ^uint64(0)})
	if base < 0 {
		t.Fatalf("private RWX mmap: %d", base)
	}
	// 把 syscall 放在页边界上，撤销第二页的执行权限后不能再取到完整指令。
	ip := uint64(base) + 4095
	if err := mem.Write(ip, []byte{0x0f, 0x05}); err != nil {
		t.Fatal(err)
	}
	c := cpu.New(mem, ip, 0, 1)
	if err := c.Run(); err != nil || c.IP != ip+2 || c.Remaining() != 0 {
		t.Fatalf("guest execution: ip=%#x left=%d err=%v", c.IP, c.Remaining(), err)
	}
	child := mem.Fork()
	if err := child.Write(ip, []byte{0x90}); err != nil {
		t.Fatal(err)
	}
	var buf [2]byte
	if _, err := child.Fetch(ip, buf[:]); err != nil || buf != [2]byte{0x90, 0x05} {
		t.Fatalf("child code: %x %v", buf, err)
	}
	if _, err := mem.Fetch(ip, buf[:]); err != nil || buf != [2]byte{0x0f, 0x05} {
		t.Fatalf("parent code: %x %v", buf, err)
	}
	if task.mprotect(ip+1, 4096, 3) != 0 || task.mprotect(ip+1, 4096, 7) != enosys {
		t.Fatal("mprotect")
	}
	if n, err := mem.Fetch(ip, buf[:]); n != 1 || err == nil {
		t.Fatalf("partial fetch: %d %v", n, err)
	}
	if !mem.Unmap(uint64(base), 65536) {
		t.Fatal("unmap")
	}
	if n, err := mem.Fetch(ip, buf[:]); n != 0 || err == nil {
		t.Fatalf("unmapped fetch: %d %v", n, err)
	}
}

func TestAnonymousCodeLimits(t *testing.T) {
	mem := new(loader.Memory)
	if !mem.SetDynamicMiB(1) {
		t.Fatal("memory limit")
	}
	task := NewTask(mem, io.Discard, io.Discard)
	for _, flags := range []uint64{0x21, 0x23, 0x20022, 0x822} {
		if got := task.mmap([6]uint64{0, 4096, 7, flags}); got != einval {
			t.Errorf("executable mmap flags %#x: %d", flags, got)
		}
	}
	base := task.mmap([6]uint64{0, 1 << 20, 4, 0x22})
	if base < 0 || task.mmap([6]uint64{0, 1, 4, 0x22}) != enomem {
		t.Fatalf("execute-only mapping budget: %d", base)
	}
	addr := uint64(base)
	if task.mmap([6]uint64{addr, 4096, 15, 0x32}) != einval || task.mmap([6]uint64{addr, 2 << 20, 7, 0x32}) != enomem {
		t.Fatal("invalid replacement")
	}
	var buf [1]byte
	if _, err := mem.Fetch(addr, buf[:]); err != nil || buf[0] != 0 || mem.Write(addr, buf[:]) == nil {
		t.Fatalf("original execute-only page: %x %v", buf, err)
	}
	if task.mmap([6]uint64{addr, 1, 3, 0x32}) != base {
		t.Fatal("replace code with data")
	}
	if n, err := mem.Fetch(addr, buf[:]); n != 0 || err == nil {
		t.Fatalf("data fetch: %d %v", n, err)
	}
}

func TestPrivateMappingDenyWrite(t *testing.T) {
	mem := new(loader.Memory)
	addr, ok := mem.MapAnonymous(0, 4096, true, true, false)
	if !ok || mem.Write(addr, []byte("image\x00")) != nil {
		t.Fatal("map pathname")
	}
	task := NewTask(mem, io.Discard, io.Discard)
	task.LoadFiles([]File{{Name: "image", Data: []byte("test")}})
	if task.open(addr, 0, 0) != 3 {
		t.Fatal("open image")
	}
	base := task.mmap([6]uint64{0, 4096, 3, 0x802, 3})
	if base < 0 || mem.Write(uint64(base), []byte("copy")) != nil || string(task.Files[0].Data) != "test" {
		t.Fatalf("private mapping = %d", base)
	}
	if got := task.mmap([6]uint64{uint64(base), 4096, 5, 0x812, 3}); got != eacces {
		t.Fatalf("unauthorized executable mapping = %d", got)
	}
	if got := task.mmap([6]uint64{uint64(base), 4096, 1, 0x812, 3}); got != base {
		t.Fatalf("fixed mapping = %d", got)
	}
	var b [4]byte
	if mem.Read(uint64(base), b[:]) != nil || string(b[:]) != "test" {
		t.Fatalf("remapped bytes = %q", b)
	}
}

func TestProtectArguments(t *testing.T) {
	task := NewTask(nil, io.Discard, io.Discard)
	for _, tc := range []struct {
		addr, size, prot uint64
		want             int64
	}{
		{1, 0, 1, einval}, {0, 0, 1, 0}, {0, 1, 8, einval}, {0, 1, 5, enosys},
	} {
		if got := task.mprotect(tc.addr, tc.size, tc.prot); got != tc.want {
			t.Errorf("mprotect %+v = %d", tc, got)
		}
	}
}

func TestArchPrctl(t *testing.T) {
	mem := make(data, 8)
	task := NewTask(mem, io.Discard, io.Discard)
	var r cpu.Registers
	for _, tc := range []struct {
		op, addr uint64
		want     int64
	}{
		{0x1002, 0x123456789, 0}, {0x1002, ^uint64(0), -1}, {0x1003, 1, -14}, {0x1003, 0, 0}, {0xffff, 0, -22},
	} {
		r[cpu.RAX], r[cpu.RDI], r[cpu.RSI] = 158, tc.op, tc.addr
		if _, exit, err := task.Handle(&r); err != nil || exit || int64(r[cpu.RAX]) != tc.want || r[cpu.FSBase] != 0x123456789 {
			t.Fatalf("arch_prctl %+v: %+v %v %v", tc, r, exit, err)
		}
	}
	if got := binary.LittleEndian.Uint64(mem); got != 0x123456789 {
		t.Fatalf("base %#x", got)
	}
}

func (d data) Read(addr uint64, dst []byte) error {
	if addr > uint64(len(d)) || uint64(len(dst)) > uint64(len(d))-addr {
		return io.EOF
	}
	copy(dst, d[addr:])
	return nil
}

type shortWriter int

func (w shortWriter) Write(p []byte) (int, error) {
	return min(len(p), int(w)), io.ErrShortWrite
}

func TestWrite(t *testing.T) {
	var out bytes.Buffer
	payload := bytes.Repeat([]byte{0, 1, 2, 3}, 9000)
	task := NewTask(data(payload), &out, shortWriter(2))
	for _, tc := range []struct {
		fd, addr, n uint64
		want        int64
	}{
		{99, 0, 1, -9}, {99, ^uint64(0), 0, -9}, {1, ^uint64(0), 0, 0},
		{1, ^uint64(0), 1, -14}, {1, 36000, 1, -14}, {2, 0, 4, 2}, {1<<32 | 1, 0, 36000, 36000},
	} {
		r := cpu.Registers{cpu.RAX: 1, cpu.RDI: tc.fd, cpu.RSI: tc.addr, cpu.RDX: tc.n}
		if _, exit, err := task.Handle(&r); err != nil || exit || int64(r[cpu.RAX]) != tc.want {
			t.Errorf("write %+v: rax %d, exit %v, error %v", tc, int64(r[cpu.RAX]), exit, err)
		}
	}
	if !bytes.Equal(out.Bytes(), payload) {
		t.Fatal("stdout mismatch")
	}
	task.Stdout = shortWriter(0)
	if _, err := task.write(1, 0, 1); !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("lost host error: %v", err)
	}
}

func TestExitAndUnknown(t *testing.T) {
	task := NewTask(nil, io.Discard, io.Discard)
	for _, nr := range []uint64{60, 231} {
		r := cpu.Registers{cpu.RAX: nr, cpu.RDI: 0x123}
		if status, exit, err := task.Handle(&r); err != nil || !exit || status != 0x23 {
			t.Fatalf("exit %d: %d %v %v", nr, status, exit, err)
		}
	}
	r := cpu.Registers{cpu.RAX: 0x7fffffff}
	if _, exit, err := task.Handle(&r); err != nil || exit || int64(r[cpu.RAX]) != -38 {
		t.Fatalf("unknown: %d %v %v", int64(r[cpu.RAX]), exit, err)
	}
}

func TestGuestWorkingDirectory(t *testing.T) {
	mem := data("abcd")
	task := NewTask(mem, io.Discard, io.Discard)
	for _, tc := range []struct {
		addr, size uint64
		want       int64
	}{
		{4, 0, erange}, {1, 1, erange}, {3, 2, efault}, {1, 4096, 2},
	} {
		r := cpu.Registers{cpu.RAX: 79, cpu.RDI: tc.addr, cpu.RSI: tc.size}
		if _, exit, err := task.Handle(&r); err != nil || exit || int64(r[cpu.RAX]) != tc.want {
			t.Fatalf("getcwd %+v = %d, %v", tc, int64(r[cpu.RAX]), err)
		}
	}
	if string(mem) != "a/\x00d" {
		t.Fatalf("cwd buffer %q", mem)
	}
}

func TestTaskIdentity(t *testing.T) {
	task := NewTask(nil, io.Discard, io.Discard)
	r := cpu.Registers{cpu.RAX: 110}
	if _, exit, err := task.Handle(&r); err != nil || exit || r[cpu.RAX] != 0 {
		t.Fatalf("getppid = %d, %v", r[cpu.RAX], err)
	}
	other := NewTask(nil, io.Discard, io.Discard)
	for _, addr := range []uint64{0x401000, ^uint64(0), 0} {
		for _, nr := range []uint64{218, 186, 39} {
			r := cpu.Registers{cpu.RAX: nr, cpu.RDI: addr}
			if _, exit, err := task.Handle(&r); err != nil || exit || r[cpu.RAX] != 1 {
				t.Fatalf("syscall %d: rax=%d, exit %v, %v", nr, r[cpu.RAX], exit, err)
			}
			if task.clearChildTID != addr || other.clearChildTID != 0 {
				t.Fatalf("clear_child_tid = %#x, other %#x", task.clearChildTID, other.clearChildTID)
			}
		}
	}
}

func TestGetrandom(t *testing.T) {
	mem := make(data, 98)
	task := NewTask(mem, io.Discard, io.Discard)
	for _, tc := range []struct {
		addr, size, flags uint64
		want              int64
	}{
		{1, 48, 0, 48}, {49, 48, 1, 48}, {98, 1, 0, efault}, {98, 0, 0, 0},
		{0, 1, 8, einval}, {0, 1, 2, enosys},
	} {
		r := cpu.Registers{cpu.RAX: 318, cpu.RDI: tc.addr, cpu.RSI: tc.size, cpu.RDX: tc.flags}
		if _, exit, err := task.Handle(&r); err != nil || exit || int64(r[cpu.RAX]) != tc.want {
			t.Fatalf("getrandom %+v: %d, %v", tc, int64(r[cpu.RAX]), err)
		}
	}
	if mem[0] != 0 || mem[97] != 0 || bytes.Equal(mem[1:49], mem[49:97]) {
		t.Fatal("expected independent results within the requested ranges")
	}
}

func TestGuestUname(t *testing.T) {
	mem := data(bytes.Repeat([]byte{0xff}, 6*65+1))
	task := NewTask(mem, io.Discard, io.Discard)
	for addr, want := range map[uint64]int64{2: efault, 1: 0} {
		r := cpu.Registers{cpu.RAX: 63, cpu.RDI: addr}
		if _, exit, err := task.Handle(&r); err != nil || exit || int64(r[cpu.RAX]) != want {
			t.Fatalf("uname(%d): %d, %v", addr, int64(r[cpu.RAX]), err)
		}
	}
	if mem[0] != 0xff {
		t.Fatal("overwrote byte before utsname")
	}
	for i, want := range []string{"Linux", "lxnt", "3.2.0-lxnt", "LXNT", "x86_64", "(none)"} {
		field := mem[1+65*i : 1+65*(i+1)]
		if string(bytes.TrimRight(field, "\x00")) != want {
			t.Fatalf("field %d: %q", i, field)
		}
	}
}

func TestUnprivilegedCredentials(t *testing.T) {
	task := NewTask(nil, io.Discard, io.Discard)
	task.gid = 1234
	for _, tc := range []struct {
		nr, arg uint64
		want    int64
	}{
		{102, 0, 1000}, {104, 0, 1234}, {105, 1000, 0}, {106, 1234, 0},
		{105, 1234, -1}, {106, 1000, -1}, {105, 0, -1}, {106, 0, -1},
		{105, ^uint64(0), -22}, {106, ^uint64(0), -22}, {107, 0, 1000}, {108, 0, 1234},
		{115, 0, 0}, {115, 8, 0}, {115, 0x80000000, -22}, {115, 1 << 32, 0},
	} {
		r := cpu.Registers{cpu.RAX: tc.nr, cpu.RDI: tc.arg}
		if _, exit, err := task.Handle(&r); err != nil || exit || int64(r[cpu.RAX]) != tc.want {
			t.Errorf("%+v: rax %d, exit %v, %v", tc, int64(r[cpu.RAX]), exit, err)
		}
	}
}
