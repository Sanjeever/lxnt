package service

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestInterruptedRun(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "service")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	owner, err := createOwner(filepath.Join(dir, "owner"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { owner.Close() })
	if err := writeState(filepath.Join(dir, "lxnt.json"), State{Digest: "test", Status: "running"}); err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]string{"result.tmp": "{", "stdout": "out\x00", "stderr": "err\xff", "unrelated": "keep"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if s, err := Inspect(dir); err != nil || s.Status != "running" {
		t.Fatalf("active run: %+v %v", s, err)
	}
	if Signal(dir, "KILL") == nil || Signal(dir, "HUP") != nil || Signal(dir, "QUIT") != nil {
		t.Fatal("guest signal requests")
	}
	var commands [2]byte
	if _, err := owner.ReadAt(commands[:], 0); err != nil || string(commands[:]) != "HQ" {
		t.Fatalf("owner commands: %q %v", commands, err)
	}
	if err := owner.Close(); err != nil {
		t.Fatal(err)
	}
	if s, err := Inspect(dir); err != nil || s.Status != "interrupted" || s.ExitCode != nil {
		t.Fatalf("lost owner: %+v %v", s, err)
	}
	if Signal(dir, "HUP") == nil {
		t.Fatal("signalled an interrupted service")
	}
	if err := Stop(dir); err == nil {
		t.Fatal("reported an interrupted run as stopped")
	}
	if err := Remove(dir); err == nil {
		t.Fatal("removed directory containing an unrelated file")
	}
	var out, errout bytes.Buffer
	if err := Logs(dir, &out, &errout); err != nil || out.String() != "out\x00" || errout.String() != "err\xff" {
		t.Fatalf("logs: %q %q %v", out.Bytes(), errout.Bytes(), err)
	}
	if err := os.Remove(filepath.Join(dir, "unrelated")); err != nil {
		t.Fatal(err)
	}
	if err := Remove(dir); err != nil {
		t.Fatal(err)
	}
}
