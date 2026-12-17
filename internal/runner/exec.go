package runner

import (
	"io"

	"github.com/Sanjeever/lxnt/internal/cpu"
	"github.com/Sanjeever/lxnt/internal/linux"
	"github.com/Sanjeever/lxnt/internal/loader"
)

const instructionLimit = 1_000_000

func Exec(argv []string, file, stdin io.Reader, stdout, stderr io.Writer) (uint8, error) {
	img, err := loader.Read(file)
	if err != nil {
		return 0, err
	}
	m, err := img.Map(argv...)
	if err != nil {
		return 0, err
	}
	c := cpu.New(m, img.Entry, m.StackPointer, instructionLimit)
	task := linux.NewTask(m, stdout, stderr)
	task.Stdin = stdin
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
