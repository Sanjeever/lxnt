package linux

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/Sanjeever/lxnt/internal/cpu"
)

const (
	sysRead          = 0
	sysWrite         = 1
	sysOpen          = 2
	sysClose         = 3
	sysStat          = 4
	sysFstat         = 5
	sysLstat         = 6
	sysPoll          = 7
	sysLseek         = 8
	sysMmap          = 9
	sysMprotect      = 10
	sysMunmap        = 11
	sysBrk           = 12
	sysRtSigaction   = 13
	sysRtSigprocmask = 14
	sysRtSigreturn   = 15
	sysIoctl         = 16
	sysPread64       = 17
	sysPwrite64      = 18
	sysReadv         = 19
	sysWritev        = 20
	sysAccess        = 21
	sysPipe          = 22
	sysSelect        = 23
	sysShmget        = 29
	sysShmat         = 30
	sysShmctl        = 31
	sysDup           = 32
	sysDup2          = 33
	sysSetitimer     = 38
	sysGetpid        = 39
	sysSendfile      = 40
	sysSocket        = 41
	sysConnect       = 42
	sysAccept        = 43
	sysSendto        = 44
	sysRecvfrom      = 45
	sysShutdown      = 48
	sysBind          = 49
	sysListen        = 50
	sysGetsockname   = 51
	sysGetpeername   = 52
	sysSocketpair    = 53
	sysSetsockopt    = 54
	sysGetsockopt    = 55
	sysClone         = 56
	sysFork          = 57
	sysVfork         = 58
	sysExecve        = 59
	sysExit          = 60
	sysWait4         = 61
	sysKill          = 62
	sysShmdt         = 67
	sysUname         = 63
	sysFcntl         = 72
	sysFsync         = 74
	sysFdatasync     = 75
	sysFtruncate     = 77
	sysGetcwd        = 79
	sysChdir         = 80
	sysFchdir        = 81
	sysRename        = 82
	sysMkdir         = 83
	sysUnlink        = 87
	sysReadlink      = 89
	sysChmod         = 90
	sysFchmod        = 91
	sysChown         = 92
	sysFchown        = 93
	sysGettimeofday  = 96
	sysGetrlimit     = 97
	sysTimes         = 100
	sysGetuid        = 102
	sysGetgid        = 104
	sysSetuid        = 105
	sysSetgid        = 106
	sysGeteuid       = 107
	sysGetegid       = 108
	sysGetppid       = 110
	sysSetsid        = 112
	sysGetgroups     = 115
	sysSetgroups     = 116
	sysRtSigpending  = 127
	sysRtSigwait     = 128 // rt_sigtimedwait
	sysRtSigsuspend  = 130
	sysSigaltstack   = 131
	sysPrctl         = 157
	sysArchPrctl     = 158
	sysSetrlimit     = 160
	sysGettid        = 186
	sysFutex         = 202
	sysEpollCreate   = 213
	sysTime          = 201
	sysGetdents64    = 217
	sysSetTidAddress = 218
	sysTimerCreate   = 222
	sysTimerSettime  = 223
	sysTimerDelete   = 226
	sysClockGettime  = 228
	sysClockSleep    = 230
	sysExitGroup     = 231
	sysEpollWait     = 232
	sysEpollCtl      = 233
	sysTgkill        = 234
	sysOpenat        = 257
	sysMkdirat       = 258
	sysFchownat      = 260
	sysNewfstatat    = 262
	sysUnlinkat      = 263
	sysFchmodat      = 268
	sysPselect6      = 270
	sysPpoll         = 271
	sysUtimensat     = 280
	sysEpollPwait    = 281
	sysFallocate     = 285
	sysAccept4       = 288
	sysDup3          = 292
	sysSignalfd4     = 289
	sysEpollCreate1  = 291
	sysPipe2         = 293
	sysPwritev       = 296
	sysPrlimit64     = 302
	sysGetrandom     = 318
	sysFchmodat2     = 452

	archSetFS    = 0x1002
	archGetFS    = 0x1003
	eperm        = -1
	enoent       = -2
	enametoolong = -36
	ebadf        = -9
	echild       = -10
	eagain       = -11
	enomem       = -12
	efault       = -14
	einval       = -22
	erange       = -34
	enosys       = -38
)

type Memory interface {
	WritablePrefix(addr uint64, size int) int
	Brk(addr uint64) uint64
	MapAnonymous(addr, length uint64, read, write, fixed bool) (uint64, bool)
	MapExecutableAnonymous(addr, length uint64, read, write, fixed bool) (uint64, bool)
	MapSharedAnonymous(addr, length uint64, read, write, fixed bool) (uint64, bool)
	SharedWord(addr uint64) *byte
	MapSharedFile(node uint16, data []byte, read, write bool) (uint64, bool)
	HasSharedFile(node uint16) bool
	AttachPage(data []byte) (uint64, bool)
	HasPage(data []byte) bool
	DetachPage(addr uint64) bool
	MapFile(addr, length uint64, read, write, execute, fixed bool, data []byte) (uint64, bool)
	Protect(addr, length uint64, read, write bool) bool
	Unmap(addr, length uint64) bool
	Read(addr uint64, dst []byte) error
	Write(addr uint64, src []byte) error
}

type guestRoot struct {
	rootOwner    Owner                    // 根目录所有者，进程降权后保持不变
	Ingress      *Ingress                 // 本次运行授权的回环端口和就绪通知
	Stop         <-chan struct{}          // 整棵进程树共享的宿主取消请求
	lastID       int32                    // 最近分配的来宾 PID 或 TID
	lastPipe     uint64                   // 本次运行分配的匿名管道序号
	processes    map[int32]*Task          // 同一次运行内可接收信号的进程
	forks        int32                    // 所有后代已消耗的 fork 次数
	forkBudget   int32                    // 本次执行的累计 fork 上限
	threadLimit  int                      // 每个来宾进程同时存活的线程数上限，包含主线程
	Files        []File                   // 进程树共享的文件表
	fileRefs     [MaxLargeFiles]uint16    // 各节点尚未关闭的文件描述符数量，整棵进程树共享
	locks        []recordLock             // 进程树内按普通文件节点和来宾 PID 记录的字节范围锁
	FilesChanged bool                     // 有待提交的文件更改
	SyncVolume   func([]File) error       // 提交持久卷当前内容的回调
	VolumeDir    string                   // 持久卷在来宾文件表中的挂载目录
	volumeItems  int                      // 持久卷内文件和目录的总数上限
	ports        map[uint16][]*tcpStream  // 按来宾端口索引的绑定表
	pending      int                      // 等待 accept 的连接总数
	rootCreated  time.Time                // 本次运行的单调时钟原点
	written      int                      // 已占用的可写文件字节配额
	writeLimit   int                      // 来宾进程树共享的普通文件字节上限
	shmSize      int                      // 私有 /dev/shm 的字节上限，零表示未挂载
	shmWritten   int                      // /dev/shm 已占用的整页字节数
	mappedFiles  map[uint16]bool          // 可能仍由共享映射引用的临时文件
	segments     map[int32]*sharedSegment // 来宾进程树私有的 System V 共享段
	lastSegment  int32                    // 最近分配的来宾共享段编号
}

type Task struct {
	*guestRoot                                          // 本进程所属的运行实例
	*thread                                             // 当前调度的来宾线程
	pid          int32                                  // 来宾进程号
	sid          int32                                  // 来宾会话号，尚无 setpgid，每个会话只有同号进程组
	executable   uint16                                 // 当前进程在来宾文件表中的可执行节点
	threads      []*thread                              // 本进程可调度和等待中的线程
	SpawnThread  func(tid int32, stack, tls uint64)     // 为新线程建立 CPU 上下文
	parent       int32                                  // 来宾父进程号
	vforkChild   *Task                                  // 借用本进程地址空间的子进程
	InitialStack uint64                                 // clone 指定的子进程栈指针，零表示沿用父进程栈
	setChildTID  uint64                                 // 新进程首次调度时写入自身 TID 的来宾地址
	children     []childExit                            // 未回收的直接子进程及其状态
	processCPU   time.Duration                          // 本进程所有线程累计的来宾用户时间，包含已退出线程
	reapedCPU    time.Duration                          // wait4 已回收的子进程及其已回收后代的用户时间
	actions      [64]signalAction                       // 进程内共享的信号处理方式
	inbox        *signalQueue                           // 本进程的待处理信号
	alarm        time.Time                              // 单次 ITIMER_REAL 截止时间，fork 不继承
	timer        *threadTimer                           // 当前进程的定向通知计时器
	nextTimer    uint32                                 // 下一个来宾计时器编号
	Signals      <-chan int                             // 服务控制端向来宾 PID 1 提交的信号
	RunChild     func(*Task) (uint8, error)             // 将子进程交给运行器
	ReplaceImage func([]byte, []string, []string) error // 加载 execve 的新程序、参数和环境
	CWD          Directory                              // 来宾工作目录
	fds          [maxFDs]fdEntry                        // 本进程的文件描述符表
	nofile       fileLimits                             // 文件描述符软硬上限
	Memory       Memory                                 // 本进程的受检来宾地址空间
	Stdin        io.Reader                              // 初始标准输入来源
	Stdout       io.Writer                              // 来宾标准输出目标
	Stderr       io.Writer                              // 来宾标准错误目标
	buf          [32 << 10]byte                         // 串行系统调用复用的传输缓冲区
}

// 每次执行都有独立的来宾进程编号空间。
func NewTask(mem Memory, stdout, stderr io.Writer) *Task {
	return NewTaskAs(mem, stdout, stderr, DefaultUser())
}

func DefaultUser() Owner { return Owner{UID: 1000, GID: 1000} }

func (t *Task) Identity() Owner { return Owner{UID: t.uid, GID: t.gid, groups: t.groups} }

func NewTaskAs(mem Memory, stdout, stderr io.Writer, user Owner) *Task {
	return &Task{pid: 1, sid: 1, thread: &thread{tid: 1, uid: user.UID, gid: user.GID, groups: user.groups}, guestRoot: &guestRoot{lastID: 1, forkBudget: maxForks, threadLimit: 16, writeLimit: MaxWritten, volumeItems: DefaultVolumeEntries, rootCreated: time.Now(), rootOwner: user}, Memory: mem,
		nofile: fileLimits{maxFDs, maxFDs}, Stdout: stdout, Stderr: stderr, fds: [maxFDs]fdEntry{
			{openFile: &openFile{kind: stdinFD}},
			{openFile: &openFile{kind: stdoutFD, flags: 1}},
			{openFile: &openFile{kind: stderrFD, flags: 1}},
		}}
}

func (t *Task) Handle(r *cpu.Registers) (status uint8, exited bool, err error) {
	c := decode(r)
	switch c.number {
	case sysRecvfrom:
		switch t.descriptor(uint32(c.args[0])) {
		case udp6FD:
			complete(r, enosys)
			return 0, false, nil
		case closedFD:
			complete(r, ebadf)
			return 0, false, nil
		case socketFD:
		default:
			complete(r, enotsock)
			return 0, false, nil
		}
		flags := uint32(c.args[3])
		s := t.fds[uint32(c.args[0])].stream
		if c.args[4] != 0 || flags != 0 && (flags != msgDontWait || s.unix == nil) {
			complete(r, enosys)
			break
		}
		// 单次非阻塞读取不改变共享文件状态。已有数据、复位和 EOF 仍由 read 处理。
		if p := s.rx; flags == msgDontWait && c.args[2] != 0 && p != nil && p.data.Len() == 0 && p.writers != 0 {
			complete(r, eagain)
			break
		}
		fallthrough
	case sysRead:
		fd := uint32(c.args[0])
		// 单线程进程等待期间不能替换自身的读端。管道和 Unix 流就绪时再校验来宾缓冲区。
		if c.args[2] != 0 && !t.Threaded() && len(t.processes) > 1 {
			var p *pipe
			switch t.descriptor(fd) {
			case pipeReadFD:
				p = t.fds[fd].pipe
			case socketFD:
				if s := t.fds[fd].stream; s.connectedUnix() {
					p = s.rx
				}
			}
			if p != nil && t.fds[fd].flags&nonblockFlag == 0 && p.data.Len() == 0 && p.writers != 0 {
				t.trackWait()
				t.pipeRead = &pipeReadWait{p, c.args[1], c.args[2], r}
				break
			}
		}
		result, err := t.read(fd, c.args[1], c.args[2])
		if err != nil {
			return 0, false, err
		}
		complete(r, result)
	case sysPread64:
		result, err := t.pread(uint32(c.args[0]), c.args[1], c.args[2], c.args[3])
		if err != nil {
			return 0, false, err
		}
		complete(r, result)
	case sysPwrite64:
		complete(r, t.pwrite(uint32(c.args[0]), c.args[1], c.args[2], c.args[3]))
	case sysPwritev:
		complete(r, t.pwritev(uint32(c.args[0]), c.args[1], c.args[2], c.args[3]))
	case sysReadv:
		result, err := t.readv(uint32(c.args[0]), c.args[1], c.args[2])
		if err != nil {
			return 0, false, err
		}
		complete(r, result)
	case sysSendfile:
		result, err := t.sendfile(uint32(c.args[0]), uint32(c.args[1]), c.args[2], c.args[3])
		if err != nil {
			return 0, false, err
		}
		complete(r, result)
	case sysSocketpair:
		complete(r, t.socketpair(uint32(c.args[0]), uint32(c.args[1]), uint32(c.args[2]), c.args[3]))
	case sysSocket:
		complete(r, t.socket(uint32(c.args[0]), uint32(c.args[1]), uint32(c.args[2])))
	case sysBind, sysListen, sysConnect, sysAccept, sysAccept4, sysShutdown, sysGetsockname, sysGetpeername, sysSetsockopt, sysGetsockopt:
		result, err := t.handleSocket(c)
		if err != nil {
			return 0, false, err
		}
		// 等待由监听端的 O_NONBLOCK 决定，accept4 的标志只作用于新连接。
		if (c.number == sysAccept || c.number == sysAccept4) && result == eagain && t.fds[uint32(c.args[0])].flags&sockNonblock == 0 {
			if !t.Threaded() {
				t.trackWait()
				t.acceptWait = r
				break
			}
			result = enosys
		}
		complete(r, result)
	case sysExit, sysExitGroup:
		if c.number == sysExit && len(t.threads) > 1 {
			return 0, false, t.exitThread()
		}
		return uint8(c.args[0]), true, nil
	case sysClone:
		flags := c.args[0]
		if flags == cloneVMVfork|sigChild || flags&^(childSetTID|childClearTID) == sigChild && c.args[1] == 0 {
			pid, err := t.startChild(flags, c.args[1], c.args[3])
			if err != nil {
				return 0, false, err
			}
			complete(r, pid)
		} else {
			complete(r, t.clone(c.args))
		}
	case sysFutex:
		complete(r, t.futex(c.args))
		if t.waiting {
			t.waitRegs = r
		}
	case sysFork, sysVfork:
		flags := uint64(sigChild)
		if c.number == sysVfork {
			flags |= cloneVMVfork
		}
		pid, err := t.startChild(flags, 0, 0)
		if err != nil {
			return 0, false, err
		}
		complete(r, pid)
	case sysWait4:
		pid, addr := int32(c.args[0]), c.args[1]
		if n := t.wait4(pid, addr, uint32(c.args[2]), c.args[3]); n != eagain {
			complete(r, n)
		} else {
			t.childWait = &childWait{pid, addr, r}
			t.trackWait()
		}
	case sysExecve:
		if errno := t.execve(c.args[0], c.args[1], c.args[2]); errno != 0 {
			complete(r, errno)
		}
	case sysGetpid:
		complete(r, int64(t.pid))
	case sysKill:
		complete(r, t.kill(int32(c.args[0]), int32(c.args[1])))
	case sysTgkill:
		complete(r, t.tgkill(int32(c.args[0]), int32(c.args[1]), int32(c.args[2])))
	case sysGettid:
		complete(r, int64(t.tid))
	case sysGetppid:
		complete(r, int64(t.parent))
	case sysPrctl:
		complete(r, t.prctl(int32(c.args[0]), c.args[1]))
	case sysSetsid:
		if t.sid == t.pid {
			complete(r, eperm)
			break
		}
		t.sid = t.pid
		complete(r, int64(t.sid))
	case sysUname:
		complete(r, t.uname(c.args[0]))
	case sysGetrandom:
		result, err := t.getrandom(c.args[0], c.args[1], uint32(c.args[2]))
		if err != nil {
			return 0, false, err
		}
		complete(r, result)
	case sysGetuid, sysGeteuid:
		complete(r, int64(t.uid))
	case sysGetgid, sysGetegid:
		complete(r, int64(t.gid))
	case sysGetgroups:
		complete(r, t.getgroups(int32(c.args[0]), c.args[1]))
	case sysSetgroups:
		complete(r, t.setgroups(int32(c.args[0]), c.args[1]))
	case sysSetuid:
		complete(r, t.setID(&t.uid, uint32(c.args[0])))
	case sysSetgid:
		complete(r, t.setID(&t.gid, uint32(c.args[0])))
	case sysSetTidAddress:
		t.clearChildTID = c.args[0]
		complete(r, int64(t.tid))
	case sysArchPrctl:
		complete(r, t.archPrctl(r, uint32(c.args[0]), c.args[1]))
	case sysRtSigreturn:
		return 0, false, t.sigreturn(r)
	case sysSigaltstack:
		complete(r, t.sigaltstack(c.args[0], c.args[1], r[cpu.RSP]))
	case sysRtSigsuspend:
		var mask [8]byte
		if c.args[1] != 8 {
			complete(r, einval)
		} else if t.Memory.Read(c.args[0], mask[:]) != nil {
			complete(r, efault)
		} else {
			t.savedMask, t.suspended = t.blocked, true
			t.blocked = binary.LittleEndian.Uint64(mask[:]) &^ unblockable
			t.trackWait()
		}
	case sysRtSigpending:
		complete(r, t.sigpending(c.args[0], c.args[1]))
	case sysRtSigwait:
		t.sigtimedwait(r, c.args)
	case sysSignalfd4:
		complete(r, t.signalfd(int32(c.args[0]), c.args[1], c.args[2], uint32(c.args[3])))
	case sysRtSigaction:
		complete(r, t.sigaction(int32(c.args[0]), c.args[1], c.args[2], c.args[3]))
	case sysRtSigprocmask:
		complete(r, t.sigprocmask(uint32(c.args[0]), c.args[1], c.args[2], c.args[3]))
	case sysStat:
		complete(r, t.stat(c.args[0], c.args[1]))
	case sysAccess:
		complete(r, t.access(c.args[0], uint32(c.args[1])))
	case sysNewfstatat:
		const atNoAutomount = 0x800 // 来宾目录树没有自动挂载点。
		if c.args[3]&^(atSymlinkNoFollow|atNoAutomount) != 0 {
			complete(r, enosys)
		} else {
			complete(r, t.statAt(int32(c.args[0]), c.args[1], c.args[2], c.args[3]&atSymlinkNoFollow == 0))
		}
	case sysLstat:
		complete(r, t.statAt(atFDCWD, c.args[0], c.args[1], false))
	case sysFstat:
		fd := uint32(c.args[0])
		switch t.descriptor(fd) {
		case rootFD, fileFD:
			complete(r, t.statNode(t.fds[fd].node, c.args[1]))
		case stdinFD, stdoutFD, stderrFD, pipeReadFD, pipeWriteFD:
			complete(r, t.statPipe(t.fds[fd].openFile, c.args[1]))
		case closedFD:
			complete(r, ebadf)
		default:
			complete(r, enosys)
		}
	case sysUtimensat:
		complete(r, t.utimensat(int32(c.args[0]), c.args[1], c.args[2], uint32(c.args[3])))
	case sysTime:
		complete(r, t.wallTime(c.args[0], false))
	case sysTimes:
		complete(r, t.times(c.args[0]))
	case sysSetitimer:
		complete(r, t.setitimer(int32(c.args[0]), c.args[1], c.args[2]))
	case sysTimerCreate:
		complete(r, t.timerCreate(int32(c.args[0]), c.args[1], c.args[2]))
	case sysTimerSettime:
		complete(r, t.timerSettime(uint32(c.args[0]), uint32(c.args[1]), c.args[2], c.args[3]))
	case sysTimerDelete:
		if t.timer == nil || t.timer.id != uint32(c.args[0]) {
			complete(r, einval)
		} else {
			t.timer = nil
			complete(r, 0)
		}
	case sysGettimeofday:
		if c.args[1] != 0 {
			complete(r, enosys)
		} else {
			complete(r, t.wallTime(c.args[0], true))
		}
	case sysClockGettime:
		complete(r, t.clockGettime(int32(c.args[0]), c.args[1]))
	case sysClockSleep:
		t.clockNanosleep(r, c.args)
	case sysGetrlimit, sysSetrlimit:
		if c.args[1] == 0 {
			complete(r, efault)
		} else if c.number == sysGetrlimit {
			complete(r, t.prlimit(0, uint32(c.args[0]), 0, c.args[1]))
		} else {
			complete(r, t.prlimit(0, uint32(c.args[0]), c.args[1], 0))
		}
	case sysPrlimit64:
		complete(r, t.prlimit(int32(c.args[0]), uint32(c.args[1]), c.args[2], c.args[3]))
	case sysGetdents64:
		complete(r, t.getdents64(uint32(c.args[0]), c.args[1], uint32(c.args[2])))
	case sysGetcwd:
		complete(r, t.getcwd(c.args[0], c.args[1]))
	case sysChdir:
		complete(r, t.chdir(c.args[0]))
	case sysFchdir:
		complete(r, t.fchdir(uint32(c.args[0])))
	case sysMkdir:
		complete(r, t.mkdir(c.args[0], uint32(c.args[1])))
	case sysMkdirat:
		complete(r, t.mkdirAt(int32(c.args[0]), c.args[1], uint32(c.args[2])))
	case sysUnlink:
		complete(r, t.unlink(c.args[0]))
	case sysUnlinkat:
		complete(r, t.unlinkAt(int32(c.args[0]), c.args[1], uint32(c.args[2])))
	case sysReadlink:
		complete(r, t.readlink(c.args[0], c.args[1], int32(c.args[2])))
	case sysChown:
		complete(r, t.chown(c.args[0], uint32(c.args[1]), uint32(c.args[2])))
	case sysChmod:
		complete(r, t.chmod(c.args[0], uint32(c.args[1])))
	case sysFchmod, sysFchown:
		node, errno := t.metadataFD(int32(c.args[0]))
		if errno != 0 {
			complete(r, errno)
		} else if c.number == sysFchmod {
			complete(r, t.chmodNode(node, uint32(c.args[1])))
		} else {
			complete(r, t.chownNode(node, uint32(c.args[1]), uint32(c.args[2])))
		}
	case sysFchownat, sysFchmodat, sysFchmodat2:
		var flags uint32
		if c.number == sysFchownat {
			flags = uint32(c.args[4])
		} else if c.number == sysFchmodat2 {
			flags = uint32(c.args[3])
		}
		node, errno := t.metadataAt(int32(c.args[0]), c.args[1], flags)
		if errno != 0 {
			complete(r, errno)
		} else if c.number == sysFchownat {
			complete(r, t.chownNode(node, uint32(c.args[2]), uint32(c.args[3])))
		} else if node != 0 && t.Files[node-1].Link != "" {
			complete(r, -95) // EOPNOTSUPP
		} else {
			complete(r, t.chmodNode(node, uint32(c.args[2])))
		}
	case sysRename:
		complete(r, t.rename(c.args[0], c.args[1]))
	case sysSelect, sysPselect6:
		t.selectFDs(r, c)
	case sysPpoll:
		t.ppoll(r, c.args)
	case sysPoll:
		addr, count, timeout := c.args[0], uint32(c.args[1]), int32(c.args[2])
		n := t.poll(addr, count, 0)
		if n == 0 && timeout != 0 && timeout <= 30000 && t.Ingress != nil {
			t.parkEvents(&eventWait{poll: true, addr: addr, count: int32(count), regs: r}, timeout)
		} else {
			if n == 0 && timeout != 0 {
				n = enosys
			}
			complete(r, n)
		}
	case sysEpollCreate:
		if int32(c.args[0]) <= 0 {
			complete(r, einval)
		} else {
			complete(r, t.epollCreate(0))
		}
	case sysEpollCreate1:
		complete(r, t.epollCreate(uint32(c.args[0])))
	case sysEpollCtl:
		complete(r, t.epollCtl(uint32(c.args[0]), uint32(c.args[1]), uint32(c.args[2]), c.args[3]))
	case sysEpollWait, sysEpollPwait:
		if c.number == sysEpollPwait && c.args[4] != 0 {
			complete(r, enosys)
		} else {
			t.waitEvents(r, c.args)
		}
	case sysPipe:
		complete(r, t.pipe(c.args[0]))
	case sysPipe2:
		complete(r, t.pipe2(c.args[0], uint32(c.args[1])))
	case sysShmget:
		complete(r, t.shmget(int32(c.args[0]), c.args[1], uint32(c.args[2])))
	case sysShmat:
		complete(r, t.shmat(int32(c.args[0]), c.args[1], uint32(c.args[2])))
	case sysShmctl:
		complete(r, t.shmctl(int32(c.args[0]), uint32(c.args[1])))
	case sysShmdt:
		if t.Memory.DetachPage(c.args[0]) {
			complete(r, 0)
		} else {
			complete(r, einval)
		}
	case sysDup:
		fd := uint32(c.args[0])
		if t.descriptor(fd) == closedFD {
			complete(r, ebadf)
		} else {
			complete(r, t.install(0, t.fds[fd].openFile, false))
		}
	case sysDup2:
		complete(r, t.dup2(uint32(c.args[0]), uint32(c.args[1])))
	case sysDup3:
		complete(r, t.dup3(uint32(c.args[0]), uint32(c.args[1]), uint32(c.args[2])))
	case sysFcntl:
		complete(r, t.fcntl(uint32(c.args[0]), uint32(c.args[1]), c.args[2]))
	case sysFsync, sysFdatasync:
		complete(r, t.syncFile(uint32(c.args[0])))
	case sysFtruncate:
		complete(r, t.ftruncate(uint32(c.args[0]), int64(c.args[1])))
	case sysFallocate:
		complete(r, t.fallocate(uint32(c.args[0]), uint32(c.args[1]), int64(c.args[2]), int64(c.args[3])))
	case sysIoctl:
		complete(r, t.ioctl(uint32(c.args[0]), uint32(c.args[1]), c.args[2]))
	case sysOpen:
		complete(r, t.open(c.args[0], uint32(c.args[1]), uint32(c.args[2])))
	case sysOpenat:
		complete(r, t.openAt(int32(c.args[0]), c.args[1], uint32(c.args[2]), uint32(c.args[3])))
	case sysClose:
		complete(r, t.close(uint32(c.args[0])))
	case sysLseek:
		complete(r, t.seek(uint32(c.args[0]), int64(c.args[1]), uint32(c.args[2])))
	case sysBrk:
		complete(r, int64(t.Memory.Brk(c.args[0])))
	case sysMmap:
		complete(r, t.mmap(c.args))
	case sysMprotect:
		complete(r, t.mprotect(c.args[0], c.args[1], c.args[2]))
	case sysMunmap:
		if t.Memory.Unmap(c.args[0], c.args[1]) {
			complete(r, 0)
		} else {
			complete(r, einval)
		}
	case sysSendto:
		fd := uint32(c.args[0])
		switch t.descriptor(fd) {
		case udp6FD:
			complete(r, enosys)
		case closedFD:
			complete(r, ebadf)
		case socketFD:
			result, err := t.sendto(fd, c.args)
			if err != nil {
				return 0, false, err
			}
			complete(r, result)
		default:
			complete(r, enotsock)
		}
	case sysWrite, sysWritev:
		write := t.write
		if c.number == sysWritev {
			write = t.writev
		}
		result, err := write(uint32(c.args[0]), c.args[1], c.args[2])
		if err != nil {
			return 0, false, err
		}
		if t.pipeWrite != nil {
			t.pipeWrite.regs = r
			t.trackWait()
			break
		}
		complete(r, result)
	default:
		complete(r, enosys)
	}
	return 0, false, nil
}

// 真实、有效和保存的身份相同。来宾放弃 UID 0 后无法恢复。
func (t *Task) setID(current *uint32, requested uint32) int64 {
	if requested == ^uint32(0) {
		return einval
	}
	if requested == *current {
		return 0
	}
	if t.uid != 0 {
		return eperm
	}
	*current = requested
	t.parentSignal = 0
	return 0
}

func (t *Task) getrandom(addr, count uint64, flags uint32) (int64, error) {
	const (
		nonblock = 1
		random   = 2
		insecure = 4
	)
	if flags&^(nonblock|random|insecure) != 0 || flags&(random|insecure) == random|insecure {
		return einval, nil
	}
	if flags&(random|insecure) != 0 {
		return enosys, nil
	}
	return t.randomBytes(addr, count)
}

func (t *Task) randomBytes(addr, count uint64) (int64, error) {
	if count == 0 {
		return 0, nil
	}
	n := t.Memory.WritablePrefix(addr, int(min(count, uint64(len(t.buf)))))
	if n == 0 {
		return efault, nil
	}
	if _, err := rand.Read(t.buf[:n]); err != nil {
		return 0, fmt.Errorf("guest random bytes: %w", err)
	}
	if err := t.Memory.Write(addr, t.buf[:n]); err != nil {
		return 0, err
	}
	return int64(n), nil
}

func (t *Task) mmap(args [6]uint64) int64 {
	const (
		shared    = 0x01
		private   = 0x02
		fixed     = 0x10
		anonymous = 0x20
		denyWrite = 0x800   // 现代 Linux 忽略动态加载器传入的 MAP_DENYWRITE。
		stack     = 0x20000 // MAP_STACK 在 Linux 上不改变匿名映射的权限或大小。
	)
	addr, size, prot, flags := args[0], args[1], args[2], args[3]
	if size == 0 || args[5]%4096 != 0 || flags&fixed != 0 && addr%4096 != 0 {
		return einval
	}
	if flags&anonymous == 0 {
		fd := uint32(args[4])
		switch t.descriptor(fd) {
		case closedFD:
			return ebadf
		case fileFD:
		default:
			return enodev
		}
		entry := t.fds[fd]
		f := &t.Files[entry.node-1]
		if f.rdev != 0 {
			return enodev
		}
		if entry.flags&3 == 1 {
			return eacces
		}
		if prot&4 != 0 && !f.canExecute(t.Identity()) {
			text, offset := f.Text, args[5]
			if text == nil || prot&2 != 0 || offset < text.Start || offset >= text.End || size > text.End-offset {
				return eacces
			}
		}
		if f.shm && flags == shared && prot&^3 == 0 {
			if entry.flags&3 != 2 {
				if prot&2 != 0 {
					return eacces
				}
				return enosys
			}
			return t.mapSharedFile(entry.node, args[5], size, prot)
		}
		if flags&^(fixed|denyWrite) != private || prot&^7 != 0 || f.Created || f.Source != nil {
			return enosys
		}
		data := f.Data[min(args[5], uint64(len(f.Data))):]
		base, ok := t.Memory.MapFile(addr, size, prot&3 != 0, prot&2 != 0, prot&4 != 0, flags&fixed != 0, data)
		if !ok {
			return enomem
		}
		return int64(base)
	}
	if prot&^7 != 0 || prot&4 != 0 && flags&^fixed != private|anonymous {
		return einval
	}
	mapPages := t.Memory.MapAnonymous
	switch flags &^ (fixed | stack) {
	case shared | anonymous:
		mapPages = t.Memory.MapSharedAnonymous
	case private | anonymous:
		if prot&4 != 0 {
			mapPages = t.Memory.MapExecutableAnonymous
		}
	default:
		return einval
	}
	// x86-64 用户态可读写权限包含读取能力。
	base, ok := mapPages(addr, size, prot&3 != 0, prot&2 != 0, flags&fixed != 0)
	if !ok {
		return enomem
	}
	return int64(base)
}

func (t *Task) mprotect(addr, size, prot uint64) int64 {
	if addr%4096 != 0 {
		return einval
	}
	if size == 0 {
		return 0
	}
	if prot&^7 != 0 {
		return einval
	}
	if prot&4 != 0 {
		return enosys
	}
	if !t.Memory.Protect(addr, size, prot != 0, prot&2 != 0) {
		return enomem
	}
	return 0
}

func (t *Task) archPrctl(r *cpu.Registers, op uint32, addr uint64) int64 {
	switch op {
	case archSetFS:
		if addr >= 1<<47-4096 {
			return eperm
		}
		r[cpu.FSBase] = addr
	case archGetFS:
		var b [8]byte
		binary.LittleEndian.PutUint64(b[:], r[cpu.FSBase])
		if err := t.Memory.Write(addr, b[:]); err != nil {
			return efault
		}
	default:
		return einval
	}
	return 0
}

func (t *Task) sendfile(out, in uint32, offset, count uint64) (int64, error) {
	var dst io.Writer
	switch t.descriptor(out) {
	case socketFD:
		dst = t.fds[out].stream.host
		if dst == nil {
			return enosys, nil
		}
	case stdoutFD:
		dst = t.Stdout
	case stderrFD:
		dst = t.Stderr
	default:
		return ebadf, nil
	}
	switch t.descriptor(in) {
	case stdinFD:
		if t.Stdin == nil {
			return ebadf, nil
		}
		return einval, nil
	case fileFD:
	default:
		return ebadf, nil
	}
	entry := &t.fds[in]
	if entry.flags&3 == 1 {
		return ebadf, nil
	}
	if t.Files[entry.node-1].rdev == urandomDevice {
		return enosys, nil
	}
	pos := entry.cursor
	var raw [8]byte
	if offset != 0 {
		if t.Memory.Read(offset, raw[:]) != nil || t.Memory.WritablePrefix(offset, len(raw)) != len(raw) {
			return efault, nil
		}
		pos = binary.LittleEndian.Uint64(raw[:])
		if int64(pos) < 0 {
			return einval, nil
		}
	}
	b, err := t.Files[entry.node-1].readAt(pos, count, t.buf[:])
	if err != nil || len(b) == 0 {
		return 0, err
	}
	written, err := dst.Write(b)
	if written == 0 && err != nil {
		return 0, fmt.Errorf("sendfile to guest fd %d: %w", out, err)
	}
	if offset == 0 {
		entry.cursor += uint64(written)
	} else {
		binary.LittleEndian.PutUint64(raw[:], pos+uint64(written))
		if t.Memory.Write(offset, raw[:]) != nil {
			return efault, nil
		}
	}
	return int64(written), nil
}

func (t *Task) read(fd uint32, addr, count uint64) (int64, error) {
	kind := t.descriptor(fd)
	if kind == udp6FD {
		return enosys, nil
	}
	if kind == signalFD {
		return t.readSignals(t.fds[fd].openFile, addr, count), nil
	}
	if kind == socketFD {
		f := t.fds[fd]
		if f.stream.host != nil {
			return t.readHost(f.openFile, addr, count)
		}
		if f.stream.rx == nil {
			return enotconn, nil
		}
		p := f.stream.rx
		if count != 0 && p.data.Len() == 0 && p.writers != 0 && f.flags&sockNonblock != 0 {
			return eagain, nil
		}
		n, err := t.readPipe(p, addr, count)
		if n > 0 && p.data.Len() == 0 {
			f.drained(in)
		}
		return n, err
	}
	if kind == pipeReadFD {
		entry := t.fds[fd]
		if count != 0 && entry.flags&nonblockFlag != 0 && entry.pipe.data.Len() == 0 && entry.pipe.writers != 0 {
			return eagain, nil
		}
		return t.readPipe(entry.pipe, addr, count)
	}
	if kind == fileFD {
		entry := &t.fds[fd]
		n, err := t.pread(fd, addr, count, entry.cursor)
		if n > 0 && t.Files[entry.node-1].rdev == 0 {
			entry.cursor += uint64(n)
		}
		return n, err
	}
	if kind == rootFD {
		return eisdir, nil
	}
	if kind != stdinFD || t.Stdin == nil {
		return ebadf, nil
	}
	input := t.fds[fd].openFile
	if count == 0 || input.readErr == io.EOF {
		return 0, nil
	}
	if input.readErr != nil {
		return 0, fmt.Errorf("read guest stdin: %w", input.readErr)
	}
	size := t.Memory.WritablePrefix(addr, int(min(count, uint64(len(t.buf)))))
	if size == 0 {
		return efault, nil
	}
	n, err := t.Stdin.Read(t.buf[:size])
	input.readErr = err
	if n == 0 && err != nil && err != io.EOF {
		return 0, fmt.Errorf("read guest stdin: %w", err)
	}
	if err := t.Memory.Write(addr, t.buf[:n]); err != nil {
		return 0, err
	}
	return int64(n), nil
}

func (t *Task) write(fd uint32, addr, count uint64) (int64, error) {
	return t.writeBuffers(fd, []buffer{{addr, count}})
}

type buffer struct{ addr, size uint64 }

func (t *Task) readv(fd uint32, addr, count uint64) (int64, error) {
	var stream *tcpStream
	switch t.descriptor(fd) {
	case socketFD:
		stream = t.fds[fd].stream
	case fileFD:
		if t.fds[fd].flags&3 == 1 {
			return ebadf, nil
		}
	case closedFD, stdoutFD, stderrFD, pipeWriteFD:
		return ebadf, nil
	case rootFD:
		return eisdir, nil
	default:
		return enosys, nil
	}
	vectors, errno := t.iovecs(addr, count)
	if errno != 0 {
		return errno, nil
	}
	var done int64
	for _, v := range vectors {
		if v.size == 0 {
			continue
		}
		if done != 0 && stream != nil && stream.events(in)&in == 0 {
			break
		}
		n, err := t.read(fd, v.addr, v.size)
		if err != nil {
			return 0, err
		}
		if n < 0 {
			if done == 0 {
				return n, nil
			}
			break
		}
		done += n
		if uint64(n) < v.size {
			break
		}
	}
	return done, nil
}

func (t *Task) writev(fd uint32, addr, count uint64) (int64, error) {
	switch t.descriptor(fd) {
	case fileFD:
		if t.fds[fd].flags&3 == 0 {
			return ebadf, nil
		}
	case stdoutFD, stderrFD, pipeWriteFD, socketFD:
	default:
		return ebadf, nil
	}
	vectors, errno := t.iovecs(addr, count)
	if errno != 0 || len(vectors) == 0 {
		return errno, nil
	}
	return t.writeBuffers(fd, vectors)
}

// 在传输前复制向量表，来宾目标缓冲区可以覆盖表本身。
func (t *Task) iovecs(addr, count uint64) ([]buffer, int64) {
	if count > 1024 {
		return nil, einval
	}
	if count == 0 {
		return nil, 0
	}
	raw := t.buf[:count*16]
	if err := t.Memory.Read(addr, raw); err != nil {
		return nil, efault
	}
	vectors := make([]buffer, count)
	var total uint64
	for i := range vectors {
		v := raw[i*16:]
		size := binary.LittleEndian.Uint64(v[8:])
		if size > 1<<63-1-total {
			return nil, einval
		}
		total += size
		vectors[i] = buffer{binary.LittleEndian.Uint64(v), size}
	}
	return vectors, 0
}

func (t *Task) writeBuffers(fd uint32, vectors []buffer) (int64, error) {
	var dst io.Writer
	switch t.descriptor(fd) {
	case udp6FD:
		return enosys, nil
	case socketFD:
		if conn := t.fds[fd].stream.host; conn != nil {
			dst = conn
		} else {
			return t.writeStream(t.fds[fd].openFile, vectors, false)
		}
	case fileFD:
		entry := t.fds[fd]
		if t.Files[entry.node-1].rdev != nullDevice {
			return t.writeFile(entry.openFile, vectors), nil
		}
		if entry.flags&3 == 0 {
			return ebadf, nil
		}
		dst = io.Discard
	case pipeWriteFD:
		return t.writePipe(t.fds[fd].openFile, vectors)
	case stdoutFD:
		dst = t.Stdout
	case stderrFD:
		dst = t.Stderr
	default:
		return ebadf, nil
	}
	// 聚合相邻向量，保留短写和后续来宾访问故障前已写出的字节数。
	var done int64
	used := 0
	for _, v := range vectors {
		for v.size > 0 {
			n := int(min(uint64(len(t.buf)-used), v.size))
			if err := t.Memory.Read(v.addr, t.buf[used:used+n]); err != nil {
				if done == 0 && used == 0 {
					return efault, nil
				}
				return t.flush(fd, dst, used, done)
			}
			used += n
			v.addr += uint64(n)
			v.size -= uint64(n)
			if used == len(t.buf) {
				total, err := t.flush(fd, dst, used, done)
				if err != nil || total != done+int64(used) {
					return total, err
				}
				done = total
				used = 0
			}
		}
	}
	return t.flush(fd, dst, used, done)
}

var ErrLogLimit = errors.New("service log limit reached")

func (t *Task) flush(fd uint32, dst io.Writer, used int, done int64) (int64, error) {
	if used == 0 {
		return done, nil
	}
	n, err := dst.Write(t.buf[:used])
	if err != nil && (done == 0 && n == 0 || errors.Is(err, ErrLogLimit)) {
		return 0, fmt.Errorf("write guest fd %d: %w", fd, err)
	}
	return done + int64(n), nil
}
