package service

import (
	"bytes"
	"errors"
	"testing"
	"time"

	"github.com/Sanjeever/lxnt/internal/linux"
	"github.com/Sanjeever/lxnt/internal/oci"
)

func TestExecutionFailure(t *testing.T) {
	e := Start(State{ID: "bad"}, &oci.Process{ELF: []byte("broken")})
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
