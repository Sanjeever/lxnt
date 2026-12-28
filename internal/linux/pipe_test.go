package linux

import (
	"bytes"
	"encoding/binary"
	"io"
	"testing"

	"github.com/Sanjeever/lxnt/internal/cpu"
)

func TestChildWaitsForPipeRead(t *testing.T) {
	parent := NewTask(data("........ping"), io.Discard, io.Discard)
	if parent.pipe(0) != 0 {
		t.Fatal("pipe")
	}
	mem := make(data, 32)
	var child *Task
	parent.RunChild = func(c *Task) (uint8, error) { child = c; c.Memory = mem; return 0, ErrChildRunning }
	if _, err := parent.fork(); err != nil || child.close(4) != 0 || parent.close(3) != 0 {
		t.Fatal("fork and close unused ends")
	}
	var r cpu.Registers
	block := func(addr uint64) {
		t.Helper()
		r = cpu.Registers{cpu.RDI: 3, cpu.RSI: addr, cpu.RDX: 8}
		if _, _, err := child.Handle(&r); err != nil {
			t.Fatal(err)
		}
		if tid, _, err := child.PollThread(); err != nil || tid != 0 {
			t.Fatalf("reader did not block: %d %v", tid, err)
		}
	}
	resume := func(want int64) {
		t.Helper()
		if tid, _, err := child.PollThread(); err != nil || tid != child.pid || int64(r[cpu.RAX]) != want {
			t.Fatalf("read resumed as %d with %d, %v", tid, int64(r[cpu.RAX]), err)
		}
	}
	block(32)
	if n, err := parent.write(4, 8, 4); n != 4 || err != nil {
		t.Fatalf("write: %d %v", n, err)
	}
	resume(efault)
	r = cpu.Registers{cpu.RDI: 3, cpu.RSI: 8, cpu.RDX: 8}
	if _, _, err := child.Handle(&r); err != nil || r[cpu.RAX] != 4 || string(mem[8:12]) != "ping" {
		t.Fatalf("read after fault: %d %v", r[cpu.RAX], err)
	}
	block(16)
	if n, err := parent.write(4, 8, 4); n != 4 || err != nil {
		t.Fatal("second write")
	}
	resume(4)
	if string(mem[16:20]) != "ping" {
		t.Fatal("missing data")
	}
	block(16)
	child.actions[9] = signalAction{handler: 256}
	child.QueueSignal(10)
	resume(-4)
	child.inbox.pending = 0
	block(16)
	if parent.close(4) != 0 {
		t.Fatal("close writer")
	}
	resume(0)
}

func forkPipeWriter(t *testing.T) (*Task, *Task) {
	t.Helper()
	reader := NewTask(make(data, pipeCapacity), io.Discard, io.Discard)
	if reader.pipe(0) != 0 {
		t.Fatal("pipe")
	}
	var writer *Task
	reader.RunChild = func(c *Task) (uint8, error) {
		writer = c
		c.Memory = make(data, pipeCapacity+1)
		return 0, ErrChildRunning
	}
	if _, err := reader.fork(); err != nil || writer.close(3) != 0 || reader.close(4) != 0 {
		t.Fatal("fork and close unused ends")
	}
	return reader, writer
}

func TestBlockingPipeAtomicWrite(t *testing.T) {
	reader, writer := forkPipeWriter(t)
	if n, err := writer.write(4, 0, pipeCapacity-1); err != nil || n != pipeCapacity-1 {
		t.Fatal("fill")
	}
	r := cpu.Registers{cpu.RAX: sysWrite, cpu.RDI: 4, cpu.RDX: 4096}
	if writer.fcntl(4, 4, nonblockFlag) != 0 {
		t.Fatal("set O_NONBLOCK")
	}
	if _, _, err := writer.Handle(&r); err != nil || int64(r[cpu.RAX]) != eagain {
		t.Fatalf("nonblocking write: %d %v", int64(r[cpu.RAX]), err)
	}
	if writer.fcntl(4, 4, 0) != 0 {
		t.Fatal("clear O_NONBLOCK")
	}
	r[cpu.RAX] = sysWrite
	if _, _, err := writer.Handle(&r); err != nil {
		t.Fatal(err)
	}
	if n, err := reader.read(3, 0, 4094); err != nil || n != 4094 {
		t.Fatal("drain")
	}
	if tid, until, err := writer.PollThread(); tid != 0 || err != nil || !until.IsZero() {
		t.Fatalf("atomic write did not stay blocked: %d %v %v", tid, until, err)
	}
	if n, err := reader.read(3, 0, 1); err != nil || n != 1 {
		t.Fatal("make room")
	}
	if tid, _, err := writer.PollThread(); tid != writer.pid || err != nil || r[cpu.RAX] != 4096 {
		t.Fatalf("atomic write: %d %d %v", tid, r[cpu.RAX], err)
	}
	if n, err := reader.read(3, 0, pipeCapacity); err != nil || n != pipeCapacity {
		t.Fatalf("queued bytes: %d %v", n, err)
	}
}

func TestBlockedPipeWriteResult(t *testing.T) {
	for _, tc := range []struct {
		event string
		free  uint64
		want  int64
	}{
		{"signal", 0, -4},
		{"signal", 16, 16},
		{"closed", 0, epipe},
		{"closed", 16, 16},
		{"fault", 16, 16},
	} {
		name := tc.event
		if tc.free != 0 {
			name += " after partial transfer"
		}
		t.Run(name, func(t *testing.T) {
			reader, writer := forkPipeWriter(t)
			if n, err := writer.write(4, 0, pipeCapacity-tc.free); err != nil || n != int64(pipeCapacity-tc.free) {
				t.Fatal("fill")
			}
			r := cpu.Registers{cpu.RAX: sysWrite, cpu.RDI: 4, cpu.RDX: 8192}
			if tc.event == "fault" {
				r[cpu.RSI] = pipeCapacity - tc.free
			}
			if _, _, err := writer.Handle(&r); err != nil {
				t.Fatal(err)
			}
			if tid, _, err := writer.PollThread(); tid != 0 || err != nil {
				t.Fatalf("not blocked: %d %v", tid, err)
			}
			switch tc.event {
			case "closed":
				writer.actions[sigPipe-1].handler = 1
				if reader.close(3) != 0 {
					t.Fatal("close")
				}
			case "fault":
				if n, err := reader.read(3, 0, pipeCapacity); err != nil || n != pipeCapacity {
					t.Fatal("drain")
				}
			case "signal":
				writer.actions[9] = signalAction{handler: 256}
				if tc.free != 0 {
					writer.actions[9].flags = 0x10000000
				}
				writer.QueueSignal(10)
			}
			if tid, _, err := writer.PollThread(); err != nil || tid != writer.pid || int64(r[cpu.RAX]) != tc.want {
				t.Fatalf("writer: %d %d %v", tid, int64(r[cpu.RAX]), err)
			}
		})
	}
}

func TestRestartPipeWriteAfterSignal(t *testing.T) {
	reader, writer := forkPipeWriter(t)
	if n, err := writer.write(4, 0, pipeCapacity); n != pipeCapacity || err != nil {
		t.Fatal("fill")
	}
	mem := signalMemory{make(data, 4096)}
	writer.Memory = mem
	copy(mem.data[256:], []byte{0x0f, 5})
	c := cpu.New(mem, 256, 4000, 2)
	c.Regs[cpu.RAX], c.Regs[cpu.RDI], c.Regs[cpu.RDX] = sysWrite, 4, 8
	if err := c.Run(); err != nil {
		t.Fatal(err)
	}
	if _, _, err := writer.Handle(&c.Regs); err != nil {
		t.Fatal(err)
	}
	writer.actions[13] = signalAction{handler: 512, restorer: 768, flags: 0x14000004}
	writer.QueueSignal(14)
	if tid, _, err := writer.PollThread(); err != nil || tid != writer.pid {
		t.Fatalf("signal wake: tid=%d err=%v", tid, err)
	}
	if err := writer.DeliverSignal(c); err != nil {
		t.Fatal(err)
	}
	if n, err := reader.read(3, 0, pipeCapacity); err != nil || n != pipeCapacity {
		t.Fatal("drain")
	}
	c.Regs[cpu.RSP] += 8
	if err := writer.sigreturn(&c.Regs); err != nil {
		t.Fatal(err)
	}
	if err := c.Run(); err != nil || c.IP != 258 || c.Regs[cpu.RAX] != sysWrite {
		t.Fatalf("restart: ip=%d err=%v", c.IP, err)
	}
	if _, _, err := writer.Handle(&c.Regs); err != nil || c.Regs[cpu.RAX] != 8 {
		t.Fatalf("write after restart: %d %v", c.Regs[cpu.RAX], err)
	}
}

func TestRestartPipeReadAfterSignal(t *testing.T) {
	mem := signalMemory{make(data, 4096)}
	parent := NewTask(mem, io.Discard, io.Discard)
	if parent.pipe(0) != 0 {
		t.Fatal("pipe")
	}
	var child *Task
	parent.RunChild = func(c *Task) (uint8, error) {
		child = c
		c.Memory = mem
		return 0, ErrChildRunning
	}
	if _, err := parent.fork(); err != nil || child.close(4) != 0 || parent.close(3) != 0 {
		t.Fatal("fork and close unused ends")
	}
	copy(mem.data[256:], []byte{0x0f, 5})
	c := cpu.New(mem, 256, 4000, 2)
	c.Regs[cpu.RDI], c.Regs[cpu.RSI], c.Regs[cpu.RDX] = 3, 32, 8
	if err := c.Run(); err != nil {
		t.Fatal(err)
	}
	if _, _, err := child.Handle(&c.Regs); err != nil || child.pipeRead == nil {
		t.Fatalf("pipe read did not block: %v", err)
	}
	child.actions[13] = signalAction{handler: 512, restorer: 768, flags: 0x14000004}
	child.QueueSignal(14)
	if tid, _, err := child.PollThread(); err != nil || tid != child.pid {
		t.Fatalf("signal wake: tid=%d err=%v", tid, err)
	}
	if err := child.DeliverSignal(c); err != nil {
		t.Fatal(err)
	}
	uc := mem.data[c.Regs[cpu.RDX]:]
	if binary.LittleEndian.Uint64(uc[168:]) != 256 || binary.LittleEndian.Uint64(uc[144:]) != sysRead {
		t.Fatal("signal frame did not point back to read")
	}
	copy(mem.data[16:], "data")
	if n, err := parent.write(4, 16, 4); err != nil || n != 4 {
		t.Fatalf("writer: %d %v", n, err)
	}
	c.Regs[cpu.RSP] += 8
	if err := child.sigreturn(&c.Regs); err != nil {
		t.Fatal(err)
	}
	if err := c.Run(); err != nil || c.IP != 258 || c.Remaining() != 0 {
		t.Fatalf("restart: ip=%d err=%v", c.IP, err)
	}
	if _, _, err := child.Handle(&c.Regs); err != nil || c.Regs[cpu.RAX] != 4 || string(mem.data[32:36]) != "data" {
		t.Fatalf("read after restart: %d %v", c.Regs[cpu.RAX], err)
	}
}

func TestStatGuestPipePath(t *testing.T) {
	mem := make(data, 320)
	task := NewTask(mem, io.Discard, io.Discard)
	files, err := MountPipeDescriptors([]File{{Name: "dev", Directory: true, Owner: &Owner{}, Mode: 0755}})
	if err != nil {
		t.Fatal(err)
	}
	task.LoadFiles(files)
	if task.pipe(16) != 0 || task.dup2(3, 63) != 63 {
		t.Fatal("setup pipe")
	}
	copy(mem, "/dev/fd/63\x00")
	r := cpu.Registers{cpu.RAX: sysNewfstatat, cpu.RDI: 0xffffff9c, cpu.RDX: 32}
	if _, _, err := task.Handle(&r); err != nil || r[cpu.RAX] != 0 {
		t.Fatalf("newfstatat: %d %v", int64(r[cpu.RAX]), err)
	}
	r = cpu.Registers{cpu.RAX: sysFstat, cpu.RDI: 3, cpu.RSI: 176}
	if _, _, err := task.Handle(&r); err != nil || r[cpu.RAX] != 0 || !bytes.Equal(mem[32:176], mem[176:]) ||
		binary.LittleEndian.Uint32(mem[56:]) != 0o010600 {
		t.Fatal("pipe path and descriptor disagree")
	}
	if task.stat(0, 177) != efault || task.statAt(atFDCWD, 0, 32, false) != enoent {
		t.Fatal("invalid output or no-follow lookup")
	}
	task.uid++
	if task.stat(0, 32) != eacces {
		t.Fatal("different pipe owner")
	}
	task.uid--
	if task.close(63) != 0 || task.stat(0, 32) != enoent {
		t.Fatal("closed pipe descriptor")
	}
	copy(mem, "/dev/fd/4\x00")
	if task.stat(0, 32) != eacces {
		t.Fatal("write end exposed")
	}
}

func TestReopenGuestPipe(t *testing.T) {
	mem := make(data, 128)
	task := NewTask(mem, io.Discard, io.Discard)
	files, err := MountPipeDescriptors([]File{{Name: "dev", Directory: true, Owner: &Owner{}, Mode: 0755}})
	if err != nil {
		t.Fatal(err)
	}
	task.LoadFiles(files)
	if task.pipe(80) != 0 || task.dup2(3, 17) != 17 || task.close(3) != 0 {
		t.Fatal("setup pipe")
	}
	open := func(path string, flags uint32, want int64) {
		t.Helper()
		copy(mem, path+"\x00")
		if fd := task.open(0, flags, 0); fd != want {
			t.Fatalf("open %q flags %#x = %d, want %d", path, flags, fd, want)
		}
	}
	open("/dev/fd/0", 0, eacces)
	open("/dev/fd/4", 0, eacces)
	open("/dev/fd/17", 1, eacces)
	open("/dev/fd/17", 0x20000, eloop)
	open("/dev/fd/017", 0, enoent)
	open("/dev/fd/18", 0, enoent)
	task.uid++
	open("/dev/fd/17", 0, eacces)
	task.uid--
	open("/dev/fd/17", cloexecFlag|nonblockFlag, 3)
	if task.fcntl(3, 1, 0) != 1 || task.fcntl(17, 3, 0) != 0 || task.close(17) != 0 {
		t.Fatal("reopened descriptor flags or lifetime")
	}
	open("/dev/fd/17", 0, enoent)
	copy(mem[40:], "hello")
	if n, err := task.write(4, 40, 5); n != 5 || err != nil {
		t.Fatalf("pipe write %d: %v", n, err)
	}
	if task.close(4) != 0 {
		t.Fatal("close writer")
	}
	if n, err := task.read(3, 48, 5); n != 5 || err != nil || string(mem[48:53]) != "hello" {
		t.Fatalf("pipe read %d: %v", n, err)
	}
	if n, err := task.read(3, 48, 5); n != 0 || err != nil {
		t.Fatalf("pipe EOF %d: %v", n, err)
	}
}

func TestPollPipes(t *testing.T) {
	mem := make(data, 64)
	task := NewTask(mem, io.Discard, io.Discard)
	if task.pipe(40) != 0 {
		t.Fatal("pipe")
	}
	for i, fd := range []uint32{3, 4, 5, ^uint32(0)} {
		binary.LittleEndian.PutUint32(mem[i*8:], fd)
		binary.LittleEndian.PutUint16(mem[i*8+4:], 5)
		binary.LittleEndian.PutUint16(mem[i*8+6:], 0xffff)
	}
	if task.poll(0, 1, 0) != 0 || task.poll(0, 1, -1) != enosys || task.poll(0, 4, -1) != 2 ||
		mem[6] != 0 || mem[14] != 4 || mem[22] != 32 || mem[30] != 0 {
		t.Fatalf("events: %x", mem[:32])
	}
	if n, err := task.write(4, 40, 1); n != 1 || err != nil || task.close(4) != 0 ||
		task.poll(0, 1, -1) != 1 || mem[6] != 17 {
		t.Fatal("POLLIN and POLLHUP")
	}
	if n, err := task.read(3, 40, 1); n != 1 || err != nil || task.poll(0, 1, 0) != 1 || mem[6] != 16 {
		t.Fatal("drained pipe")
	}
	if task.poll(0, 1025, 0) != einval || task.poll(57, 1, 0) != efault {
		t.Fatal("invalid poll range")
	}
}

func TestNonblockingPipe(t *testing.T) {
	mem := make(data, pipeCapacity)
	task := NewTask(mem, io.Discard, io.Discard)
	if task.pipe2(0, 1) != einval || task.pipe2(0, nonblockFlag|cloexecFlag) != 0 ||
		task.fcntl(3, 1, 0) != 1 || task.fcntl(4, 1, 0) != 1 || task.fcntl(3, 0, 0) != 5 ||
		task.fcntl(5, 1, 0) != 0 || task.fcntl(5, 3, 0) != nonblockFlag {
		t.Fatal("flags and duplicate")
	}
	if n, err := task.read(5, 0, 1); n != eagain || err != nil {
		t.Fatalf("empty read: %d %v", n, err)
	}
	if task.fcntl(5, 4, largefileFlag) != 0 || task.fcntl(3, 3, 0) != 0 || task.fcntl(4, 3, 0) != nonblockFlag|1 {
		t.Fatal("status flags are per open file")
	}
	if n, err := task.write(4, 0, pipeCapacity-4096); n != pipeCapacity-4096 || err != nil {
		t.Fatalf("fill: %d %v", n, err)
	}
	if n, err := task.writeBuffers(4, []buffer{{0, 2048}, {0, 6144}}); n != 4096 || err != nil {
		t.Fatalf("large write: %d %v", n, err)
	}
	if n, err := task.write(4, 0, 1); n != eagain || err != nil {
		t.Fatalf("full write: %d %v", n, err)
	}
	if n, err := task.read(3, 0, 1); n != 1 || err != nil {
		t.Fatal("drain one byte")
	}
	if n, err := task.write(4, 0, 4096); n != eagain || err != nil || task.fds[4].pipe.data.Len() != pipeCapacity-1 {
		t.Fatal("partial atomic write")
	}
}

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

func TestPipeWriteWithIgnoredSIGPIPE(t *testing.T) {
	mem := make(data, 64)
	task := NewTask(mem, io.Discard, io.Discard)
	binary.LittleEndian.PutUint64(mem[8:], 1) // SIG_IGN
	if task.sigaction(13, 8, 0, 8) != 0 || task.pipe(0) != 0 || task.close(3) != 0 {
		t.Fatal("setup broken pipe")
	}
	if n, err := task.write(4, 0, 0); n != 0 || err != nil {
		t.Fatalf("empty write: %d %v", n, err)
	}
	binary.LittleEndian.PutUint64(mem[48:], 1)
	for _, r := range []cpu.Registers{
		{cpu.RAX: sysWrite, cpu.RDI: 4, cpu.RSI: 0, cpu.RDX: 1},
		{cpu.RAX: sysWritev, cpu.RDI: 4, cpu.RSI: 40, cpu.RDX: 1},
	} {
		if _, exit, err := task.Handle(&r); err != nil || exit || int64(r[cpu.RAX]) != -32 || task.nextSignal(task.thread) != 0 {
			t.Fatalf("broken pipe: rax=%d exit=%t err=%v", int64(r[cpu.RAX]), exit, err)
		}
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
