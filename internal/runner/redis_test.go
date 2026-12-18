package runner

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"net"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func checkRedis(t *testing.T, cli, loader string, options []string) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	args := append(options, "--publish", "0:16379", loader, "--library-path", ".", "./redis-server",
		"--bind", "127.0.0.1", "--port", "16379", "--save", "", "--appendonly", "no")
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
	exchange := func(command, expected string) {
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
	// 让 Redis 完成初始化并经历空闲事件轮询，再建立三个独立连接。
	time.Sleep(600 * time.Millisecond)
	exchange("SET lxnt-key LXNT", "+OK\r\n")
	exchange("GET lxnt-key", "$4\r\nLXNT\r\n")
	exchange("SHUTDOWN NOSAVE", "")
	tail, err := io.ReadAll(reader)
	waitErr := cmd.Wait()
	if len(tail) != 0 || err != nil || waitErr != nil {
		t.Fatalf("wait %v, stdout %s, stderr %s (%v)", waitErr, log.String(), tail, err)
	}
	ln, err := net.Listen("tcp4", addr)
	if err != nil {
		t.Fatalf("rebind %s: %v", addr, err)
	}
	ln.Close()
}
