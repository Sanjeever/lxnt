package runner

import (
	"bytes"
	"encoding/binary"
	"io"
	"testing"

	"github.com/Sanjeever/lxnt/internal/cpu"
	"github.com/Sanjeever/lxnt/internal/linux"
	"github.com/Sanjeever/lxnt/internal/loader"
)

func TestTimestampCounterAcrossThreadClockReads(t *testing.T) {
	// 线程 CPU 时钟前进十余步后，来宾可用两次 RDTSC 的差值校准它。
	program := []byte{
		0x0f, 0x31, // rdtsc
		0x41, 0x89, 0xc0, // mov r8d,eax
		0x41, 0x89, 0xd1, // mov r9d,edx
		0xb8, 228, 0, 0, 0, 0x0f, 5, // clock_gettime(3, rsi)
	}
	program = append(program, bytes.Repeat([]byte{0x90}, 16)...)
	program = append(program,
		0x48, 0x83, 0xc6, 16, // add rsi,16
		0xb8, 228, 0, 0, 0, 0x0f, 5, // clock_gettime(3, rsi)
		0x0f, 0x31, // rdtsc
		0x41, 0x89, 0xc2, // mov r10d,eax
		0xb8, 60, 0, 0, 0, 0x31, 0xff, 0x0f, 5, // exit(0)
	)
	mem := new(loader.Memory)
	entry, ok := mem.MapFile(0, 4096, true, false, true, false, program)
	if !ok {
		t.Fatal("map code")
	}
	out, ok := mem.MapAnonymous(0, 4096, true, true, false)
	if !ok {
		t.Fatal("map timespecs")
	}
	c := cpu.New(mem, entry, 0, 29)
	c.Regs[cpu.RDI], c.Regs[cpu.RSI] = 3, out
	if status, err := run(c, linux.NewTask(mem, io.Discard, io.Discard)); err != nil || status != 0 {
		t.Fatalf("status=%d err=%v", status, err)
	}
	var buf [32]byte
	if err := mem.Read(out, buf[:]); err != nil {
		t.Fatal(err)
	}
	start := c.Regs[cpu.R9]<<32 | c.Regs[cpu.R8]
	end := c.Regs[cpu.RDX]<<32 | c.Regs[cpu.R10]
	if binary.LittleEndian.Uint64(buf[8:]) != 5 || binary.LittleEndian.Uint64(buf[24:]) != 24 || end <= start {
		t.Fatalf("thread clocks=%x timestamp counter=%d..%d", buf, start, end)
	}
}

func TestThreadClockAcrossYield(t *testing.T) {
	// 一整段执行和跨时间片执行必须得到相同的来宾线程时间。
	program := bytes.Repeat([]byte{0x90}, 4096)
	program = append(program,
		0x0f, 5, // clock_gettime(CLOCK_THREAD_CPUTIME_ID, ...)
		0xb8, 60, 0, 0, 0, 0x31, 0xff, 0x0f, 5, // exit(0)
	)
	for _, sliced := range []bool{false, true} {
		mem := new(loader.Memory)
		entry, ok := mem.MapFile(0, uint64(len(program)), true, false, true, false, program)
		if !ok {
			t.Fatal("map code")
		}
		out, ok := mem.MapAnonymous(0, 4096, true, true, false)
		if !ok {
			t.Fatal("map timespec")
		}
		task := linux.NewTask(mem, io.Discard, io.Discard)
		if sliced {
			task.Stop = make(chan struct{})
		}
		c := cpu.New(mem, entry, 0, 4100)
		c.Regs[cpu.RAX], c.Regs[cpu.RDI], c.Regs[cpu.RSI] = 228, 3, out
		if status, err := run(c, task); err != nil || status != 0 || c.Remaining() != 0 {
			t.Fatalf("sliced=%v status=%d remaining=%d err=%v", sliced, status, c.Remaining(), err)
		}
		var b [16]byte
		if err := mem.Read(out, b[:]); err != nil || binary.LittleEndian.Uint64(b[:]) != 0 || binary.LittleEndian.Uint64(b[8:]) != 4097 {
			t.Fatalf("sliced=%v timespec=%x err=%v", sliced, b, err)
		}
	}
}
