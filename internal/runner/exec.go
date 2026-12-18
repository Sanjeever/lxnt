package runner

import (
	"bytes"
	"fmt"
	"io"
	"slices"

	"github.com/Sanjeever/lxnt/internal/cpu"
	"github.com/Sanjeever/lxnt/internal/linux"
	"github.com/Sanjeever/lxnt/internal/loader"
	"github.com/Sanjeever/lxnt/internal/oci"
)

const instructionLimit = 1_000_000
const MaxInstructions = 100_000_000

type Options struct {
	Instructions uint64
	Publish      *PortMapping
	Stop         <-chan struct{}
	Save         func([]linux.File) error
	volumeDir    string
}

type Program struct {
	Options
	ELF, Interpreter io.Reader
	Files            []string
	Executables      []string
}

func Exec(argv []string, program Program, stdin io.Reader, stdout, stderr io.Writer) (uint8, error) {
	status, _, err := execute(argv, program, stdin, stdout, stderr)
	return status, err
}

func execute(argv []string, program Program, stdin io.Reader, stdout, stderr io.Writer) (uint8, []linux.File, error) {
	img, err := loader.Load(program.ELF, program.Interpreter)
	if err != nil {
		return 0, nil, err
	}
	files, err := snapshot(program.Files, program.Executables)
	if err != nil {
		return 0, nil, err
	}
	return program.start(img, argv, nil, files, linux.Directory{}, linux.DefaultUser(), stdin, stdout, stderr)
}

func loadGuest(data []byte, files []linux.File, user linux.Owner) (*loader.Image, error) {
	return loader.LoadGuest(bytes.NewReader(data), func(path string) ([]byte, error) {
		return user.Executable(linux.Directory{}, files, path)
	})
}

// ExecImage 为每次执行创建独立文件表，底层只读快照可在多次运行之间共享。
func (o Options) ExecImage(p *oci.Process, stdin io.Reader, stdout, stderr io.Writer) (uint8, error) {
	img, err := loadGuest(p.ELF, p.Files, p.Identity)
	if err != nil {
		return 0, err
	}
	files := slices.Clone(p.Files)
	for i, f := range files {
		if f.Created {
			files[i].Data = bytes.Clone(f.Data)
		}
	}
	files, err = linux.MountNull(files)
	if err != nil {
		return 0, err
	}
	o.volumeDir = p.VolumeDir
	status, _, err := o.start(img, p.Argv, p.Env, files, p.CWD, p.Identity, stdin, stdout, stderr)
	return status, err
}

func (o Options) Budget() uint64 {
	if o.Instructions == 0 {
		return instructionLimit
	}
	return o.Instructions
}

func (o Options) start(img *loader.Image, argv, env []string, files []linux.File, cwd linux.Directory, user linux.Owner, stdin io.Reader, stdout, stderr io.Writer) (uint8, []linux.File, error) {
	limit := o.Budget()
	if limit > MaxInstructions {
		return 0, nil, fmt.Errorf("instruction budget exceeds %d", MaxInstructions)
	}
	m, err := img.MapEnv(argv, env)
	if err != nil {
		return 0, nil, err
	}
	c := cpu.New(m, img.Start, m.StackPointer, limit)
	task := linux.NewTaskAs(m, stdout, stderr, user)
	task.Stop = o.Stop
	if o.Publish != nil {
		task.Ingress = o.Publish.ingress(o.Stop)
		defer task.CloseDescriptors()
	}
	task.LoadFiles(files)
	task.CWD = cwd
	if err := task.MountVolume(o.volumeDir, o.Save); err != nil {
		return 0, nil, err
	}
	task.Stdin = stdin
	status, err := run(c, task)
	if err == nil && task.FilesChanged && o.Save != nil {
		err = o.Save(task.Files)
	}
	return status, task.Files, err
}

func run(c *cpu.CPU, task *linux.Task) (uint8, error) {
	var contexts map[int32]*cpu.CPU
	task.RunChild = func(child *linux.Task) (uint8, error) {
		mem := task.Memory.(*loader.Memory).Fork()
		child.Memory = mem
		childCPU := c.Fork(mem)
		childCPU.Regs[cpu.RAX] = 0
		return run(childCPU, child)
	}
	task.SpawnThread = func(tid int32, stack, tls uint64) {
		if contexts == nil {
			contexts = map[int32]*cpu.CPU{task.TID(): c}
		}
		child := c.Fork(task.Memory.(*loader.Memory))
		child.Regs[cpu.RAX], child.Regs[cpu.RSP], child.Regs[cpu.FSBase] = 0, stack, tls
		contexts[tid] = child
	}
	task.ReplaceImage = func(data []byte, argv, envp []string) error {
		img, err := loadGuest(data, task.Files, task.Identity())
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
		if task.Stop != nil {
			select {
			case <-task.Stop:
				return 0, linux.ErrStopped
			default:
			}
		}
		if task.Threaded() || task.Stop != nil {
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
