package runner

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func compareHTTP(t *testing.T, cli, guest, dir string) {
	read := func(name string) []byte {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	request := read("http.request")
	before := time.Now().Unix()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, cli, "exec", "--listen", "0", "--file", filepath.Join(dir, "second.txt"), filepath.ToSlash(guest), "httpd", "-i", "-h", ".")
	diag := filepath.Join(t.TempDir(), "diagnostics")
	cmd.Env = append(os.Environ(), "LXNT_DIAGNOSTICS="+diag)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	ready, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if cmd.ProcessState == nil {
			cancel()
			cmd.Wait()
		}
	}()
	line, err := bufio.NewReader(ready).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	addr := strings.TrimSpace(line)
	if !strings.HasPrefix(addr, "127.0.0.1:") {
		t.Fatalf("unexpected listener %q", addr)
	}
	conn, err := net.DialTimeout("tcp4", addr, 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Write(request); err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(io.LimitReader(conn, 64<<10))
	if err != nil {
		t.Fatal(err)
	}
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	waitErr := cmd.Wait()
	log, err := os.ReadFile(diag)
	if err != nil || waitErr != nil || len(log) != 0 || !bytes.Equal(stderr.Bytes(), read("http.err")) ||
		fmt.Sprintf("%d\n", cmd.ProcessState.ExitCode()) != string(read("http.status")) {
		t.Fatalf("httpd: %v, stderr %q, diagnostics %q (%v)", waitErr, stderr.Bytes(), log, err)
	}
	rebound, err := net.Listen("tcp4", addr)
	if err != nil {
		t.Fatalf("rebind %s: %v", addr, err)
	}
	rebound.Close()

	resp, err := http.ReadResponse(bufio.NewReader(bytes.NewReader(raw)), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	after := time.Now().Unix()
	for _, key := range []string{"Date", "Last-Modified"} {
		value := resp.Header.Get(key)
		stamp, err := http.ParseTime(value)
		if err != nil || stamp.Unix() < before || stamp.Unix() > after {
			t.Fatalf("%s outside invocation: %q", key, value)
		}
		if key == "Last-Modified" {
			tag := fmt.Sprintf(`"%x-%x"`, stamp.Unix(), resp.ContentLength)
			if resp.Header.Get("ETag") != tag {
				t.Fatalf("ETag %q, want %q", resp.Header.Get("ETag"), tag)
			}
		}
		raw = bytes.Replace(raw, []byte(key+": "+value+"\r\n"), nil, 1)
	}
	raw = bytes.Replace(raw, []byte("ETag: "+resp.Header.Get("ETag")+"\r\n"), nil, 1)
	if want := read("http.out"); !bytes.Equal(raw, want) {
		t.Fatalf("response %q, Linux %q", raw, want)
	}
}
