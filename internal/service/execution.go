package service

import (
	"bytes"
	"context"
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

func Start(s State, p *oci.Process, stdin io.Reader) *Execution {
	if stdin == nil {
		stdin = bytes.NewReader(nil)
	}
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
		code, err := opts.ExecImage(p, stdin,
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
