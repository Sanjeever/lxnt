package runner

import (
	"io"

	"github.com/Sanjeever/lxnt/internal/cpu"
	"github.com/Sanjeever/lxnt/internal/linux"
	"github.com/Sanjeever/lxnt/internal/loader"
)

const instructionLimit = 1_000_000

type Program struct {
	ELF, Interpreter io.Reader
	Files            []string
}

func Exec(argv []string, program Program, stdin io.Reader, stdout, stderr io.Writer) (uint8, error) {
	img, err := loader.Load(program.ELF, program.Interpreter)
	if err != nil {
		return 0, err
	}
	m, err := img.Map(argv...)
	if err != nil {
		return 0, err
	}
	c := cpu.New(m, img.Start, m.StackPointer, instructionLimit)
	task := linux.NewTask(m, stdout, stderr)
	task.Files, err = snapshot(program.Files)
	if err != nil {
		return 0, err
	}
	task.Stdin = stdin
	task.RunChild = func(child *linux.Task) (uint8, error) {
		mem := m.Fork()
		child.Memory = mem
		childCPU := c.Fork(mem)
		childCPU.Regs[cpu.RAX] = 0
		return run(childCPU, child)
	}
	return run(c, task)
}

func run(c *cpu.CPU, task *linux.Task) (uint8, error) {
	for {
		if err := c.Run(); err != nil {
			return 0, err
		}
		status, exit, err := task.Handle(&c.Regs)
		if err != nil || exit {
			return status, err
		}
	}
}
