package runner

import (
	"bytes"
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/Sanjeever/lxnt/internal/cpu"
	"github.com/Sanjeever/lxnt/internal/linux"
	"github.com/Sanjeever/lxnt/internal/loader"
	"github.com/Sanjeever/lxnt/internal/oci"
)

const instructionLimit = 1_000_000
const MaxInstructions = 100_000_000
const MaxImageInstructions = 24_000_000_000
const MaxForkBudget = linux.MaxForkBudget
const MaxThreads = linux.MaxThreads
const MaxDynamicMiB = loader.MaxDynamicMiB
const MaxWritableMiB = linux.MaxWritableMiB
const MaxVolumeEntries = linux.MaxVolumeEntries

type Options struct {
	VolumeItems         int                      // 卷内文件和目录的总数上限
	WritableMiB         int                      // 来宾可写文件的总预算
	DynamicMiB          int                      // 单个来宾地址空间的堆和映射预算
	Forks               int32                    // 每次执行的累计 fork 上限，零使用默认值
	Threads             int                      // 每个进程的存活线程上限，零使用默认值
	IntelVendor         bool                     // 选择 Intel 厂商标识，独立于宿主 CPU
	X86V2               bool                     // 让来宾按 x86-64-v2 选择指令
	ShmSize             int                      // 来宾 /dev/shm 的独立字节预算
	Endpoint            *linux.Endpoint          // 私有网络接口
	Instructions        uint64                   // 整棵来宾进程树共享的指令预算
	Publish             *PortMapping             // 用户授权的端口映射
	Stop                <-chan struct{}          // 取消本次运行的宿主通知
	Signals             <-chan int               // 发给来宾初始进程的信号
	Restart             func(uint8) error        // 正常完成一次来宾执行后，等待下一次启动或返回取消错误
	Started             func()                   // 每次来宾进程的映像、文件和挂载准备完毕后通知
	Save                func([]linux.File) error // 写入持久卷的回调
	ImageVolumeMetadata bool                     // 卷根保留镜像目录的属主和权限
	volumeDir           string                   // 当前镜像内的卷根目录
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
	if program.Budget() > MaxInstructions {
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
	return program.start(img, argv, nil, files, "", linux.DefaultUser(), stdin, stdout, stderr)
}

func loadGuest(data []byte, files []linux.File, user linux.Owner) (*loader.Image, error) {
	return loader.LoadGuest(data, func(path string) ([]byte, error) {
		return user.Executable(linux.Directory{}, files, path)
	})
}

// ExecImage 为每次执行创建独立文件表，底层只读快照可在多次运行之间共享。
func (o Options) ExecImage(p *oci.Process, stdin io.Reader, stdout, stderr io.Writer) (uint8, error) {
	if o.Budget() > MaxImageInstructions {
		return 0, fmt.Errorf("instruction budget exceeds %d", MaxImageInstructions)
	}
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
	files, err = linux.MountPipeDescriptors(files)
	if err != nil {
		return 0, err
	}
	files, err = linux.MountURandom(files)
	if err != nil {
		return 0, err
	}
	o.volumeDir = p.VolumeDir
	for {
		status, root, err := o.start(img, p.Argv, p.Env, files, p.WorkingDir, p.Identity, stdin, stdout, stderr)
		if err != nil || o.Restart == nil {
			return status, err
		}
		if o.Instructions == 0 {
			return 0, cpu.ErrLimit
		}
		if err := o.Restart(status); err != nil {
			return 0, err
		}
		// 同一容器重新建立地址空间和描述符，沿用文件表、挂载和剩余预算。
		files = root
	}
}

func (o Options) Budget() uint64 {
	if o.Instructions == 0 {
		return instructionLimit
	}
	return o.Instructions
}

func (o *Options) start(img *loader.Image, argv, env []string, files []linux.File, cwd string, user linux.Owner, stdin io.Reader, stdout, stderr io.Writer) (uint8, []linux.File, error) {
	limit := o.Budget()
	m, err := img.MapEnv(argv, env)
	if err != nil {
		return 0, nil, err
	}
	if !m.SetDynamicMiB(o.DynamicMiB) {
		return 0, nil, fmt.Errorf("invalid dynamic memory budget: %d MiB", o.DynamicMiB)
	}
	c := cpu.New(m, img.Start, m.StackPointer, limit)
	c.IntelVendor = o.IntelVendor
	c.X86V2 = o.X86V2
	task := linux.NewTaskAs(m, stdout, stderr, user)
	if o.Threads != 0 {
		if err := task.SetThreadLimit(o.Threads); err != nil {
			return 0, nil, err
		}
	}
	if o.Forks != 0 {
		if err := task.SetForkBudget(o.Forks); err != nil {
			return 0, nil, err
		}
	}
	task.Stop = o.Stop
	task.Signals = o.Signals
	if o.Endpoint != nil {
		task.Ingress = o.Endpoint.Ingress()
		if o.Publish != nil {
			// 宿主在执行来宾之前建立固定入口，私有网络内的监听请求不接触宿主套接字。
			forward, err := o.Publish.listen(o.Stop, task.Ingress.Notify)
			if err != nil {
				return 0, nil, fmt.Errorf("forward loopback port: %w", err)
			}
			defer forward.Close()
			task.Ingress.GuestPort, task.Ingress.Forward = o.Publish.Guest, forward
		}
	} else if o.Publish != nil {
		task.Ingress = o.Publish.ingress(o.Stop)
	}
	if task.Ingress != nil {
		defer task.CloseDescriptors()
	}
	task.LoadFiles(files)
	if err := task.SetWritableMiB(o.WritableMiB); err != nil {
		return 0, nil, err
	}
	if o.ShmSize != 0 {
		if err := task.MountSharedMemory(o.ShmSize); err != nil {
			return 0, nil, err
		}
	}
	if err := task.SetVolumeEntries(o.VolumeItems); err != nil {
		return 0, nil, err
	}
	if err := task.MountVolume(o.volumeDir, o.Save, o.ImageVolumeMetadata); err != nil {
		return 0, nil, err
	}
	// 卷可能遮住镜像工作目录，挂载后按来宾身份重新解析路径。
	task.CWD, err = user.WorkingDirectory(task.Files, cwd)
	if err != nil {
		return 0, nil, err
	}
	task.Stdin = stdin
	if o.Started != nil {
		o.Started()
	}
	status, err := run(c, task)
	o.Instructions = c.Remaining()
	if err == nil && task.FilesChanged && o.Save != nil {
		err = o.Save(task.Files)
	}
	return status, task.Files, err
}

type process struct {
	task   *linux.Task                      // 进程的 Linux ABI 状态
	parent *linux.Task                      // 接收退出状态的来宾父进程
	pid    int32                            // 初始线程的编号，调度其他线程时保持不变
	step   func(int32) (uint8, bool, error) // 运行指定线程直到下一个调度点
}

// 子进程优先。等待事件或子进程时，让其他进程继续使用同一解释器和指令预算。
func run(c *cpu.CPU, task *linux.Task) (uint8, error) {
	var progress runProgress
	progress.start(c, task)
	var processes []process
	startProcess(&processes, c, task, nil)
	defer func() {
		for _, p := range processes[1:] {
			p.task.CloseDescriptors()
		}
	}()
	for {
		if task.Stop != nil {
			select {
			case <-task.Stop:
				return 0, linux.ErrStopped
			case sig := <-task.Signals:
				task.QueueSignal(sig)
			default:
			}
		}
		var until time.Time
		ran := false
		for i := len(processes) - 1; i >= 0; i-- {
			p := processes[i]
			id, deadline, err := p.task.PollThread()
			if err != nil {
				return 0, err
			}
			if id == 0 {
				if !deadline.IsZero() && (until.IsZero() || deadline.Before(until)) {
					until = deadline
				}
				continue
			}
			status, exit, err := p.step(id)
			progress.sample(c)
			if err != nil {
				if p.parent != nil {
					return 0, fmt.Errorf("guest child %d: %w", p.pid, err)
				}
				return 0, err
			}
			if exit {
				if p.parent == nil {
					return status, nil
				}
				p.parent.FinishChild(p.task, status)
				processes = slices.Delete(processes, i, i+1)
			}
			ran = true
			break
		}
		if !ran {
			if err := task.WaitForEvent(until); err != nil {
				return 0, err
			}
		}
	}
}

func startProcess(processes *[]process, c *cpu.CPU, task, parent *linux.Task) {
	var contexts map[int32]*cpu.CPU
	task.RunChild = func(child *linux.Task) (uint8, error) {
		// vfork 已指定共享地址空间，普通 fork 才复制页表。
		if child.Memory == nil {
			child.Memory = task.Memory.(*loader.Memory).Fork()
		}
		childCPU := c.Fork(child.Memory.(*loader.Memory))
		childCPU.Regs[cpu.RAX] = 0
		if child.InitialStack != 0 {
			childCPU.Regs[cpu.RSP] = child.InitialStack
		}
		startProcess(processes, childCPU, child, task)
		return 0, linux.ErrChildRunning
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
		if !mem.SetDynamicMiB(task.Memory.(*loader.Memory).DynamicMiB()) {
			return fmt.Errorf("cannot retain dynamic memory budget across exec")
		}
		c.Replace(mem, img.Start, mem.StackPointer)
		contexts = nil
		task.Memory = mem
		return nil
	}
	step := func(id int32) (uint8, bool, error) {
		if contexts != nil {
			c = contexts[id]
		}
		if err := task.DeliverSignal(c); err != nil {
			return 0, false, err
		}
		before := c.Remaining()
		var err error
		if task.Threaded() || task.Stop != nil || task.AlarmArmed() {
			err = c.RunSlice()
		} else {
			err = c.Run()
		}
		// 共享预算在当前调度片内只由这个线程消耗，切换或处理系统调用前记账。
		task.ChargeInstructions(before - c.Remaining())
		if err == cpu.ErrYield {
			return 0, false, nil
		}
		if err != nil {
			return 0, false, err
		}
		status, exit, err := task.Handle(&c.Regs)
		if task.ThreadExited() {
			delete(contexts, id)
		}
		return status, exit, err
	}
	*processes = append(*processes, process{task, parent, task.TID(), step})
}
