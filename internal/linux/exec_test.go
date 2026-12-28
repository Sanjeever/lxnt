package linux

import (
	"bytes"
	"encoding/binary"
	"io"
	"slices"
	"testing"
)

func TestLeaderExecScript(t *testing.T) {
	mem := make(data, 256)
	copy(mem, "./entry\x00unused\x00argument\x00")
	binary.LittleEndian.PutUint64(mem[32:], 8)
	binary.LittleEndian.PutUint64(mem[40:], 15)
	task := NewTask(mem, io.Discard, io.Discard)
	task.LoadFiles([]File{{Name: "entry", Executable: true, Data: []byte("#!/shell -e x\n")}, {Name: "shell", Executable: true, Data: []byte("interpreter")}})
	task.SpawnThread = func(int32, uint64, uint64) {}
	if task.clone([6]uint64{0xd0f00, 240}) != 2 {
		t.Fatal("clone")
	}
	task.ReplaceImage = func([]byte, []string, []string) error { return io.ErrUnexpectedEOF }
	if got := task.execve(0, 32, 0); got != enoexec || !task.Threaded() {
		t.Fatalf("failed exec lost threads: %d", got)
	}
	task.ReplaceImage = func(elf []byte, args, env []string) error {
		if string(elf) != "interpreter" || !slices.Equal(args, []string{"/shell", "-e x", "./entry", "argument"}) {
			t.Fatalf("script: %q %q", elf, args)
		}
		return nil
	}
	if got := task.execve(0, 32, 0); got != 0 || task.Threaded() || task.executable != 2 || task.tgkill(1, 2, 0) != -3 {
		t.Fatalf("exec state: %d", got)
	}
	task.Files[1].Executable = false
	if got := task.execve(0, 32, 0); got != eacces {
		t.Fatalf("interpreter permission: %d", got)
	}
}

func TestNestedScriptExec(t *testing.T) {
	task := NewTask(data("./a\x00./b\x00"), io.Discard, io.Discard)
	task.LoadFiles([]File{
		{Name: "a", Executable: true, Data: []byte("#!./b\n")},
		{Name: "b", Executable: true, Data: []byte("#!./c outer\n")},
		{Name: "c", Executable: true, Data: []byte("#!./d\n")},
		{Name: "d", Executable: true, Data: []byte("#!./e\n")},
		{Name: "e", Executable: true, Data: []byte("#!./f\n")},
		{Name: "f", Executable: true, Data: []byte("#!./tool inner flag\n")},
		{Name: "tool", Data: []byte("binary")},
	})
	task.ReplaceImage = func(elf []byte, args, env []string) error {
		want := []string{"./tool", "inner flag", "./f", "./e", "./d", "./c", "outer", "./b"}
		if string(elf) != "binary" || !slices.Equal(args, want) {
			t.Fatalf("interpreter %q arguments %q", elf, args)
		}
		return nil
	}
	if got := task.execve(4, 0, 0); got != eacces {
		t.Fatalf("final interpreter permission: %d", got)
	}
	task.Files[6].Executable = true
	if got := task.execve(0, 0, 0); got != eloop || task.executable != 0 {
		t.Fatalf("six scripts: %d, executable %d", got, task.executable)
	}
	if got := task.execve(4, 0, 0); got != 0 || task.executable != 7 {
		t.Fatalf("five scripts: %d, executable %d", got, task.executable)
	}
}

func TestExecState(t *testing.T) {
	mem := make(data, 128)
	copy(mem, "./app\x00plain\x00.\x00missing\x00")
	task := NewTask(mem, io.Discard, io.Discard)
	task.Files = []File{{Name: "app", Data: []byte("program"), Executable: true}, {Name: "plain"}}
	task.clearChildTID, task.blocked = 111, 42
	task.actions[0] = signalAction{handler: 0x1234, mask: 2}
	task.actions[1] = signalAction{handler: 1, flags: 4}
	if task.pipe(64) != 0 || task.fcntl(4, 2, 1) != 0 {
		t.Fatal("setup")
	}
	task.ReplaceImage = func([]byte, []string, []string) error { return io.ErrUnexpectedEOF }
	binary.LittleEndian.PutUint64(mem[32:], ^uint64(0))
	for _, tc := range []struct {
		path, args, env uint64
		want            int64
	}{
		{0, 0, 0, enoexec}, {6, 0, 0, eacces}, {12, 0, 0, eacces}, {14, 0, 0, enoent},
		{128, 0, 0, efault}, {0, 121, 0, efault}, {0, 32, 0, efault}, {0, 0, 32, efault},
	} {
		if got := task.execve(tc.path, tc.args, tc.env); got != tc.want {
			t.Errorf("%+v: got %d", tc, got)
		}
		if task.clearChildTID != 111 || task.fcntl(4, 1, 0) != 1 || task.actions[0].handler != 0x1234 {
			t.Fatal("failed exec changed task state")
		}
	}
	task.ReplaceImage = func(image []byte, args, env []string) error {
		if string(image) != "program" || !slices.Equal(args, []string{""}) || len(env) != 0 {
			t.Fatalf("image %q, args %q, env %q", image, args, env)
		}
		return nil
	}
	if task.execve(0, 0, 0) != 0 || task.clearChildTID != 0 || task.blocked != 42 || task.descriptor(4) != closedFD {
		t.Fatal("incorrect state after exec")
	}
	if task.actions[0] != (signalAction{}) || task.actions[1] != (signalAction{handler: 1}) {
		t.Fatal("incorrect signal dispositions after exec")
	}
	if n, err := task.read(3, 64, 1); n != 0 || err != nil {
		t.Fatalf("expected EOF: %d %v", n, err)
	}
}

func TestExecVectorBudget(t *testing.T) {
	mem := make(data, maxExecArgs+32)
	binary.LittleEndian.PutUint64(mem[8:], 24)
	copy(mem[24:], bytes.Repeat([]byte{'x'}, maxExecArgs-9))
	task := NewTask(mem, io.Discard, io.Discard)
	remaining := maxExecArgs
	if args, errno := task.execVector(8, &remaining); errno != 0 || len(args) != 1 || remaining != 0 {
		t.Fatal("exact fit rejected")
	}
	if _, errno := task.execVector(8, &remaining); errno != e2big {
		t.Fatal("environment exceeded shared argument budget")
	}
}
