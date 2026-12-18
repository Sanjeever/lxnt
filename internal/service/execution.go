package service

import (
	"bytes"
	"io"
	"strings"
	"sync"

	"github.com/Sanjeever/lxnt/internal/oci"
	"github.com/Sanjeever/lxnt/internal/runner"
)

// Execution 的状态和日志仅在当前 API 进程内存中保留。
type Execution struct {
	mu             sync.Mutex
	state          State
	stdout, stderr capture
	stop, done     chan struct{}
	cancel         sync.Once
}

type capture struct {
	mu   sync.Mutex
	data []byte
}

func (c *capture) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.data = append(c.data, p...)
	return len(p), nil
}

func (c *capture) send(w io.Writer) error {
	if w == nil {
		return nil
	}
	// 日志只追加。发送已写入部分时无需阻塞来宾。
	c.mu.Lock()
	data := c.data
	c.mu.Unlock()
	_, err := io.Copy(w, bytes.NewReader(data))
	return err
}

func Start(s State, p *oci.Process) *Execution {
	s.Status = "running"
	s.Instructions = 20_000_000
	s.LogLimit = DefaultLogLimit
	e := &Execution{state: s, stop: make(chan struct{}), done: make(chan struct{})}
	go func() {
		defer close(e.done)
		remaining := s.LogLimit
		opts := runner.Options{Instructions: s.Instructions, Stop: e.stop}
		if s.GuestPort != 0 {
			opts.Publish = &runner.PortMapping{Guest: s.GuestPort, Ready: liveAddress{e}}
		}
		code, err := opts.ExecRoot(p.ELF, p.Argv, p.Env, p.Files, bytes.NewReader(nil),
			logStream{&e.stdout, &remaining}, logStream{&e.stderr, &remaining})
		e.mu.Lock()
		finish(&e.state, code, err)
		e.mu.Unlock()
	}()
	return e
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

func (e *Execution) Stop() {
	e.cancel.Do(func() { close(e.stop) })
	e.Wait()
}

func (e *Execution) Wait() {
	<-e.done
}

func (e *Execution) Logs(stdout, stderr io.Writer) error {
	if err := e.stdout.send(stdout); err != nil {
		return err
	}
	return e.stderr.send(stderr)
}
