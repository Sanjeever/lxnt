package runner

import (
	"bufio"
	"bytes"
	"context"
	"net"
	"os"
	"os/exec"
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
	server := exec.CommandContext(ctx, cli, "api", "--listen", "0")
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
	client := func(args ...string) (string, error) {
		cmd := exec.CommandContext(ctx, docker, append([]string{"--config", config}, args...)...)
		cmd.Env = append(os.Environ(), "DOCKER_HOST=", "DOCKER_CONTEXT=", "DOCKER_API_VERSION=", "DOCKER_TLS_VERIFY=", "DOCKER_TLS=", "DOCKER_CERT_PATH=")
		b, err := cmd.CombinedOutput()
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
