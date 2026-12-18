package runner

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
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
	checkRedisRun(t, cli, args, "", "", nil)
}

func checkRedisLifecycle(t *testing.T, cli, dir, pin string) {
	parent := t.TempDir()
	state := filepath.Join(parent, "redis")
	volume := filepath.Join(parent, "data")
	args := []string{"--volume", volume, "--publish", "0:16379", "--instructions", "20000000", "--digest", pin, dir}
	checkRedisRun(t, cli, append([]string{"run", "--state", state}, args...), state, pin, func(addr string) {
		redisExchange(t, addr, "SET lxnt-key LXNT", "+OK\r\n")
		redisExchange(t, addr, "GET lxnt-key", "$4\r\nLXNT\r\n")
		redisExchange(t, addr, "SAVE", "+OK\r\n")
		redisExchange(t, addr, "SET lxnt-key unsaved", "+OK\r\n")
		if runtime.GOOS == "windows" {
			// Windows 上保持一个不共享删除权限的读句柄，阻止下一次替换卷归档。
			f, err := os.Open(filepath.Join(volume, "files.zip"))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			redisExchange(t, addr, "SAVE", "-ERR\r\n")
			redisExchange(t, addr, "GET lxnt-key", "$7\r\nunsaved\r\n")
			if files, err := filepath.Glob(filepath.Join(volume, ".files-*")); err != nil || len(files) != 0 {
				t.Fatalf("temporary archives after failed save: %v %v", files, err)
			}
		}
	})
	// stop 取消解释器，rm 移除服务状态。新进程必须从独立卷恢复已保存的值。
	checkRedisRun(t, cli, append([]string{"run"}, args...), "", "", func(addr string) {
		redisExchange(t, addr, "GET lxnt-key", "$4\r\nLXNT\r\n")
	})
}

func checkRedisPersistence(t *testing.T, cli, dir, pin string) {
	volume := filepath.Join(t.TempDir(), "data")
	args := []string{"run", "--volume", volume, "--publish", "0:16379", "--instructions", "20000000", "--digest", pin, dir}
	checkRedisRun(t, cli, args, "", "", func(addr string) {
		redisExchange(t, addr, "SET lxnt-key LXNT", "+OK\r\n")
		redisExchange(t, addr, "GET lxnt-key", "$4\r\nLXNT\r\n")
		redisExchange(t, addr, "SAVE", "+OK\r\n")
		redisExchange(t, addr, "SET lxnt-key saved", "+OK\r\n")
		redisExchange(t, addr, "SAVE", "+OK\r\n")
		// 退出前确认目录同步已提交最终文件名，排除仅靠退出保存的情况。
		z, err := zip.OpenReader(filepath.Join(volume, "files.zip"))
		if err != nil {
			t.Fatal(err)
		}
		defer z.Close()
		if len(z.File) != 1 || z.File[0].Name != "dump.rdb" || z.File[0].UncompressedSize64 == 0 {
			t.Fatalf("expected one nonempty dump.rdb, got %v", z.File)
		}
		redisExchange(t, addr, "SET lxnt-key unsaved", "+OK\r\n")
	})
	checkRedisRun(t, cli, args, "", "", func(addr string) {
		redisExchange(t, addr, "GET lxnt-key", "$5\r\nsaved\r\n")
	})
}

func checkRedisRun(t *testing.T, cli string, args []string, state, pin string, exchange func(string)) {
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
	// 让 Redis 完成初始化并经历空闲事件轮询。
	time.Sleep(600 * time.Millisecond)
	if exchange != nil {
		exchange(addr)
	} else {
		redisExchange(t, addr, "SET lxnt-key LXNT", "+OK\r\n")
		redisExchange(t, addr, "GET lxnt-key", "$4\r\nLXNT\r\n")
	}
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
