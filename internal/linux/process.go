package linux

import (
	"encoding/binary"
	"fmt"
	"slices"
)

const maxForks = 16

type childExit struct {
	pid    int32
	status uint8
}

// 所有后代共享进程编号和 fork 配额。各父进程独立回收直接子进程。
func (t *Task) fork() (int64, error) {
	if t.RunChild == nil || len(t.threads) > 1 || t.tid != t.pid {
		return enosys, nil
	}
	if t.forks >= maxForks {
		return eagain, nil
	}
	t.forks++
	t.lastID++
	child := &Task{
		actions: t.actions,
		pid:     t.lastID, thread: &thread{tid: t.lastID, blocked: t.blocked}, parent: t.pid, uid: t.uid, gid: t.gid, nofile: t.nofile,
		guestRoot: t.guestRoot, CWD: t.CWD, Stdin: t.Stdin, Stdout: t.Stdout, Stderr: t.Stderr,
	}
	for fd, entry := range t.fds {
		if entry.openFile != nil {
			child.setFD(uint32(fd), entry)
		}
	}
	status, err := t.RunChild(child)
	child.CloseDescriptors()
	if err != nil {
		return 0, fmt.Errorf("guest child %d: %w", child.pid, err)
	}
	t.children = append(t.children, childExit{child.pid, status})
	return int64(child.pid), nil
}

func (t *Task) wait4(pid int32, addr uint64, options uint32, usage uint64) int64 {
	const wnohang = 1
	if options&^wnohang != 0 || usage != 0 || pid < -1 || pid == 0 {
		return enosys
	}
	for i, child := range t.children {
		if pid != -1 && pid != child.pid {
			continue
		}
		t.children = slices.Delete(t.children, i, i+1)
		if addr != 0 {
			var status [4]byte
			binary.LittleEndian.PutUint32(status[:], uint32(child.status)<<8)
			if err := t.Memory.Write(addr, status[:]); err != nil {
				return efault
			}
		}
		return int64(child.pid)
	}
	return echild
}
