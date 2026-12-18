package runner

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestApplications(t *testing.T) {
	root := os.Getenv("LXNT_APPS")
	if root == "" {
		t.Skip("run verify.ps1 -Full for the pinned guests")
	}
	cli, guests := os.Getenv("LXNT_CLI"), os.Getenv("LXNT_GUESTS")
	if cli == "" || guests == "" {
		t.Fatal("LXNT_CLI and LXNT_GUESTS are required")
	}
	for _, suite := range []string{"busybox", "alpine"} {
		t.Run(suite, func(t *testing.T) {
			dir := filepath.Join(root, suite)
			guest := filepath.Join(guests, "busybox")
			options := []string{"exec"}
			first := "plain"
			if suite == "alpine" {
				first = "echo"
				guest = filepath.Join(guests, "alpine", "bin", "busybox")
				options = append(options, "--interpreter", filepath.Join(guests, "alpine", "lib", "ld-musl-x86_64.so.1"))
			}
			compare := func(name, stdin string, args ...string) {
				t.Run(name, func(t *testing.T) {
					// BusyBox 根据 argv[0] 的 Linux 路径查找命令。
					command := append(append(options, filepath.ToSlash(guest)), args...)
					out, errout, status, log := runCLI(t, cli, bytes.NewReader([]byte(stdin)), command...)
					if len(log) > 0 {
						t.Fatalf("diagnostics: %s", log)
					}
					for suffix, got := range map[string][]byte{
						".out": out, ".err": errout, ".status": []byte(fmt.Sprintf("%d\n", status)),
					} {
						want, err := os.ReadFile(filepath.Join(dir, name+suffix))
						if err != nil {
							t.Fatal(err)
						}
						if !bytes.Equal(got, want) {
							t.Errorf("%s%s: got %q, Linux %q", name, suffix, got, want)
						}
					}
				})
			}
			compare(first, "", "echo", "LXNT")
			compare("empty", "", "echo")
			compare("utf8", "", "echo", "-n", "Hello, LXNT", "你好")
			if suite == "busybox" {
				compare("pipe", "LXNT\x00\xff\r\n", "cat")
				compare("eof", "", "cat")
				compare("missing", "", "cat", "missing")
				compare("listing", "", "ls", "-a", ".")
				options = append(options, "--file", filepath.Join(dir, "second.txt"), "--file", filepath.Join(dir, "sample.bin"))
				compare("joined", "", "cat", "sample.bin", "second.txt")
				compare("nonempty", "", "ls", "-a", ".")
			}
		})
	}
}
