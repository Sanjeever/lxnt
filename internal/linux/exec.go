package linux

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"strings"
)

const (
	e2big       = -7
	enoexec     = -8
	maxExecArgs = 128 << 10
	// Linux exec_binprm 允许初始脚本之后再经过四层脚本解释器。
	MaxScriptDepth = 5
)

func (t *Task) execve(path, args, env uint64) int64 {
	if t.ReplaceImage == nil || t.tid != t.pid {
		return enosys
	}
	node, _, errno := t.lookup(path)
	if errno != 0 {
		return errno
	}
	if node == 0 || !t.Files[node-1].canExecute(t.Identity()) {
		return eacces
	}
	remaining := maxExecArgs
	argv, errno := t.execVector(args, &remaining)
	if errno != 0 {
		return errno
	}
	if len(argv) == 0 {
		argv = []string{""}
		remaining -= 9
	}
	envp, errno := t.execVector(env, &remaining)
	if errno != 0 {
		return errno
	}
	var script string
	for depth := 0; bytes.HasPrefix(t.Files[node-1].Data, []byte("#!")); depth++ {
		if depth == 0 {
			name, errno := t.pathname(path)
			if errno != 0 {
				return errno
			}
			script = string(name)
		}
		prefix, err := ScriptArgs(t.Files[node-1].Data, script, nil)
		if err != nil {
			return enoexec
		}
		remaining += len(argv[0]) + 9
		for _, arg := range prefix {
			remaining -= len(arg) + 9
		}
		if remaining < 0 {
			return e2big
		}
		node, _, errno = t.Identity().resolve(t.Files, t.CWD.node, prefix[0], true)
		if errno != 0 {
			return errno
		}
		if node == 0 || !t.Files[node-1].canExecute(t.Identity()) {
			return eacces
		}
		if depth == MaxScriptDepth {
			return eloop
		}
		script = prefix[0]
		argv = append(prefix, argv[1:]...)
	}
	if err := t.ReplaceImage(t.Files[node-1].Data, argv, envp); err != nil {
		return enoexec
	}
	if parent := t.processes[t.parent]; parent != nil && parent.vforkChild == t {
		parent.vforkChild = nil
	}
	// 新映像就绪后才能丢弃旧进程状态。关闭管道端点也必须更新引用计数。
	t.clearChildTID = 0
	t.timer = nil
	t.threads = nil
	t.frame = nil
	t.altStack = alternateStack{}
	t.executable = node
	for i, action := range t.actions {
		t.actions[i] = signalAction{}
		if action.handler == 1 { // SIG_IGN 在 execve 后保留
			t.actions[i].handler = 1
		}
	}
	for fd, entry := range t.fds {
		if entry.cloexec {
			t.close(uint32(fd))
		}
	}
	return 0
}

// ScriptArgs 将解释器后的内容作为一个参数，再传入脚本路径和原命令的其余参数。
func ScriptArgs(data []byte, path string, args []string) ([]string, error) {
	if !bytes.HasPrefix(data, []byte("#!")) {
		return nil, fmt.Errorf("missing script header in %q", path)
	}
	line, _, newline := bytes.Cut(data[2:min(len(data), 256)], []byte{'\n'})
	if !newline && len(data) >= 256 {
		return nil, fmt.Errorf("script header too long in %q", path)
	}
	name := strings.Trim(string(line), " \t")
	if name == "" || strings.IndexByte(name, 0) >= 0 {
		return nil, fmt.Errorf("invalid script interpreter in %q", path)
	}
	var argv []string
	if i := strings.IndexAny(name, " \t"); i >= 0 {
		argv = []string{name[:i], strings.TrimLeft(name[i:], " \t")}
	} else {
		argv = []string{name}
	}
	return append(append(argv, path), args...), nil
}

// 两组指针和字符串共用配额，重复指向同一地址也按每次复制计费。
func (t *Task) execVector(addr uint64, remaining *int) ([]string, int64) {
	if addr == 0 {
		return nil, 0
	}
	var result []string
	var ptr [8]byte
	var buf []byte
	for {
		if err := t.Memory.Read(addr, ptr[:]); err != nil {
			return nil, efault
		}
		at := binary.LittleEndian.Uint64(ptr[:])
		if at == 0 {
			return result, 0
		}
		addr += 8
		*remaining -= 8
		buf = buf[:0]
		for {
			if *remaining <= 0 {
				return nil, e2big
			}
			*remaining--
			if err := t.Memory.Read(at, t.buf[:1]); err != nil {
				return nil, efault
			}
			if t.buf[0] == 0 {
				break
			}
			buf = append(buf, t.buf[0])
			at++
		}
		result = append(result, string(buf))
	}
}
