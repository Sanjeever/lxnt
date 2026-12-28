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
