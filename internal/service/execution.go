package service

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"sync"
	"time"

	"github.com/Sanjeever/lxnt/internal/linux"
	"github.com/Sanjeever/lxnt/internal/oci"
	"github.com/Sanjeever/lxnt/internal/runner"
)

// Execution 的状态和日志仅在当前 API 进程内存中保留。
type Execution struct {
	mu             sync.Mutex
	state          State
	stdout, stderr capture
	stop, done     chan struct{}
	signals        chan int      // 等待投递给来宾 PID 1 的信号
	restarted      chan struct{} // 有显式重启请求时，在新进程准备完毕后关闭
	cancel         sync.Once
}

type capture struct {
	mu      sync.Mutex
	data    []byte
	changed chan struct{}
}

func (c *capture) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.data = append(c.data, p...)
	if c.changed != nil {
		close(c.changed)
		c.changed = nil
	}
	return len(p), nil
}

func (c *capture) send(w io.Writer, pos *int, follow bool) (<-chan struct{}, error) {
	if w == nil {
		return nil, nil
	}
	// 锁内同时取出未读内容和下一次写入通知，避免两者之间漏掉追加。
	c.mu.Lock()
	data := c.data[*pos:]
	if follow && c.changed == nil {
		c.changed = make(chan struct{})
	}
	changed := c.changed
	c.mu.Unlock()
	// 已写入的字节不会修改，慢读者无需持锁。
	_, err := bytes.NewReader(data).WriteTo(w)
	*pos += len(data)
	return changed, err
}

type Resources struct {
	VolumeItems  int             // 卷内文件和目录的总数上限
	WritableMiB  int             // 容器可写文件的总预算
	DynamicMiB   int             // 每个地址空间的动态内存上限
	Forks        int32           // 运行器可创建的子进程总数
	Threads      int             // 每个来宾进程的存活线程上限
	IntelVendor  bool            // 会话选定的虚拟 CPU 厂商
	X86V2        bool            // 会话启用的 x86-64-v2 特性位
	RestartEvent func(*uint8)    // 重启时报告退出码，重新启动时传入 nil
	Endpoint     *linux.Endpoint // 所属私有网络中的来宾接口
	Hosts        string          // 启动时同网络容器的名称和地址
	BindFile     string          // 启动 API 时用户指定的宿主文件
	BindTarget   string          // 只读覆盖的镜像文件路径
	Stdin        io.Reader       // 已连接的客户端输入
	HostPort     uint16          // IPv4 回环端口，零表示自动分配
	Volume       string          // 会话管理的独占卷目录
}

func Start(s State, p *oci.Process, resources Resources) *Execution {
	if resources.Stdin == nil {
		resources.Stdin = bytes.NewReader(nil)
	}
	s.Status = "running"
	s.StartedAt = time.Now().UTC()
	if s.Instructions == 0 {
		s.Instructions = 20_000_000
	}
	s.LogLimit = DefaultLogLimit
	e := &Execution{state: s, stop: make(chan struct{}), done: make(chan struct{}), signals: make(chan int, 2)}
	go func() {
		defer close(e.done)
		remaining := s.LogLimit
		opts := runner.Options{Instructions: s.Instructions, Stop: e.stop, Signals: e.signals, ShmSize: s.ShmSize}
		opts.IntelVendor = resources.IntelVendor
		opts.X86V2 = resources.X86V2
		opts.Forks = resources.Forks
		opts.Threads = resources.Threads
		opts.DynamicMiB = resources.DynamicMiB
		opts.WritableMiB = resources.WritableMiB
		opts.VolumeItems = resources.VolumeItems
		if s.RestartAlways {
			opts.Restart = e.restartPolicy(resources.RestartEvent)
			opts.Started = func() { e.started(resources.RestartEvent) }
		}
		if s.GuestPort != 0 {
			opts.Publish = &runner.PortMapping{Host: resources.HostPort, Guest: s.GuestPort, Ready: liveAddress{e}}
		}
		code, err := resources.execute(opts, *p,
			logStream{&e.stdout, &remaining}, logStream{&e.stderr, &remaining})
		e.mu.Lock()
		e.state.Restarting = false
		e.state.ExitCode = nil
		finish(&e.state, code, err)
		e.mu.Unlock()
	}()
	return e
}

// 沿用 Docker 的退避间隔。等待期间地址已释放，停止请求立即取消重启。
func (e *Execution) restartPolicy(event func(*uint8)) func(uint8) error {
	var delay time.Duration
	return func(code uint8) error {
		e.mu.Lock()
		if e.restarted != nil {
			delay = 0
		} else if delay == 0 || time.Since(e.state.StartedAt) >= 10*time.Second {
			delay = 100 * time.Millisecond
		} else {
			delay = min(2*delay, time.Minute)
		}
		e.state.Restarting, e.state.ExitCode, e.state.Address = true, &code, ""
		e.mu.Unlock()
		if event != nil {
			event(&code)
		}
		if delay != 0 {
			select {
			case <-e.stop:
				return linux.ErrStopped
			case <-time.After(delay):
			}
		}
		for len(e.signals) > 0 {
			<-e.signals
		}
		return nil
	}
}

func (e *Execution) started(event func(*uint8)) {
	e.mu.Lock()
	select {
	case <-e.stop:
		e.mu.Unlock()
		return
	default:
	}
	if !e.state.Restarting {
		e.mu.Unlock()
		return
	}
	ready := e.restarted
	e.restarted = nil
	e.state.Restarting, e.state.ExitCode = false, nil
	if ready == nil {
		e.state.RestartCount++
	}
	e.state.StartedAt = time.Now().UTC()
	e.mu.Unlock()
	if event != nil {
		event(nil)
	}
	if ready != nil {
		close(ready)
	}
}

// Restart 等待同一容器的下一次启动。客户端取消等待不能撤回已投递的信号。
func (e *Execution) Restart(ctx context.Context, stopSignal string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	e.mu.Lock()
	if !e.state.RestartAlways || stopSignal != "SIGINT" {
		e.mu.Unlock()
		return errors.New("restart requires restart policy always and image stop signal SIGINT")
	}
	if e.state.Status != "running" || e.state.Restarting || e.restarted != nil {
		e.mu.Unlock()
		return errors.New("container is not running or a restart is already in progress")
	}
	ready := make(chan struct{})
	select {
	case e.signals <- 2:
		e.restarted = ready
		e.mu.Unlock()
	default:
		e.mu.Unlock()
		return errors.New("container signal queue is full")
	}
	select {
	case <-ready:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-e.stop:
		return linux.ErrStopped
	case <-e.done:
		if msg := e.Inspect().Error; msg != "" {
			return errors.New(msg)
		}
		return errors.New("container stopped before restart")
	}
}

func (r Resources) execute(opts runner.Options, p oci.Process, stdout, stderr io.Writer) (uint8, error) {
	if r.Endpoint != nil {
		opts.Endpoint = r.Endpoint
		files, err := linux.MountHosts(p.Files, r.Hosts)
		if err != nil {
			return 0, err
		}
		p.Files = files
	}
	if r.BindFile != "" {
		files, handle, err := runner.BindAt(r.BindFile, r.BindTarget, p.Files)
		if err != nil {
			return 0, err
		}
		p.Files = files
		code, err := opts.ExecImage(&p, r.Stdin, stdout, stderr)
		return code, errors.Join(err, handle.Close())
	}
	if r.Volume == "" {
		return opts.ExecImage(&p, r.Stdin, stdout, stderr)
	}
	v, files, err := openVolume(r.Volume, p.Files, p.VolumeDir, opts.WritableMiB, opts.VolumeItems)
	if err != nil {
		return 0, err
	}
	p.Files, opts.Save = files, v.saveGuest
	opts.ImageVolumeMetadata = true
	code, err := opts.ExecImage(&p, r.Stdin, stdout, stderr)
	return code, errors.Join(err, v.Close())
}

type liveAddress struct{ run *Execution }

func (a liveAddress) Write(p []byte) (int, error) {
	a.run.mu.Lock()
	a.run.state.Address = strings.TrimSpace(string(p))
	a.run.mu.Unlock()
	return len(p), nil
}

func (e *Execution) Inspect() State {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.state
}

func (e *Execution) Signal(sig int) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.state.Status != "running" || e.state.Restarting || sig != 1 && sig != 3 {
		return false
	}
	select {
	case e.signals <- sig:
		return true
	default:
		return false
	}
}

func (e *Execution) Stop() {
	e.cancel.Do(func() { close(e.stop) })
	e.Wait()
}

func (e *Execution) Wait() {
	<-e.done
}

func (e *Execution) Logs(stdout, stderr io.Writer) error {
	return logReader{run: e}.send(context.Background(), stdout, stderr, false)
}

type logReader struct {
	run            *Execution
	outPos, errPos int
}

type LogFollower func(context.Context, io.Writer, io.Writer) error

// SubscribeLogs 在客户端收到订阅确认前固定两路起点，随后写入的字节都可读取。
func (e *Execution) SubscribeLogs(newOnly bool) LogFollower {
	reader := logReader{run: e}
	if newOnly {
		e.stdout.mu.Lock()
		e.stderr.mu.Lock()
		reader.outPos, reader.errPos = len(e.stdout.data), len(e.stderr.data)
		e.stderr.mu.Unlock()
		e.stdout.mu.Unlock()
	}
	return func(ctx context.Context, stdout, stderr io.Writer) error {
		return reader.send(ctx, stdout, stderr, true)
	}
}

func (l logReader) send(ctx context.Context, stdout, stderr io.Writer, follow bool) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		out, err := l.run.stdout.send(stdout, &l.outPos, follow)
		if err != nil {
			return err
		}
		errout, err := l.run.stderr.send(stderr, &l.errPos, follow)
		if err != nil || !follow {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-l.run.done:
			// 退出和追加可能同时就绪，最后再读取一次两个流。
			follow = false
		case <-out:
		case <-errout:
		}
	}
}
