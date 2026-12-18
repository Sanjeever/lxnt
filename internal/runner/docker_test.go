package runner

import (
	"bufio"
	"bytes"
	"context"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func checkDocker(t *testing.T, cli string) {
	docker := os.Getenv("LXNT_DOCKER")
	if docker == "" {
		t.Fatal("LXNT_DOCKER is required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	state := filepath.Join(t.TempDir(), "demo")
	dir, layout := os.Getenv("LXNT_REFERENCE"), t.TempDir()
	pin := testLayout(t, layout, dir, []string{"hello"}, nil)
	start := func() serviceInfo {
		out, errout, status, log := runCLI(t, cli, input("hello"), "run", "--state", state, "--digest", pin, layout)
		checkOutput(t, dir, "hello", out, errout, status)
		if len(log) != 0 {
			t.Fatalf("guest diagnostics: %s", log)
		}
		return inspectCLI(t, cli, state)
	}
	s := start()
	server := exec.CommandContext(ctx, cli, "api", "--listen", "0", "--state", state)
	server.Env = append(os.Environ(), "LXNT_DIAGNOSTICS=")
	var diag bytes.Buffer
	server.Stderr = &diag
	stdout, err := server.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cancel()
		if server.ProcessState == nil {
			server.Wait()
		}
		if diag.Len() != 0 {
			t.Errorf("API diagnostics: %s", diag.String())
		}
	}()
	line, err := bufio.NewReader(stdout).ReadString('\n')
	endpoint := strings.TrimSpace(line)
	if err != nil || !strings.HasPrefix(endpoint, "tcp://127.0.0.1:") {
		t.Fatalf("API address %q: %v", line, err)
	}
	config := t.TempDir()
	command := func(args ...string) *exec.Cmd {
		cmd := exec.CommandContext(ctx, docker, append([]string{"--config", config}, args...)...)
		cmd.Env = append(os.Environ(), "DOCKER_HOST=", "DOCKER_CONTEXT=", "DOCKER_API_VERSION=", "DOCKER_TLS_VERIFY=", "DOCKER_TLS=", "DOCKER_CERT_PATH=")
		return cmd
	}
	client := func(args ...string) (string, error) {
		b, err := command(args...).CombinedOutput()
		return strings.TrimSpace(string(b)), err
	}
	if out, err := client("context", "create", "lxnt", "--docker", "host="+endpoint); err != nil {
		t.Fatalf("create: %s %v", out, err)
	}
	if out, err := client("context", "use", "lxnt"); err != nil {
		t.Fatalf("use: %s %v", out, err)
	}
	if out, err := client("context", "show"); err != nil || out != "lxnt" {
		t.Fatalf("show: %s %v", out, err)
	}
	format := "{{.Client.Version}} {{.Server.Platform.Name}} {{.Server.APIVersion}} {{.Server.Os}}/{{.Server.Arch}}"
	if out, err := client("version", "--format", format); err != nil || out != "27.5.1 LXNT 1.47 linux/amd64" {
		t.Fatalf("version: %s %v", out, err)
	}
	if out, err := client("ps"); err == nil || !strings.Contains(out, "unsupported LXNT API request") {
		t.Fatalf("unsupported ps: %s %v", out, err)
	}
	if len(s.ID) != 64 || !strings.HasPrefix(s.ImageID, "sha256:") || s.ImageID == pin {
		t.Fatalf("service identities: %+v", s)
	}
	format = "{{.Name}} {{.Config.Image}} {{.Image}} {{.State.Status}} {{.State.Running}} {{.State.ExitCode}}"
	for _, name := range []string{"demo", s.ID} {
		out, err := client("container", "inspect", "--format", format, name)
		if err != nil || out != "/demo "+pin+" "+s.ImageID+" exited false 42" {
			t.Fatalf("inspect %s: %s %v", name, out, err)
		}
	}
	if out, err := client("container", "inspect", "unknown"); err == nil {
		t.Fatalf("inspected an unknown container: %s", out)
	}
	logs := command("logs", "demo")
	var out, errout bytes.Buffer
	logs.Stdout, logs.Stderr = &out, &errout
	if err := logs.Run(); err != nil || out.String() != "LXNT\n" || errout.String() != "ok\n" {
		t.Fatalf("docker logs: stdout %q stderr %q %v", out.Bytes(), errout.Bytes(), err)
	}
	if out, err := client("logs", "--tail", "1", "demo"); err == nil || !strings.Contains(out, "tail=all") {
		t.Fatalf("unsupported tail: %s %v", out, err)
	}
	controlCLI(t, cli, "rm", state)
	if next := start(); next.ID == s.ID {
		t.Fatal("reused container identity")
	}
	if out, err := client("container", "inspect", "demo"); err == nil {
		t.Fatalf("exposed replacement container: %s", out)
	}
	if out, err := client("logs", "demo"); err == nil || strings.Contains(out, "LXNT\n") {
		t.Fatalf("exposed replacement logs: %s", out)
	}
	if err := server.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	server.Wait()
	ln, err := net.Listen("tcp4", strings.TrimPrefix(endpoint, "tcp://"))
	if err != nil {
		t.Fatal(err)
	}
	ln.Close()
}
