package runner

import (
	"bytes"
	"fmt"
	"io"
	"slices"

	"github.com/Sanjeever/lxnt/internal/cpu"
	"github.com/Sanjeever/lxnt/internal/linux"
	"github.com/Sanjeever/lxnt/internal/loader"
)

const instructionLimit = 1_000_000
const MaxInstructions = 100_000_000

type Program struct {
	ELF, Interpreter io.Reader
	Files            []string
	Executables      []string
	Instructions     uint64
	Publish          *PortMapping
}

func Exec(argv []string, program Program, stdin io.Reader, stdout, stderr io.Writer) (uint8, error) {
	status, _, err := execute(argv, program, stdin, stdout, stderr)
	return status, err
}

func execute(argv []string, program Program, stdin io.Reader, stdout, stderr io.Writer) (uint8, []linux.File, error) {
	limit := program.Instructions
	if limit == 0 {
		limit = instructionLimit
	}
	if limit > MaxInstructions {
		return 0, nil, fmt.Errorf("instruction budget exceeds %d", MaxInstructions)
	}
	img, err := loader.Load(program.ELF, program.Interpreter)
	if err != nil {
		return 0, nil, err
	}
	files, err := snapshot(program.Files, program.Executables)
	if err != nil {
		return 0, nil, err
	}
	return start(img, argv, nil, files, limit, program.Publish, stdin, stdout, stderr)
}

// ExecRoot 为每次执行创建独立文件表，底层只读快照可在多次运行之间共享。
func ExecRoot(elf []byte, argv, env []string, files []linux.File, stdin io.Reader, stdout, stderr io.Writer) (uint8, error) {
	img, err := loader.Read(bytes.NewReader(elf))
	if err != nil {
		return 0, err
	}
	status, _, err := start(img, argv, env, slices.Clone(files), instructionLimit, nil, stdin, stdout, stderr)
	return status, err
}

func start(img *loader.Image, argv, env []string, files []linux.File, limit uint64, publish *PortMapping, stdin io.Reader, stdout, stderr io.Writer) (uint8, []linux.File, error) {
	m, err := img.MapEnv(argv, env)
	if err != nil {
		return 0, nil, err
	}
	c := cpu.New(m, img.Start, m.StackPointer, limit)
	task := linux.NewTask(m, stdout, stderr)
	if publish != nil {
		task.Ingress = publish.ingress()
		defer task.CloseDescriptors()
	}
	task.Files = files
	task.Stdin = stdin
	task.RunChild = func(child *linux.Task) (uint8, error) {
		mem := task.Memory.(*loader.Memory).Fork()
		child.Memory = mem
		childCPU := c.Fork(mem)
		childCPU.Regs[cpu.RAX] = 0
		return run(childCPU, child)
	}
	status, err := run(c, task)
	return status, task.Files, err
}

func run(c *cpu.CPU, task *linux.Task) (uint8, error) {
	var contexts map[int32]*cpu.CPU
	task.SpawnThread = func(tid int32, stack, tls uint64) {
		if contexts == nil {
			contexts = map[int32]*cpu.CPU{task.TID(): c}
		}
		child := c.Fork(task.Memory.(*loader.Memory))
		child.Regs[cpu.RAX], child.Regs[cpu.RSP], child.Regs[cpu.FSBase] = 0, stack, tls
		contexts[tid] = child
	}
	task.ReplaceImage = func(data []byte, argv, envp []string) error {
		img, err := loader.Read(bytes.NewReader(data))
		if err != nil {
			return err
		}
		mem, err := img.MapEnv(argv, envp)
		if err != nil {
			return err
		}
		c.Replace(mem, img.Start, mem.StackPointer)
		task.Memory = mem
		return nil
	}
	for {
		var err error
		if task.Threaded() {
			err = c.RunSlice()
		} else {
			err = c.Run()
		}
		if err == nil {
			status, exit, err := task.Handle(&c.Regs)
			if err != nil || exit {
				return status, err
			}
		} else if err != cpu.ErrYield {
			return 0, err
		}
		if task.ThreadExited() {
			delete(contexts, task.TID())
		}
		id, err := task.NextThread()
		if err != nil {
			return 0, err
		}
		if contexts != nil {
			c = contexts[id]
		}
	}
}
