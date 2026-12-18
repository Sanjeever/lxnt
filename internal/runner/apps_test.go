package runner

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/Sanjeever/lxnt/internal/cpu"
	"github.com/Sanjeever/lxnt/internal/linux"
	"github.com/Sanjeever/lxnt/internal/loader"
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
				interpreter := filepath.Join(guests, "alpine", "lib", "ld-musl-x86_64.so.1")
				options = append(options, "--interpreter", interpreter)
				checkRELRO(t, guest, interpreter)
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
			if suite == "alpine" {
				compare("shell", "", "sh", "-c", `printf "LXNT\n" && exit 37`)
				compare("builtins", "", "sh", "-c", `printf "LXNT\n" | { read line && echo "$line" >&2 && echo done && exit 37; }`)
				compare("redirect", "", "sh", "-c", `echo OLD-DATA >output.bin && printf "LXNT\n" | { read line && printf "%s" "$line" >output.bin; } && echo "!" >>output.bin && read value <output.bin && echo "$value" && exit 37`)
			}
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

// echo 在 mprotect 返回 ENOSYS 时也能成功，必须单独检查重定位后的权限。
func checkRELRO(t *testing.T, guest, interpreter string) {
	t.Helper()
	f, err := os.Open(guest)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	ld, err := os.Open(interpreter)
	if err != nil {
		t.Fatal(err)
	}
	defer ld.Close()
	img, err := loader.Load(f, ld)
	if err != nil {
		t.Fatal(err)
	}
	m, err := img.Map("busybox", "echo")
	if err != nil {
		t.Fatal(err)
	}
	c := cpu.New(m, img.Start, m.StackPointer, instructionLimit)
	task := linux.NewTask(m, io.Discard, io.Discard)
	for _, want := range []struct{ start, size, firstByte uint64 }{
		{0x4000000a1000, 4096, 0x4000000a1aa0},
		{0x5555000c2000, 16384, 0x5555000c2810},
	} {
		for {
			if err := c.Run(); err != nil {
				t.Fatal(err)
			}
			r := c.Regs
			_, exit, err := task.Handle(&c.Regs)
			if err != nil || exit {
				t.Fatalf("stopped before RELRO at %#x: %v", want.start, err)
			}
			if r[cpu.RAX] != 10 {
				continue
			}
			if r[cpu.RDI] != want.start || r[cpu.RSI] != want.size || r[cpu.RDX] != 1 || c.Regs[cpu.RAX] != 0 {
				t.Fatalf("mprotect(%#x, %d, %d) = %d", r[cpu.RDI], r[cpu.RSI], r[cpu.RDX], int64(c.Regs[cpu.RAX]))
			}
			break
		}
		end := want.start + want.size
		for at := want.firstByte; at < end; at = (at &^ 4095) + 4096 {
			if m.Read(at, make([]byte, 1)) != nil || m.Write(at, []byte{0}) == nil {
				t.Fatalf("expected read-only memory at %#x", at)
			}
		}
		if m.WritablePrefix(end, 1) != 1 || m.WritablePrefix(end-1, 1) != 0 {
			t.Fatalf("wrong RELRO boundary at %#x", end)
		}
	}
}
