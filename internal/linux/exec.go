package linux

import "encoding/binary"

const (
	e2big       = -7
	enoexec     = -8
	maxExecArgs = 128 << 10
)

func (t *Task) execve(path, args, env uint64) int64 {
	if t.ReplaceImage == nil || len(t.threads) > 1 || t.tid != t.pid {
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
	}
	envp, errno := t.execVector(env, &remaining)
	if errno != 0 {
		return errno
	}
	if err := t.ReplaceImage(t.Files[node-1].Data, argv, envp); err != nil {
		return enoexec
	}
	// 新映像就绪后才能丢弃旧进程状态。关闭管道端点也必须更新引用计数。
	t.clearChildTID = 0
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
