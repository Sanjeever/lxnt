package runner

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Sanjeever/lxnt/internal/linux"
	"github.com/Sanjeever/lxnt/internal/oci"
)

const imagePin = "sha256:d68a82180f2cba5d3c92c67a16555defb24a863cca4e54450855f44f6c5676b1"

var fixtures = []string{"hello", "bad-fd", "bad-address", "unknown", "exit-group", "binary", "argv", "auxv", "fs", "tid", "credentials", "sigmask", "stat", "heap", "mapping", "input", "directory", "file", "pie", "process", "exec", "limits", "epoll", "extended", "float", "stream", "connect", "thread", "readv"}

func guestFiles(dir, name string) []string {
	if name == "file" || name == "readv" {
		return []string{filepath.Join(dir, "sample.bin")}
	}
	return nil
}

func input(name string) *bytes.Reader {
	if name == "input" {
		return bytes.NewReader([]byte("LXNT\x00\xff\r\n"))
	}
	return bytes.NewReader(nil)
}

func arguments(name string) []string {
	if name == "argv" {
		return []string{"LX NT", "", "客"}
	}
	return nil
}

func TestInstructionLimits(t *testing.T) {
	program := Program{Options: Options{Instructions: 100_000_001}, ELF: bytes.NewReader(nil)}
	if _, err := Exec(nil, program, nil, nil, nil); err == nil || err.Error() != "instruction budget exceeds 100000000" {
		t.Fatalf("standalone budget: %v", err)
	}
	o := Options{Instructions: 12_000_000_001}
	if _, err := o.ExecImage(&oci.Process{}, nil, nil, nil); err == nil || err.Error() != "instruction budget exceeds 12000000000" {
		t.Fatalf("image budget: %v", err)
	}
}

func TestLinuxFixtures(t *testing.T) {
	dir := os.Getenv("LXNT_REFERENCE")
	if dir == "" {
		t.Skip("set LXNT_REFERENCE to the complete Linux artifact directory")
	}
	t.Run("oci", func(t *testing.T) {
		p, err := oci.Load(filepath.Join(dir, "image"), imagePin)
		if err != nil {
			t.Fatal(err)
		}
		elf, err := os.ReadFile(filepath.Join(dir, "oci"))
		if err != nil || !bytes.Equal(p.ELF, elf) {
			t.Fatalf("image differs from Linux executable: %v", err)
		}
		for range 2 {
			var out, errout bytes.Buffer
			status, err := (Options{}).ExecImage(p, input("oci"), &out, &errout)
			if err != nil {
				t.Fatal(err)
			}
			checkOutput(t, dir, "oci", out.Bytes(), errout.Bytes(), int(status))
		}
		// 已有卷遮住镜像工作目录后，原编号可能指向另一个有效目录。
		p.VolumeDir, p.WorkingDir = "store", "/store/subdir"
		p.Files = append(p.Files, linux.File{Name: "store", Directory: true, Mode: 0755, Owner: &linux.Owner{}},
			linux.File{Name: "store/subdir", Directory: true, Mode: 0755, Owner: &linux.Owner{}})
		p.CWD, err = p.Identity.WorkingDirectory(p.Files, p.WorkingDir)
		if err != nil {
			t.Fatal(err)
		}
		p.Files[len(p.Files)-1].Name = "store/other"
		opts := Options{Save: func([]linux.File) error { return nil }}
		var out, errout bytes.Buffer
		if _, err := opts.ExecImage(p, input("oci"), &out, &errout); err == nil || !strings.Contains(err.Error(), "resolve working directory") {
			t.Fatalf("used stale working directory node: %v", err)
		}
	})
	for _, name := range fixtures {
		t.Run(name, func(t *testing.T) {
			f, err := os.Open(filepath.Join(dir, name))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			var stdout, stderr bytes.Buffer
			program := Program{ELF: f, Files: guestFiles(dir, name)}
			if name == "exec" {
				program.Executables = []string{filepath.Join(dir, name)}
			}
			if name == "pie" {
				ld, err := os.Open(filepath.Join(dir, "interpreter"))
				if err != nil {
					t.Fatal(err)
				}
				defer ld.Close()
				program.Interpreter = ld
			}
			status, err := Exec(append([]string{name}, arguments(name)...), program, input(name), &stdout, &stderr)
			if err != nil {
				t.Fatal(err)
			}
			checkOutput(t, dir, name, stdout.Bytes(), stderr.Bytes(), int(status))
		})
	}
}

func checkOutput(t *testing.T, dir, name string, stdout, stderr []byte, status int) {
	t.Helper()
	prefix := name + "."
	if name == "hello" {
		prefix = ""
	}
	for file, got := range map[string][]byte{
		"stdout.bin": stdout, "stderr.bin": stderr, "exit.txt": []byte(fmt.Sprintf("%d\n", status)),
	} {
		want, err := os.ReadFile(filepath.Join(dir, prefix+file))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s: got %q, Linux %q", file, got, want)
		}
	}
}

func TestCLI(t *testing.T) {
	dir, cli := os.Getenv("LXNT_REFERENCE"), os.Getenv("LXNT_CLI")
	if dir == "" || cli == "" {
		t.Skip("set LXNT_REFERENCE and LXNT_CLI to test the built command")
	}
	if root := os.Getenv("LXNT_BUILDKIT"); root != "" {
		t.Run("buildkit", func(t *testing.T) { checkBuildKit(t, cli, dir, root) })
	}
	t.Run("bind", func(t *testing.T) {
		layout := t.TempDir()
		pin := testLayout(t, layout, dir, []string{"file"}, nil)
		sample := filepath.Join(dir, "sample.bin")
		mount := t.TempDir()
		data, err := os.ReadFile(sample)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(mount, "sample.bin"), data, 0600); err != nil {
			t.Fatal(err)
		}
		for _, path := range []string{sample, mount} {
			out, errout, status, log := runCLI(t, cli, input("file"), "run", "--bind", path, "--digest", pin, layout)
			if len(log) != 0 {
				t.Fatalf("bind: %s", log)
			}
			checkOutput(t, dir, "file", out, errout, status)
		}
		for _, path := range []string{dir, filepath.Join(dir, "file")} {
			if _, _, status, log := runCLI(t, cli, input("file"), "run", "--bind", path, "--digest", pin, layout); status != 125 || len(log) == 0 {
				t.Fatalf("accepted invalid mount %s", path)
			}
		}
	})
	t.Run("log-limit", func(t *testing.T) {
		layout := t.TempDir()
		pin := testLayout(t, layout, dir, []string{"hello"}, nil)
		for _, limit := range []string{"7", "8"} {
			state := filepath.Join(t.TempDir(), "logs")
			out, errout, status, log := runCLI(t, cli, input("hello"), "run", "--digest", pin, "--log-limit", limit, "--state", state, layout)
			s := inspectCLI(t, cli, state)
			if limit == "7" {
				if status != 125 || string(out) != "LXNT\n" || len(errout) != 0 || !bytes.Contains(log, []byte("log limit reached")) ||
					s.Status != "failed" || s.LogLimit != 7 || s.ExitCode != nil {
					t.Fatalf("log limit: %d %q %q %q %+v", status, out, errout, log, s)
				}
			} else {
				checkOutput(t, dir, "hello", out, errout, status)
				if len(log) != 0 || s.Status != "exited" || s.LogLimit != 8 {
					t.Fatalf("exact limit: %s %+v", log, s)
				}
			}
			saved, savedErr := controlCLI(t, cli, "logs", state)
			if !bytes.Equal(out, saved) || !bytes.Equal(errout, savedErr) {
				t.Fatalf("saved logs: %q %q", saved, savedErr)
			}
		}
	})
	t.Run("port-limit", func(t *testing.T) {
		layout := t.TempDir()
		pin := testLayout(t, layout, dir, []string{"connect"}, nil)
		state := filepath.Join(t.TempDir(), "state")
		// connect 的第一个临时端口为 32768。让预算在 listen 之后耗尽。
		out, errout, status, log := runCLI(t, cli, input("connect"), "run", "--digest", pin, "--state", state, "--publish", "0:32768", "--instructions", "40", layout)
		s := inspectCLI(t, cli, state)
		if status != 125 || len(out)+len(errout) != 0 || !bytes.HasPrefix(log, []byte(s.Address+"\n")) ||
			s.Status != "failed" || s.Address == "" || !strings.HasPrefix(s.Error, "instruction limit reached at 0x") ||
			!bytes.Contains(log, []byte(s.Error)) || s.Instructions != 40 {
			t.Fatalf("port limit: %d %q %+v", status, log, s)
		}
		ln, err := net.Listen("tcp4", s.Address)
		if err != nil {
			t.Fatal(err)
		}
		ln.Close()
		controlCLI(t, cli, "rm", state)
	})
	t.Run("state", func(t *testing.T) {
		for _, limit := range []string{"1", "1000000", ""} {
			state := filepath.Join(t.TempDir(), "service")
			args := []string{"run", "--state", state, "--digest", imagePin}
			if limit != "" {
				args = append(args, "--instructions", limit)
			}
			args = append(args, filepath.Join(dir, "image"))
			out, errout, status, log := runCLI(t, cli, input("oci"), args...)
			if limit == "1" {
				if status != 125 || len(out)+len(errout) != 0 || !bytes.Contains(log, []byte("instruction limit reached")) {
					t.Fatalf("limit: %d %q %q %q", status, out, errout, log)
				}
			} else {
				checkOutput(t, dir, "oci", out, errout, status)
				if len(log) != 0 {
					t.Fatalf("diagnostics: %s", log)
				}
			}
			if _, _, status, log := runCLI(t, cli, input("oci"), args...); status != 125 || len(log) == 0 {
				t.Fatal("reused a state directory")
			}
			s := inspectCLI(t, cli, state)
			if limit == "" && s.Instructions != 2_000_000 || limit == "1000000" && s.Instructions != 1_000_000 {
				t.Fatalf("image instruction budget for %q: %d", limit, s.Instructions)
			}
			if limit == "1" {
				if s.Status != "failed" || s.ExitCode != nil || !bytes.Contains(log, []byte(s.Error)) || s.Error == "" {
					t.Fatalf("failure state: %+v", s)
				}
			} else if s.Status != "exited" || s.ExitCode == nil || *s.ExitCode != 28 || s.Error != "" {
				t.Fatalf("exit state: %+v", s)
			}
			got, gotErr := controlCLI(t, cli, "logs", state)
			if !bytes.Equal(got, out) || !bytes.Equal(gotErr, errout) {
				t.Fatalf("logs: %q %q", got, gotErr)
			}
			controlCLI(t, cli, "rm", state)
			if _, err := os.Stat(state); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("state after rm: %v", err)
			}
		}
	})
	t.Run("oci", func(t *testing.T) {
		layout := filepath.Join(dir, "image")
		for _, args := range [][]string{
			{"run", layout},
			{"run", "--digest", imagePin, "--digest", imagePin, layout},
			{"run", "--digest", imagePin, "--publish", "0:0", layout},
			{"run", "--digest", imagePin, "--log-limit", "1", layout},
			{"run", "--digest", imagePin, "--state", filepath.Join(t.TempDir(), "unused"), "--log-limit", "0", layout},
			{"run", "--digest", imagePin, "--publish", "127.0.0.1:6379:6379", layout},
			{"run", "--digest", imagePin, "--file", filepath.Join(dir, "sample.bin"), layout},
			{"run", "--digest", imagePin, "--instructions", "1", layout},
		} {
			out, errout, status, log := runCLI(t, cli, input("oci"), args...)
			if status != 125 || len(out)+len(errout) != 0 || len(log) == 0 {
				t.Fatalf("%v: status %d stdout %q stderr %q log %q", args, status, out, errout, log)
			}
		}
		for range 2 {
			out, errout, status, log := runCLI(t, cli, input("oci"), "run", "--digest", imagePin, layout)
			if len(log) != 0 {
				t.Fatalf("diagnostics: %s", log)
			}
			checkOutput(t, dir, "oci", out, errout, status)
		}
		out, errout, status, log := runCLI(t, cli, input("oci"), "run", "--digest", "latest", layout)
		if status != 125 || len(out)+len(errout) != 0 || !bytes.Contains(log, []byte("sha256")) {
			t.Fatalf("unverified image: status %d, stdout %q, stderr %q, diagnostics %q", status, out, errout, log)
		}
	})
	t.Run("instructions", func(t *testing.T) {
		for _, limit := range []string{"0", "1", "100000001"} {
			out, errout, status, log := runCLI(t, cli, input("hello"), "exec", "--instructions", limit, filepath.Join(dir, "hello"))
			if status != 125 || len(out)+len(errout) != 0 || len(log) == 0 ||
				(limit == "1") != bytes.Contains(log, []byte("instruction limit reached")) {
				t.Fatalf("limit %s: status %d, stdout %q, stderr %q, diagnostics %q", limit, status, out, errout, log)
			}
		}
		out, errout, status, log := runCLI(t, cli, input("hello"), "exec", "--instructions", "100000000", filepath.Join(dir, "hello"))
		if len(log) != 0 {
			t.Fatalf("diagnostics: %s", log)
		}
		checkOutput(t, dir, "hello", out, errout, status)
	})
	for _, name := range append(fixtures, "build.txt") {
		t.Run(name, func(t *testing.T) {
			args := []string{"exec"}
			if name == "exec" {
				args = append(args, "--executable", filepath.Join(dir, name))
			}
			if name == "pie" {
				args = append(args, "--interpreter", filepath.Join(dir, "interpreter"))
			}
			for _, path := range guestFiles(dir, name) {
				args = append(args, "--file", path)
			}
			args = append(args, filepath.Join(dir, name))
			args = append(args, arguments(name)...)
			out, errout, status, log := runCLI(t, cli, input(name), args...)
			if name == "build.txt" {
				if status != 125 || len(out) != 0 || len(errout) != 0 || !bytes.Contains(log, []byte("parse ELF")) {
					t.Fatalf("invalid ELF: status %d, stdout %q, stderr %q, diagnostics %q", status, out, errout, log)
				}
				return
			}
			if len(log) != 0 {
				t.Fatalf("diagnostics: %s", log)
			}
			checkOutput(t, dir, name, out, errout, status)
		})
	}
}

type serviceInfo struct {
	ID                             string
	ImageID                        string `json:"image_id"`
	Status, Digest, Address, Error string
	GuestPort                      uint16 `json:"guest_port"`
	ExitCode                       *uint8 `json:"exit_code"`
	Instructions                   uint64
	LogLimit                       uint64 `json:"log_limit"`
}

func inspectCLI(t *testing.T, cli, state string) serviceInfo {
	t.Helper()
	out, errout := controlCLI(t, cli, "inspect", state)
	var s serviceInfo
	if err := json.Unmarshal(out, &s); err != nil || len(errout) != 0 {
		t.Fatalf("inspect: %q %q %v", out, errout, err)
	}
	return s
}

func controlCLI(t *testing.T, cli, command, state string) ([]byte, []byte) {
	t.Helper()
	out, errout, status, log := runCLI(t, cli, bytes.NewReader(nil), command, state)
	if status != 0 || len(log) != 0 {
		t.Fatalf("%s: status %d, diagnostics %s", command, status, log)
	}
	return out, errout
}

func runCLI(t *testing.T, cli string, stdin *bytes.Reader, args ...string) ([]byte, []byte, int, []byte) {
	t.Helper()
	return runCLIWithin(t, 5*time.Second, cli, stdin, args...)
}

func runCLIWithin(t *testing.T, timeout time.Duration, cli string, stdin *bytes.Reader, args ...string) ([]byte, []byte, int, []byte) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	diag := filepath.Join(t.TempDir(), "diagnostics")
	cmd := exec.CommandContext(ctx, cli, args...)
	cmd.Stdin = stdin
	cmd.Env = append(os.Environ(), "LXNT_DIAGNOSTICS="+diag)
	var out, errout bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errout
	err := cmd.Run()
	if ctx.Err() != nil {
		t.Fatal(ctx.Err())
	}
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatal(err)
	}
	log, err := os.ReadFile(diag)
	if err != nil {
		t.Fatal(err)
	}
	return out.Bytes(), errout.Bytes(), cmd.ProcessState.ExitCode(), log
}
