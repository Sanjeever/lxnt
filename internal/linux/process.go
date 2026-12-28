package linux

import (
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/Sanjeever/lxnt/internal/cpu"
)

const maxForks = 16
const MaxForkBudget = 112

const cloneVMVfork = 0x100 | 0x4000 // CLONE_VM | CLONE_VFORK

func (t *Task) SetForkBudget(count int32) error {
	if count < 1 || count > MaxForkBudget {
		return fmt.Errorf("fork budget must be between 1 and %d", MaxForkBudget)
	}
	t.forkBudget = count
	return nil
}

// 运行器接管子进程，退出时由 FinishChild 记录状态并释放描述符。
var ErrChildRunning = errors.New("guest child scheduled")

type childExit struct {
	pid     int32         // 直接子进程的来宾 PID
	status  uint8         // 子进程退出后供 wait4 回收的退出码
	running bool          // 子进程仍由调度器持有，退出码尚不可用
	userCPU time.Duration // 退出时冻结的用户时间，包含子进程已回收的后代
}

func (t *Task) exitRecord(status uint8) childExit {
	return childExit{pid: t.pid, status: status, userCPU: t.processCPU + t.reapedCPU}
}

type childWait struct {
	pid  int32          // 等待的子进程，-1 表示任意直接子进程
	addr uint64         // 接收退出状态的来宾地址，0 表示忽略状态
	regs *cpu.Registers // 唤醒时写回 wait4 结果的线程寄存器
}

func (t *Task) prctl(option int32, arg uint64) int64 {
	switch option {
	case 1: // PR_SET_PDEATHSIG
		sig := int32(arg)
		if sig < 0 || sig > 64 {
			return einval
		}
		if sig > 31 {
			return enosys
		}
		t.parentSignal = int(sig)
	case 2: // PR_GET_PDEATHSIG
		var b [4]byte
		binary.LittleEndian.PutUint32(b[:], uint32(t.parentSignal))
		if t.Memory.Write(arg, b[:]) != nil {
			return efault
		}
	default:
		return enosys
	}
	return 0
}

// 只有主线程能 fork。父线程退出时，每个设置了信号的子线程都向其所属进程发送通知。
func (t *Task) notifyChildren() {
	info := signalInfo{pid: t.pid, uid: t.uid}
	for _, child := range t.processes {
		if child.parent != t.pid {
			continue
		}
		if len(child.threads) == 0 {
			if child.parentSignal != 0 {
				child.queueSignal(child.parentSignal, info)
			}
			continue
		}
		for _, th := range child.threads {
			if th.parentSignal != 0 {
				child.queueSignal(th.parentSignal, info)
			}
		}
	}
}

func (t *Task) finishProcess() {
	if t.tid == t.pid || slices.ContainsFunc(t.threads, func(th *thread) bool { return th.tid == t.pid }) {
		t.notifyChildren()
	}
	t.CloseDescriptors()
	delete(t.processes, t.pid)
}

func (t *Task) FinishChild(child *Task, status uint8) {
	if t.vforkChild == child {
		t.vforkChild = nil
	}
	child.finishProcess()
	for i := range t.children {
		if t.children[i].pid == child.pid {
			t.children[i] = child.exitRecord(status)
			if t.actions[sigChild-1].handler > 1 || t.blocksOrWaits(sigChild) {
				t.queueSignal(sigChild, signalInfo{code: 1, pid: child.pid, uid: child.uid, status: int32(status)})
			}
			return
		}
	}
}

// 所有后代共享进程编号和 fork 配额。各父进程独立回收直接子进程。
func (t *Task) fork() (int64, error) {
	return t.startChild(sigChild, 0, 0)
}

func (t *Task) startChild(flags, stack, tidAddr uint64) (int64, error) {
	if t.RunChild == nil || len(t.threads) > 1 || t.tid != t.pid {
		return enosys, nil
	}
	// 允许顺序执行更多工具，同时存活的子进程数仍受原始上限约束。
	if t.forks >= t.forkBudget || len(t.processes) >= maxForks+1 {
		return eagain, nil
	}
	if flags&childSetTID != 0 && (tidAddr == 0 || t.Memory.WritablePrefix(tidAddr, 4) != 4) {
		return efault, nil
	}
	if stack >= 1<<47 {
		return eperm, nil
	}
	t.forks++
	t.lastID++
	child := &Task{
		actions:    t.actions,
		executable: t.executable,
		sid:        t.sid,
		pid:        t.lastID, parent: t.pid, nofile: t.nofile,
		thread:    &thread{tid: t.lastID, blocked: t.blocked, altStack: t.altStack, uid: t.uid, gid: t.gid, groups: t.groups},
		guestRoot: t.guestRoot, CWD: t.CWD, Stdin: t.Stdin, Stdout: t.Stdout, Stderr: t.Stderr,
	}
	if flags&childSetTID != 0 {
		child.setChildTID = tidAddr
	}
	if flags&childClearTID != 0 {
		child.clearChildTID = tidAddr
	}
	for fd, entry := range t.fds {
		if entry.openFile != nil {
			child.setFD(uint32(fd), entry)
		}
	}
	if t.processes == nil {
		t.processes = map[int32]*Task{t.pid: t}
	}
	t.processes[child.pid] = child
	if flags&cloneVMVfork == cloneVMVfork {
		t.vforkChild = child
		child.Memory = t.Memory
		child.InitialStack = stack
	}
	status, err := t.RunChild(child)
	if err == ErrChildRunning {
		t.children = append(t.children, childExit{pid: child.pid, running: true})
		return int64(child.pid), nil
	}
	t.vforkChild = nil
	child.finishProcess()
	if err != nil {
		return 0, fmt.Errorf("guest child %d: %w", child.pid, err)
	}
	t.children = append(t.children, child.exitRecord(status))
	return int64(child.pid), nil
}

func (t *Task) wait4(pid int32, addr uint64, options uint32, usage uint64) int64 {
	const wnohang = 1
	if options&^wnohang != 0 || usage != 0 || pid < -1 || pid == 0 {
		return enosys
	}
	running := false
	for i, child := range t.children {
		if pid != -1 && pid != child.pid {
			continue
		}
		if child.running {
			running = true
			continue
		}
		t.children = slices.Delete(t.children, i, i+1)
		t.reapedCPU += child.userCPU
		if addr != 0 {
			var status [4]byte
			binary.LittleEndian.PutUint32(status[:], uint32(child.status)<<8)
			if err := t.Memory.Write(addr, status[:]); err != nil {
				return efault
			}
		}
		return int64(child.pid)
	}
	if !running {
		return echild
	}
	if options&wnohang != 0 {
		return 0
	}
	return eagain
}
