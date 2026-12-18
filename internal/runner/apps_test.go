package runner

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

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
	t.Run("docker", func(t *testing.T) { checkDocker(t, cli) })
	for _, suite := range []string{"busybox", "alpine"} {
		t.Run(suite, func(t *testing.T) {
			dir := filepath.Join(root, suite)
			guest := filepath.Join(guests, "busybox")
			var interpreter string
			options := []string{"exec"}
			first := "plain"
			if suite == "alpine" {
				first = "echo"
				guest = filepath.Join(guests, "alpine", "bin", "busybox")
				interpreter = filepath.Join(guests, "alpine", "lib", "ld-musl-x86_64.so.1")
				options = append(options, "--interpreter", interpreter)
				checkRELRO(t, guest, interpreter)
			}
			compare := func(name, stdin string, args ...string) {
				t.Run(name, func(t *testing.T) {
					// BusyBox 根据 argv[0] 的 Linux 路径查找命令。
					command := append(append(options, filepath.ToSlash(guest)), args...)
					timeout := 5 * time.Second
					if name == "redis" {
						timeout = 15 * time.Second
					}
					out, errout, status, log := runCLIWithin(t, timeout, cli, bytes.NewReader([]byte(stdin)), command...)
					if len(log) > 0 {
						t.Fatalf("diagnostics: %s", log)
					}
					if name == "pipeline" {
						checkPipelineFile(t, dir, guest, interpreter, args, status)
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
				options = append(options, "--executable", interpreter, "--executable", guest)
				compare("pipeline", "", "sh", "-c", `printf "LXNT\n" | ./ld-musl-x86_64.so.1 ./busybox cat >result.bin && exit 37`)
				guest = filepath.Join(dir, "caller")
				options = []string{"exec", "--interpreter", interpreter, "--executable", filepath.Join(dir, "libadd.so")}
				compare("shared", "")
				guest = interpreter
				options = []string{"exec", "--instructions", "20000000"}
				for _, file := range []string{"usr/lib/libcrypto.so.3", "usr/lib/libssl.so.3", "usr/bin/redis-server"} {
					options = append(options, "--executable", filepath.Join(guests, "alpine", file))
				}
				compare("redis", "", "--library-path", ".", "./redis-server", "--version")
				t.Run("service", func(t *testing.T) {
					args := append(options, "--publish", "0:16379", guest)
					checkRedis(t, cli, append(args, redisCommand...))
				})
				t.Run("image", func(t *testing.T) {
					dir, pin := redisLayout(t, guests)
					checkRedis(t, cli, []string{"run", "--publish", "0:16379", "--instructions", "20000000", "--digest", pin, dir})
				})
				t.Run("persistence", func(t *testing.T) {
					dir, pin := redisLayout(t, guests)
					checkRedisPersistence(t, cli, dir, pin)
				})
				t.Run("lifecycle", func(t *testing.T) {
					dir, pin := redisLayout(t, guests)
					checkRedisLifecycle(t, cli, dir, pin)
				})
				t.Run("volume", func(t *testing.T) {
					checkVolume(t, cli, guests, dir)
				})
			}
			if suite == "busybox" {
				compare("pipe", "LXNT\x00\xff\r\n", "cat")
				compare("eof", "", "cat")
				compare("missing", "", "cat", "missing")
				compare("listing", "", "ls", "-a", ".")
				options = append(options, "--file", filepath.Join(dir, "second.txt"), "--file", filepath.Join(dir, "sample.bin"))
				compare("joined", "", "cat", "sample.bin", "second.txt")
				compare("nonempty", "", "ls", "-a", ".")
				t.Run("http", func(t *testing.T) { compareHTTP(t, cli, guest, dir) })
			}
		})
	}
}

func checkVolume(t *testing.T, cli, guests, reference string) {
	t.Helper()
	root := filepath.Join(guests, "alpine")
	volume := filepath.Join(t.TempDir(), "volume")
	state := filepath.Join(t.TempDir(), "run")
	run := func(args []string, managed bool) ([]byte, int, []byte) {
		t.Helper()
		layout := t.TempDir()
		pin := testLayout(t, layout, root, []string{"lib/ld-musl-x86_64.so.1", "bin/busybox"}, append([]string{"./busybox"}, args...))
		command := []string{"run", "--volume", volume, "--digest", pin}
		if managed {
			command = append(command, "--state", state)
		}
		out, errout, status, log := runCLI(t, cli, bytes.NewReader(nil), append(command, layout)...)
		if len(errout) != 0 {
			t.Fatalf("volume stderr: %q", errout)
		}
		return out, status, log
	}
	script := `printf "LXNT\n" | ./ld-musl-x86_64.so.1 ./busybox cat >result.bin && exit 37`
	if out, status, log := run([]string{"sh", "-c", script}, true); status != 37 || len(out)+len(log) != 0 {
		t.Fatalf("volume write: %d %q %s", status, out, log)
	}
	controlCLI(t, cli, "rm", state)
	// 覆盖后耗尽指令预算，下一次挂载必须保留上次正常退出时的数据。
	if out, status, log := run([]string{"sh", "-c", `echo lost >result.bin && echo written && while :; do :; done`}, false); status != 125 ||
		string(out) != "written\n" || !bytes.Contains(log, []byte("instruction limit reached")) {
		t.Fatalf("volume fault: %d %q %s", status, out, log)
	}
	want, err := os.ReadFile(filepath.Join(reference, "result.bin"))
	if err != nil {
		t.Fatal(err)
	}
	// Windows 上打开的读句柄会阻止替换。只读运行必须复用原归档。
	archive := filepath.Join(volume, "files.zip")
	held, err := os.Open(archive)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	before, err := held.Stat()
	if err != nil {
		t.Fatal(err)
	}
	if out, status, log := run([]string{"cat", "result.bin"}, false); status != 0 || !bytes.Equal(out, want) || len(log) != 0 {
		t.Fatalf("volume read: %d %q %s, Linux %q", status, out, log, want)
	}
	if after, err := os.Stat(archive); err != nil || !os.SameFile(before, after) {
		t.Fatalf("read-only run replaced volume: %v", err)
	}
}

func checkPipelineFile(t *testing.T, dir, guest, interpreter string, args []string, status int) {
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
	program := Program{ELF: f, Interpreter: ld, Executables: []string{interpreter, guest}}
	var out, errout bytes.Buffer
	got, files, err := execute(append([]string{filepath.ToSlash(guest)}, args...), program, bytes.NewReader(nil), &out, &errout)
	if err != nil || int(got) != status || out.Len() != 0 || errout.Len() != 0 {
		t.Fatalf("pipeline: status %d, stdout %q, stderr %q, %v", got, out.Bytes(), errout.Bytes(), err)
	}
	want, err := os.ReadFile(filepath.Join(dir, "result.bin"))
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		if file.Name == "result.bin" {
			if !bytes.Equal(file.Data, want) {
				t.Fatalf("result.bin: got %q, Linux %q", file.Data, want)
			}
			return
		}
	}
	t.Fatal("pipeline did not create result.bin")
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
