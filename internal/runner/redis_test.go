package runner

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var redisCommand = []string{"--library-path", ".", "./redis-server",
	"--bind", "127.0.0.1", "--port", "16379", "--save", "", "--appendonly", "no"}

func redisExchange(t *testing.T, addr, command, expected string) {
	t.Helper()
	conn, err := net.DialTimeout("tcp4", addr, 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(8 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(conn, command+"\r\n"); err != nil {
		t.Fatal(err)
	}
	if expected == "" {
		if b, err := io.ReadAll(io.LimitReader(conn, 4096)); err != nil || len(b) != 0 {
			t.Fatalf("%s: expected EOF, got %q %v", command, b, err)
		}
		return
	}
	reply := make([]byte, len(expected))
	if _, err := io.ReadFull(conn, reply); err != nil || string(reply) != expected {
		t.Fatalf("%s: %q, %v", command, reply, err)
	}
}

func checkRedis(t *testing.T, cli string, args []string) {
	checkRedisRun(t, cli, args, "", "")
}

func checkRedisLifecycle(t *testing.T, cli, dir, pin string) {
	state := filepath.Join(t.TempDir(), "redis")
	checkRedisRun(t, cli, []string{"run", "--state", state, "--publish", "0:16379", "--instructions", "20000000", "--digest", pin, dir}, state, pin)
}

func checkRedisRun(t *testing.T, cli string, args []string, state, pin string) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, cli, args...)
	cmd.Env = append(os.Environ(), "LXNT_DIAGNOSTICS=")
	var log bytes.Buffer
	cmd.Stdout = &log
	stderr, err := cmd.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	reader := bufio.NewReader(stderr)
	defer func() {
		if cmd.ProcessState == nil {
			cancel()
			tail, _ := io.ReadAll(reader)
			cmd.Wait()
			t.Logf("stdout %s, stderr %s", log.String(), tail)
		}
	}()
	line, err := reader.ReadString('\n')
	addr := strings.TrimSpace(line)
	if err != nil || !strings.HasPrefix(addr, "127.0.0.1:") {
		t.Fatalf("publish: %q %v", line, err)
	}
	// 让 Redis 完成初始化并经历空闲事件轮询，再建立三个独立连接。
	time.Sleep(600 * time.Millisecond)
	redisExchange(t, addr, "SET lxnt-key LXNT", "+OK\r\n")
	redisExchange(t, addr, "GET lxnt-key", "$4\r\nLXNT\r\n")
	if state == "" {
		redisExchange(t, addr, "SHUTDOWN NOSAVE", "")
	} else {
		s := inspectCLI(t, cli, state)
		if s.Status != "running" || s.Digest != pin || s.GuestPort != 16379 || s.Address != addr || s.ExitCode != nil || s.Instructions != 20000000 || s.LogLimit != 16<<20 {
			t.Fatalf("running state: %+v", s)
		}
		out, errout := controlCLI(t, cli, "logs", state)
		if !bytes.Contains(out, []byte("Ready to accept connections")) || len(errout) != 0 {
			t.Fatalf("Redis logs: %q, %q", out, errout)
		}
		if _, _, status, diag := runCLI(t, cli, bytes.NewReader(nil), "rm", state); status != 125 || len(diag) == 0 {
			t.Fatal("removed running service")
		}
		docker := dockerClient(t, cli, state)
		list, err := docker("ps", "--format", "{{.Names}} {{.State}} {{.Ports}}").CombinedOutput()
		if err != nil || strings.TrimSpace(string(list)) != "redis running "+addr+"->16379/tcp" {
			t.Fatalf("running container: %s %v", list, err)
		}
		controlCLI(t, cli, "stop", state)
		if ids, err := docker("ps", "-q").CombinedOutput(); err != nil || len(ids) != 0 {
			t.Fatalf("containers after stop: %s %v", ids, err)
		}
	}
	tail, err := io.ReadAll(reader)
	waitErr := cmd.Wait()
	if state != "" && cmd.ProcessState.ExitCode() == 137 {
		s := inspectCLI(t, cli, state)
		if s.Status != "stopped" || s.ExitCode != nil || s.Error != "" {
			t.Fatalf("stopped state: %+v", s)
		}
		out, errout := controlCLI(t, cli, "logs", state)
		if !bytes.Equal(log.Bytes(), out) || len(errout) != 0 {
			t.Fatalf("saved logs: %q, %q", out, errout)
		}
		controlCLI(t, cli, "rm", state)
	} else if state != "" || waitErr != nil {
		t.Fatalf("wait %v, stdout %s, stderr %s", waitErr, log.String(), tail)
	}
	if len(tail) != 0 || err != nil {
		t.Fatalf("wait %v, stdout %s, stderr %s (%v)", waitErr, log.String(), tail, err)
	}
	ln, err := net.Listen("tcp4", addr)
	if err != nil {
		t.Fatalf("rebind %s: %v", addr, err)
	}
	ln.Close()
}
