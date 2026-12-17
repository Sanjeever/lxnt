package linux

import "github.com/Sanjeever/lxnt/internal/cpu"

type call struct {
	number int32
	args   [6]uint64
}

func decode(r *cpu.Registers) call {
	return call{
		number: int32(r[cpu.RAX]),
		args:   [6]uint64{r[cpu.RDI], r[cpu.RSI], r[cpu.RDX], r[cpu.R10], r[cpu.R8], r[cpu.R9]},
	}
}

func complete(r *cpu.Registers, result int64) {
	r[cpu.RAX] = uint64(result)
}
