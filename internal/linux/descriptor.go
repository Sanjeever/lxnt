package linux

import (
	"encoding/binary"
	"slices"
	"strings"
)

type descriptor uint8

type File struct {
	Name          string       // 相对来宾根目录的名称，解除链接后为空
	Link          string       // 符号链接的来宾目标路径
	HardLink      *HardLink    // 同一 inode 的硬链接共享元数据
	Directory     bool         // 节点是否为目录
	Owner         *Owner       // 显式所有者，未指定时使用运行实例的默认身份
	Times         *FileTimes   // 显式设置的来宾时间戳，未设置时沿用运行实例的起始时间
	Data          []byte       // 镜像快照或来宾文件内容
	contentID     *fileContent // 卷同步用的整文件和局部内容标识
	Source        ReadOnlyFile // 只读绑定挂载的实时数据源
	Executable    bool         // 文件可作为执行候选，仍需检查当前身份权限
	Text          *TextRange   // 只允许映射代码段的已验证共享库，不授予 execve 权限
	Created       bool         // 来宾创建或持久卷恢复的文件系统节点
	RootSearch    bool         // 管道启动者允许来宾 UID 0 列出并搜索该镜像目录
	volumeRoot    bool         // 按镜像身份挂载的可写卷根目录
	socket        *unixSocket  // 来宾路径绑定，最后一个描述符关闭后仍保留节点
	Mode          uint32       // 来宾权限和特殊模式位
	rdev          uint16       // 来宾字符设备号，零表示非设备
	shm           bool         // 临时共享内存挂载内的节点，解除链接后仍按该挂载计费
	pipeDirectory bool         // /dev/fd 下的虚拟管道入口
}

const ContentPartSize = 64 << 10

type fileContent struct {
	whole *byte   // 任意成功写入使整文件标识失效
	parts []*byte // 局部覆盖只清除相交的分片标识
}

// ContentID 仅供运行期间由来宾独占修改的文件使用。共享映射可能绕过写入路径。
func (f *File) ContentID() *byte {
	if f.shm {
		return nil
	}
	if f.contentID == nil {
		f.contentID = new(fileContent)
	}
	if f.contentID.whole == nil {
		f.contentID.whole = new(byte)
	}
	return f.contentID.whole
}

// ContentPartID 标识固定位置的分片。同期被改写的分片可以共享整文件标识。
func (f *File) ContentPartID(i int) *byte {
	id := f.ContentID()
	if id == nil {
		return nil
	}
	if f.contentID.parts == nil {
		f.contentID.parts = make([]*byte, (len(f.Data)+ContentPartSize-1)/ContentPartSize)
	}
	if f.contentID.parts[i] == nil {
		f.contentID.parts[i] = id
	}
	return f.contentID.parts[i]
}

func (f *File) invalidateWrite(at, n int) {
	if f.contentID == nil {
		return
	}
	f.contentID.whole = nil
	if ids := f.contentID.parts; ids != nil {
		clear(ids[at/ContentPartSize : (at+n-1)/ContentPartSize+1])
	}
}

type TextRange struct {
	Start uint64 // 可执行段首个文件页的偏移
	End   uint64 // 可执行段末页之后的偏移
}

type Owner struct {
	UID    uint32    // 来宾用户编号
	GID    uint32    // 来宾组编号
	groups *[]uint32 // 进行来宾权限检查时的附加组，文件属主不携带
}

// 只读镜像的多个目录项共享同一个来宾 inode。
type HardLink struct {
	Inode, Count uint64
}

type fdEntry struct {
	*openFile
	cloexec bool
}

// 复制描述符时共享打开文件的偏移和状态，FD_CLOEXEC 仍由各描述符持有。
type openFile struct {
	kind      descriptor
	node      uint16
	cursor    uint64
	flags     uint32
	pipe      *pipe
	epoll     *eventSet
	stream    *tcpStream
	watchedBy map[*eventSet]struct{}
	readErr   error
	sigMask   uint64 // signalfd 在调用线程可见的信号中选择的集合
	sigRefs   int    // 最后一个信号描述符关闭时移除 epoll 注册
}

const (
	closedFD descriptor = iota
	stdinFD
	stdoutFD
	stderrFD
	rootFD
	fileFD
	pipeReadFD
	pipeWriteFD
	epollFD
	signalFD
	socketFD
	udp6FD // 未绑定的 IPv6 数据报描述符
)

const (
	eacces        = -13
	enodev        = -19
	eisdir        = -21
	eloop         = -40
	emfile        = -24
	enotdir       = -20
	enotty        = -25
	enospc        = -28
	appendFlag    = 0x400
	nonblockFlag  = 0x800
	asyncFlag     = 0x2000
	largefileFlag = 0x8000
	directoryFlag = 0x10000
	noFollowFlag  = 0x20000
	cloexecFlag   = 0x80000
)

func (t *Task) descriptor(fd uint32) descriptor {
	if fd >= uint32(len(t.fds)) || t.fds[fd].openFile == nil {
		return closedFD
	}
	return t.fds[fd].kind
}

func (t *Task) open(addr uint64, flags, mode uint32) int64 {
	return t.openAt(atFDCWD, addr, flags, mode)
}

func (t *Task) openAt(dirfd int32, addr uint64, flags, mode uint32) int64 {
	const (
		create    = 0x40
		exclusive = 0x80
		noCTTY    = 0x100
		truncate  = 0x200
	)
	// Linux x86-64 的 open 和 openat 忽略 O_ACCMODE 与 O_CREAT 之间未分配的位。
	flags &^= 0x3c
	if flags&^(3|create|exclusive|noCTTY|truncate|appendFlag|nonblockFlag|largefileFlag|directoryFlag|noFollowFlag|cloexecFlag) != 0 ||
		flags&exclusive != 0 && flags&create == 0 ||
		flags&3 == 3 || flags&create != 0 && flags&directoryFlag != 0 {
		return einval
	}
	openFlags := flags&^(cloexecFlag|create|exclusive|noCTTY|truncate) | largefileFlag
	path, errno := t.pathname(addr)
	if errno != 0 {
		return errno
	}
	node, missing, errno := t.resolveAt(dirfd, path, flags&(noFollowFlag|exclusive) == 0)
	// 独占创建不得跟随末尾的符号链接，即使目标尚不存在。
	if flags&exclusive != 0 && errno == 0 {
		return eexist
	}
	if name, ok := t.pipePath(missing); ok {
		entry, err := t.pipeReadEnd(name, flags)
		if err != 0 {
			return err
		}
		return t.install(0, &openFile{kind: pipeReadFD, pipe: entry.pipe, flags: flags & nonblockFlag}, flags&cloexecFlag != 0)
	}
	if node != 0 && t.Files[node-1].Link != "" {
		if flags&directoryFlag != 0 {
			return enotdir
		}
		return eloop
	}
	// 路径解析已检查 /dev 和所有中间链接。已有镜像节点优先，缺失时按当前来宾描述符打开流。
	if missing == "dev/stdout" || missing == "dev/stderr" {
		fd := uint32(1)
		if missing == "dev/stderr" {
			fd = 2
		}
		kind := t.descriptor(fd)
		if kind == closedFD {
			return enoent
		}
		if flags&exclusive != 0 {
			return eexist
		}
		if flags&directoryFlag != 0 {
			return enotdir
		}
		if flags&3 != 1 || kind != stdoutFD && kind != stderrFD {
			return enosys
		}
		file := &openFile{kind: kind, flags: openFlags}
		return t.install(0, file, flags&cloexecFlag != 0)
	}
	if errno != 0 && (missing == "" || flags&create == 0) {
		return errno
	}
	kind := rootFD
	if missing != "" {
		if errno := t.canCreate(missing); errno != 0 {
			return errno
		}
		node = t.freeNode()
		if node == 0 {
			return enospc
		}
		if t.volumeFull(missing) {
			return enospc
		}
		kind = fileFD
	} else if node != 0 && !t.Files[node-1].Directory {
		if flags&directoryFlag != 0 {
			return enotdir
		}
		f := &t.Files[node-1]
		if f.socket != nil {
			return -6 // ENXIO
		}
		perm := f.access(t.Identity())
		writable := (f.Created || f.rdev == nullDevice) && perm&2 != 0
		if flags&(3|truncate) != 0 && !writable || flags&3 != 1 && perm&4 == 0 {
			return eacces
		}
		if flags&truncate != 0 && t.fileMapped(node) {
			return enosys
		}
		kind = fileFD
	} else if flags&(3|create|truncate) != 0 {
		return eisdir
	} else if node != 0 && t.Files[node-1].access(t.Identity())&4 == 0 {
		return eacces
	}
	file := &openFile{kind: kind, node: node, flags: openFlags}
	fd := t.install(0, file, flags&cloexecFlag != 0)
	if fd < 0 {
		return fd
	}
	if missing != "" {
		if int(node) > len(t.Files) {
			t.Files = append(t.Files, File{})
		}
		t.Files[node-1] = File{Name: missing, Created: true, Mode: mode & 0o755, Owner: t.newFileOwner(missing), shm: t.inShm(missing)}
		t.FilesChanged = true
	} else if flags&truncate != 0 && t.Files[node-1].rdev == 0 {
		f := &t.Files[node-1]
		t.FilesChanged = t.FilesChanged || len(f.Data) != 0
		_, used := t.quota(f)
		*used -= f.charge()
		f.Data = nil
		f.contentID = nil
	}
	return fd
}

func (t *Task) newFileOwner(name string) *Owner {
	owner := &Owner{UID: t.uid, GID: t.gid}
	if dir := findNode(t.Files, parent(name)); dir != 0 {
		d := &t.Files[dir-1]
		if d.Mode&02000 != 0 && d.Owner != nil {
			owner.GID = d.Owner.GID
		}
	}
	return owner
}

func (t *Task) freeFD(minFD uint32) int64 {
	for fd := minFD; fd < t.nofile.soft; fd++ {
		if t.fds[fd].openFile == nil {
			return int64(fd)
		}
	}
	return emfile
}

func (t *Task) install(minFD uint32, file *openFile, cloexec bool) int64 {
	fd := t.freeFD(minFD)
	if fd >= 0 {
		t.setFD(uint32(fd), fdEntry{file, cloexec})
	}
	return fd
}

func (t *Task) setFD(fd uint32, entry fdEntry) {
	if old := t.fds[fd].openFile; old != nil {
		old.ref(-1)
		if old.kind == fileFD {
			// 传统 POSIX 记录锁属于进程。关闭同一文件的任一描述符都释放该进程的锁。
			t.locks = slices.DeleteFunc(t.locks, func(l recordLock) bool { return l.node == old.node && l.pid == t.pid })
			t.fileRefs[old.node-1]--
			t.releaseUnlinked(old.node)
		}
	}
	t.fds[fd] = entry
	if entry.openFile != nil {
		entry.openFile.ref(1)
		if entry.kind == fileFD {
			t.fileRefs[entry.node-1]++
		}
	}
}

func (t *Task) dup2(old, newFD uint32) int64 {
	if old != newFD {
		return t.dup3(old, newFD, 0)
	}
	if t.descriptor(old) == closedFD {
		return ebadf
	}
	return int64(old)
}

func (t *Task) dup3(old, newFD, flags uint32) int64 {
	if old == newFD || flags & ^uint32(cloexecFlag) != 0 {
		return einval
	}
	if t.descriptor(old) == closedFD || newFD >= t.nofile.soft {
		return ebadf
	}
	t.setFD(newFD, fdEntry{openFile: t.fds[old].openFile, cloexec: flags&cloexecFlag != 0})
	return int64(newFD)
}

func (t *Task) close(fd uint32) int64 {
	if t.descriptor(fd) == closedFD {
		return ebadf
	}
	t.setFD(fd, fdEntry{})
	return 0
}

func (t *Task) ioctl(fd, request uint32, addr uint64) int64 {
	const fionbio, fioasync = 0x5421, 0x5452
	if t.descriptor(fd) == closedFD {
		return ebadf
	}
	flag := uint32(nonblockFlag)
	if request == fioasync {
		flag = asyncFlag
		if s := t.fds[fd].stream; !s.connectedUnix() {
			return enosys
		}
	} else if request != fionbio {
		return enotty
	}
	var on [4]byte
	if t.Memory.Read(addr, on[:]) != nil {
		return efault
	}
	flags := t.fds[fd].flags &^ flag
	if binary.LittleEndian.Uint32(on[:]) != 0 {
		flags |= flag
	}
	return t.fcntl(fd, 4, uint64(flags))
}

func (t *Task) fcntl(fd, cmd uint32, arg uint64) int64 {
	if t.descriptor(fd) == closedFD {
		return ebadf
	}
	switch cmd {
	case 0, 1030: // F_DUPFD, F_DUPFD_CLOEXEC
		if uint32(arg) >= t.nofile.soft {
			return einval
		}
		return t.install(uint32(arg), t.fds[fd].openFile, cmd == 1030)
	case 1: // F_GETFD
		if t.fds[fd].cloexec {
			return 1
		}
	case 2: // F_SETFD
		t.fds[fd].cloexec = arg&1 != 0
	case 4: // F_SETFL
		entry := t.fds[fd].openFile
		mutable := uint32(nonblockFlag)
		if entry.stream.connectedUnix() {
			mutable |= asyncFlag
		}
		// musl 可附带 O_LARGEFILE。F_SETFL 不改访问模式和该标志。
		if entry.stream == nil && entry.pipe == nil || uint32(arg)&^(mutable|largefileFlag|3) != 0 {
			return enosys
		}
		entry.flags = entry.flags&^mutable | uint32(arg)&mutable
		if mutable&asyncFlag != 0 {
			entry.stream.rx.async = entry.flags&asyncFlag != 0
		}
	case 6, 7: // F_SETLK, F_SETLKW
		return t.setLock(t.fds[fd].openFile, cmd, arg)
	case 8, 9: // F_SETOWN, F_GETOWN
		s := t.fds[fd].stream
		if !s.connectedUnix() {
			return enosys
		}
		if cmd == 9 {
			if s.rx.owner != nil {
				return int64(s.rx.owner.pid)
			}
			return 0
		}
		switch int32(arg) {
		case 0:
			s.rx.owner = nil
		case t.pid:
			if t.inbox == nil {
				t.inbox = &signalQueue{pid: t.pid}
			}
			s.rx.owner = t.inbox
		default:
			return enosys
		}
	case 3: // F_GETFL
		return int64(t.fds[fd].flags)
	default:
		return einval
	}
	return 0
}

func (t *Task) getdents64(fd uint32, addr uint64, size uint32) int64 {
	switch t.descriptor(fd) {
	case closedFD:
		return ebadf
	case rootFD:
	default:
		return enotdir
	}
	entry := &t.fds[fd]
	prefix := ""
	if entry.node != 0 {
		prefix = t.Files[entry.node-1].Name + "/"
	}
	var done uint32
	for int(entry.cursor) < len(t.Files)+2 {
		name, ino, kind := ".", uint64(entry.node)+1, byte(4)
		if entry.cursor == 1 {
			name = ".."
			ino = uint64(findNode(t.Files, parent(strings.TrimSuffix(prefix, "/")))) + 1
		}
		if entry.cursor >= 2 {
			f := &t.Files[entry.cursor-2]
			var ok bool
			name, ok = strings.CutPrefix(f.Name, prefix)
			if !ok || name == "" || strings.Contains(name, "/") {
				entry.cursor++
				continue
			}
			ino, kind = entry.cursor, 8
			if f.HardLink != nil {
				ino = f.HardLink.Inode
			}
			if f.Directory {
				kind = 4
			} else if f.socket != nil {
				kind = 12
			} else if f.rdev != 0 {
				kind = 2
			} else if f.Link != "" {
				kind = 10
			}
		}
		record := t.buf[:(20+len(name)+7)&^7]
		if size-done < uint32(len(record)) {
			if done == 0 {
				return einval
			}
			break
		}
		clear(record)
		binary.LittleEndian.PutUint64(record, ino)
		binary.LittleEndian.PutUint64(record[8:], entry.cursor+1)
		binary.LittleEndian.PutUint16(record[16:], uint16(len(record)))
		record[18] = kind
		copy(record[19:], name)
		if err := t.Memory.Write(addr+uint64(done), record[:]); err != nil {
			if done == 0 {
				return efault
			}
			break
		}
		done += uint32(len(record))
		entry.cursor++
	}
	return int64(done)
}
