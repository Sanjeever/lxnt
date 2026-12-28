package service

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"strings"
	"testing"
	"time"

	"github.com/Sanjeever/lxnt/internal/linux"
	"github.com/Sanjeever/lxnt/internal/oci"
)

func TestRestartBudget(t *testing.T) {
	z, err := zip.OpenReader("../../test/reference/elf.zip")
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	elf, err := fs.ReadFile(z, "exit-group")
	if err != nil {
		t.Fatal(err)
	}
	// 每次退出执行三条指令。第二次启动必须沿用剩下的一条。
	p := &oci.Process{Argv: []string{"exit-group"}, ELF: elf}
	run := Start(State{RestartAlways: true, Instructions: 4}, p, Resources{})
	defer run.Stop()
	select {
	case <-run.done:
	case <-time.After(3 * time.Second):
		t.Fatal("restart renewed the instruction budget")
	}
	if got := run.Inspect(); got.Status != "failed" || got.RestartCount != 1 || !strings.Contains(got.Error, "instruction limit") {
		t.Fatalf("restart result: %+v", got)
	}
}

func TestExecutionSignals(t *testing.T) {
	e := &Execution{state: State{Status: "running"}, signals: make(chan int, 2)}
	if e.Signal(9) || !e.Signal(1) || !e.Signal(3) || e.Signal(1) || <-e.signals != 1 || <-e.signals != 3 {
		t.Fatal("expected bounded HUP and QUIT delivery in request order")
	}
	e.state.Status = "exited"
	if e.Signal(1) {
		t.Fatal("accepted a signal after exit")
	}
}

func TestRequestedRestart(t *testing.T) {
	for _, outcome := range []string{"started", "failed", "cancelled", "stopped"} {
		t.Run(outcome, func(t *testing.T) {
			before := time.Now().Add(-time.Minute)
			e := &Execution{
				state:   State{ID: "same", Status: "running", RestartAlways: true, StartedAt: before, RestartCount: 3},
				signals: make(chan int, 2), stop: make(chan struct{}), done: make(chan struct{}),
			}
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			if err := e.Restart(ctx, "SIGTERM"); err == nil || len(e.signals) != 0 {
				t.Fatal("unsupported stop signal")
			}
			result := make(chan error, 1)
			go func() { result <- e.Restart(ctx, "SIGINT") }()
			select {
			case sig := <-e.signals:
				if sig != 2 {
					t.Fatalf("restart signal %d", sig)
				}
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			if err := e.Restart(ctx, "SIGINT"); err == nil || len(e.signals) != 0 {
				t.Fatal("queued a second restart")
			}
			if outcome == "cancelled" {
				cancel()
				if err := <-result; !errors.Is(err, context.Canceled) {
					t.Fatalf("cancel: %v", err)
				}
			}
			var events []string
			event := func(code *uint8) {
				if code == nil {
					events = append(events, "start")
				} else if *code == 0 {
					events = append(events, "die")
				}
			}
			if err := e.restartPolicy(event)(0); err != nil {
				t.Fatal(err)
			}
			select {
			case err := <-result:
				t.Fatalf("acknowledged before resource setup: %v", err)
			default:
			}
			if outcome == "failed" {
				e.mu.Lock()
				e.state.Error = "mount failed"
				e.mu.Unlock()
				close(e.done)
				if err := <-result; err == nil || err.Error() != "mount failed" {
					t.Fatalf("lost setup failure: %v", err)
				}
				return
			}
			if outcome == "stopped" {
				close(e.stop)
				e.started(event)
				if err := <-result; !errors.Is(err, linux.ErrStopped) || len(events) != 1 {
					t.Fatalf("stop during restart: %v events %v", err, events)
				}
				return
			}
			e.started(event)
			if outcome == "started" {
				if err := <-result; err != nil {
					t.Fatal(err)
				}
			}
			s := e.Inspect()
			if strings.Join(events, " ") != "die start" || s.ID != "same" || s.RestartCount != 3 ||
				!s.StartedAt.After(before) || s.Restarting || s.ExitCode != nil {
				t.Fatalf("restart: %+v events %v", s, events)
			}
		})
	}
}

func TestExecutionFailure(t *testing.T) {
	e := Start(State{ID: "bad"}, &oci.Process{ELF: []byte("broken")}, Resources{})
	select {
	case <-e.done:
	case <-time.After(2 * time.Second):
		t.Fatal("invalid image did not terminate")
	}
	e.Wait()
	e.Stop()
	e.Stop()
	s := e.Inspect()
	if s.Status != "failed" || s.Error == "" || s.ExitCode != nil || s.ID != "bad" {
		t.Fatalf("lost execution failure: %+v", s)
	}
}

func TestSessionLogBudget(t *testing.T) {
	e := new(Execution)
	remaining := uint64(5)
	out := logStream{&e.stdout, &remaining}
	errout := logStream{&e.stderr, &remaining}
	if n, err := out.Write([]byte("abc")); n != 3 || err != nil {
		t.Fatalf("stdout: %d %v", n, err)
	}
	if n, err := errout.Write([]byte("xyz")); n != 0 || !errors.Is(err, linux.ErrLogLimit) {
		t.Fatalf("over budget: %d %v", n, err)
	}
	if n, err := errout.Write([]byte("de")); n != 2 || err != nil || remaining != 0 {
		t.Fatalf("stderr: %d %v %d", n, err, remaining)
	}
	var stdout, stderr bytes.Buffer
	if err := e.Logs(&stdout, &stderr); err != nil || stdout.String() != "abc" || stderr.String() != "de" {
		t.Fatalf("snapshot: %q %q %v", stdout.Bytes(), stderr.Bytes(), err)
	}
}

func TestFollowLogs(t *testing.T) {
	e := &Execution{done: make(chan struct{})}
	e.stdout.Write([]byte("saved"))
	e.stderr.Write([]byte("warning"))
	live := e.SubscribeLogs(true)
	all := e.SubscribeLogs(false)
	r, w := io.Pipe()
	defer r.Close()
	var stderr bytes.Buffer
	go func() {
		w.CloseWithError(all(context.Background(), w, &stderr))
	}()
	// 读走首字节后，读者仍阻塞在历史日志的写入中。
	first := make([]byte, 1)
	if _, err := io.ReadFull(r, first); err != nil || string(first) != "s" {
		t.Fatalf("first byte %q: %v", first, err)
	}
	if !e.stdout.mu.TryLock() {
		t.Fatal("blocked reader holds the guest output lock")
	}
	e.stdout.mu.Unlock()
	e.stdout.Write([]byte("-live"))
	e.stderr.Write([]byte("!"))
	var other bytes.Buffer
	close(e.done)
	late := e.SubscribeLogs(false)
	if err := late(context.Background(), &other, nil); err != nil || other.String() != "saved-live" {
		t.Fatalf("late reader: %q %v", other.Bytes(), err)
	}
	var newOut, newErr bytes.Buffer
	if err := live(context.Background(), &newOut, &newErr); err != nil || newOut.String() != "-live" || newErr.String() != "!" {
		t.Fatalf("new output: %q %q %v", newOut.Bytes(), newErr.Bytes(), err)
	}
	rest, err := io.ReadAll(r)
	if err != nil || string(rest) != "aved-live" || stderr.String() != "warning!" {
		t.Fatalf("remaining logs: %q %q %v", rest, stderr.Bytes(), err)
	}
}

func TestFollowLogsDisconnect(t *testing.T) {
	e := &Execution{done: make(chan struct{})}
	e.stderr.Write([]byte("one"))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r, w := io.Pipe()
	defer r.Close()
	defer w.Close()
	done := make(chan error, 1)
	follow := e.SubscribeLogs(false)
	go func() { done <- follow(ctx, nil, w) }()
	read := func(want string) {
		t.Helper()
		got := make([]byte, len(want))
		if _, err := io.ReadFull(r, got); err != nil || string(got) != want {
			t.Fatalf("stderr %q: %v", got, err)
		}
	}
	read("one")
	e.stderr.Write([]byte("two"))
	read("two")
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("disconnect: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("reader remained subscribed")
	}
	r.Close()
	if err := follow(context.Background(), nil, w); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("closed pipe: %v", err)
	}
}
