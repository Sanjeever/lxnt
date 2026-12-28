package linux

import (
	"encoding/binary"
	"fmt"
	"strings"
	"time"
)

// 路径可能在映射末尾终止，不能要求终止符后的字节也可读。
func (t *Task) pathname(addr uint64) ([]byte, int64) {
	path := t.buf[:4096]
	for i := range path {
		if err := t.Memory.Read(addr+uint64(i), path[i:i+1]); err != nil {
			return nil, efault
		}
		if path[i] == 0 {
			if i == 0 {
				return nil, enoent
			}
			return path[:i], 0
		}
	}
	return nil, enametoolong
}

func (t *Task) lookup(addr uint64) (uint16, string, int64) {
	return t.lookupPath(addr, true)
}

func (t *Task) lookupPath(addr uint64, follow bool) (uint16, string, int64) {
	path, errno := t.pathname(addr)
	if errno != 0 {
		return 0, "", errno
	}
	return t.Identity().resolve(t.Files, t.CWD.node, string(path), follow)
}

// Directory 引用当前文件表中的目录。零值为来宾根目录。
type Directory struct{ node uint16 }

func (user Owner) WorkingDirectory(files []File, path string) (Directory, error) {
	if path == "" {
		return Directory{}, nil
	}
	if !strings.HasPrefix(path, "/") {
		return Directory{}, fmt.Errorf("expected absolute working directory, got %q", path)
	}
	dir, errno := user.directory(files, 0, path)
	if errno != 0 {
		return Directory{}, fmt.Errorf("resolve working directory %q: errno %d", path, -errno)
	}
	return dir, nil
}

func (user Owner) Executable(d Directory, files []File, path string) ([]byte, error) {
	node, _, errno := user.resolve(files, d.node, path, true)
	if errno != 0 {
		return nil, fmt.Errorf("resolve guest executable %q: errno %d", path, -errno)
	}
	if node == 0 || !files[node-1].canExecute(user) {
		return nil, fmt.Errorf("guest path %q is not executable", path)
	}
	return files[node-1].Data, nil
}

func parent(name string) string {
	if i := strings.LastIndexByte(name, '/'); i >= 0 {
		return name[:i]
	}
	return ""
}

func findNode(files []File, name string) uint16 {
	if name != "" {
		for i := range files {
			if files[i].Name == name {
				return uint16(i + 1)
			}
		}
	}
	return 0
}

// 节点 0 表示来宾根目录。逐段查找，先解析符号链接再处理后续的 ".."。
func (user Owner) resolve(files []File, dir uint16, path string, follow bool) (uint16, string, int64) {
	if path == "" {
		return 0, "", enoent
	}
	if len(path) >= 4096 {
		return 0, "", enametoolong
	}
	if path[0] == '/' {
		dir = 0
	}
	links := 0
	for len(path) > 0 {
		base := ""
		if dir != 0 {
			if files[dir-1].access(user)&1 == 0 {
				return 0, "", eacces
			}
			base = files[dir-1].Name
		}
		part, rest, slash := strings.Cut(path, "/")
		path = rest
		if len(part) > 255 {
			return 0, "", enametoolong
		}
		switch part {
		case "", ".":
			continue
		case "..":
			dir = findNode(files, parent(base))
			continue
		}
		name := part
		if base != "" {
			name = base + "/" + part
		}
		if len(name) >= 4096 {
			return 0, "", enametoolong
		}
		node := findNode(files, name)
		if node == 0 {
			if !slash {
				return 0, name, enoent
			}
			return 0, "", enoent
		}
		f := &files[node-1]
		if f.Link != "" && (slash || follow) {
			links++
			if links > 40 {
				return 0, "", eloop
			}
			if strings.HasPrefix(f.Link, "/") {
				dir = 0
			}
			path = f.Link
			if slash {
				path += "/" + rest
			}
			if len(path) >= 4096 {
				return 0, "", enametoolong
			}
			continue
		}
		if slash && !f.Directory {
			return 0, "", enotdir
		}
		dir = node
	}
	return dir, "", 0
}

func (user Owner) directory(files []File, start uint16, path string) (Directory, int64) {
	node, _, errno := user.resolve(files, start, path, true)
	if errno != 0 {
		return Directory{}, errno
	}
	if node != 0 {
		if !files[node-1].Directory {
			return Directory{}, enotdir
		}
		if files[node-1].access(user)&1 == 0 {
			return Directory{}, eacces
		}
	}
	return Directory{node}, 0
}

func (t *Task) chdir(addr uint64) int64 {
	path, errno := t.pathname(addr)
	if errno != 0 {
		return errno
	}
	dir, errno := t.Identity().directory(t.Files, t.CWD.node, string(path))
	if errno == 0 {
		t.CWD = dir
	}
	return errno
}

func (t *Task) fchdir(fd uint32) int64 {
	switch t.descriptor(fd) {
	case closedFD:
		return ebadf
	case rootFD:
		node := t.fds[fd].node
		if node != 0 && t.Files[node-1].access(t.Identity())&1 == 0 {
			return eacces
		}
		t.CWD = Directory{node}
		return 0
	default:
		return enotdir
	}
}

func (t *Task) getcwd(addr, size uint64) int64 {
	cwd := "/\x00"
	if t.CWD.node != 0 {
		cwd = "/" + t.Files[t.CWD.node-1].Name + "\x00"
	}
	if size < uint64(len(cwd)) {
		return erange
	}
	if err := t.Memory.Write(addr, []byte(cwd)); err != nil {
		return efault
	}
	return int64(len(cwd))
}

func (t *Task) uname(out uint64) int64 {
	// Linux x86-64 new_utsname。来宾报告自身 ABI 和运行时，不读取宿主身份。
	const width = 65
	// glibc 从 release 的数字前缀解析来宾 ABI 版本，纯文本会被读成 0。
	fields := [...]string{"Linux", "lxnt", "3.2.0-lxnt", "LXNT", "x86_64", "(none)"}
	var buf [len(fields) * width]byte
	for i, field := range fields {
		copy(buf[i*width:(i+1)*width], field)
	}
	if err := t.Memory.Write(out, buf[:]); err != nil {
		return efault
	}
	return 0
}

func (t *Task) readlink(addr, buf uint64, size int32) int64 {
	if size <= 0 {
		return einval
	}
	node, _, errno := t.lookupPath(addr, false)
	if errno != 0 {
		return errno
	}
	if node == 0 || t.Files[node-1].Link == "" {
		return einval
	}
	target := t.Files[node-1].Link
	n := min(len(target), int(size))
	if err := t.Memory.Write(buf, []byte(target[:n])); err != nil {
		return efault
	}
	return int64(n)
}

func (t *Task) access(addr uint64, mode uint32) int64 {
	if mode&^7 != 0 {
		return einval
	}
	node, _, errno := t.lookup(addr)
	if errno != 0 || mode == 0 {
		return errno
	}
	if node == 0 {
		if mode&2 != 0 && t.uid != t.rootOwner.UID {
			return eacces
		}
		return 0
	}
	f := &t.Files[node-1]
	perm := f.access(t.Identity())
	if !f.Directory {
		// 与 open 和 execve 共用镜像只读限制和执行授权。
		if !f.Created && f.rdev != nullDevice {
			perm &^= 2
		}
		if !f.Executable {
			perm &^= 1
		}
	}
	if mode&^perm != 0 {
		return eacces
	}
	return 0
}

const atFDCWD = -100

func (t *Task) stat(addr, out uint64) int64 {
	return t.statAt(atFDCWD, addr, out, true)
}

func (t *Task) statAt(dirfd int32, addr, out uint64, follow bool) int64 {
	path, errno := t.pathname(addr)
	if errno != 0 {
		return errno
	}
	if follow && string(path) == "/proc/self/exe" && t.executable != 0 {
		return t.statNode(t.executable, out)
	}
	node, missing, errno := t.resolveAt(dirfd, path, follow)
	if name, ok := t.pipePath(missing); follow && ok {
		entry, err := t.pipeReadEnd(name, 0)
		if err != 0 {
			return err
		}
		return t.statPipe(entry, out)
	}
	if errno != 0 {
		return errno
	}
	return t.statNode(node, out)
}

// 绝对路径忽略 dirfd。相对路径按调用时的来宾身份重新检查目录搜索权限。
func (t *Task) resolveAt(dirfd int32, path []byte, follow bool) (uint16, string, int64) {
	start := t.CWD.node
	if path[0] != '/' && dirfd != atFDCWD {
		switch t.descriptor(uint32(dirfd)) {
		case closedFD:
			return 0, "", ebadf
		case rootFD:
			start = t.fds[dirfd].node
		default:
			return 0, "", enotdir
		}
	}
	return t.Identity().resolve(t.Files, start, string(path), follow)
}

func (t *Task) statPipe(f *openFile, out uint64) int64 {
	// 标准流是来宾根进程启动时已有的管道，重定向后按打开文件而非描述符编号取身份。
	ino, uid, gid := uint64(f.kind), t.rootOwner.UID, t.rootOwner.GID
	if p := f.pipe; p != nil {
		ino, uid, gid = p.inode, p.uid, p.gid
	}
	var buf [144]byte
	le := binary.LittleEndian
	le.PutUint64(buf[:], 2) // 来宾管道文件系统，与普通文件分开。
	le.PutUint64(buf[8:], ino)
	le.PutUint64(buf[16:], 1)
	le.PutUint32(buf[24:], 0o010600)
	return t.writeStat(out, &buf, uid, gid, nil)
}

func (t *Task) statNode(node uint16, out uint64) int64 {
	// Linux x86-64 struct stat。设备和 inode 编号属于当前来宾。
	var buf [144]byte
	le := binary.LittleEndian
	le.PutUint64(buf[0:], 1)
	le.PutUint64(buf[8:], uint64(node)+1)
	uid, gid := t.rootOwner.UID, t.rootOwner.GID
	var times *FileTimes
	if node == 0 {
		le.PutUint64(buf[16:], 2)
		le.PutUint32(buf[24:], 0o040755)
	} else {
		file := &t.Files[node-1]
		times = file.Times
		if file.Owner != nil {
			uid, gid = file.Owner.UID, file.Owner.GID
		}
		size := int64(len(file.Data))
		if file.Source != nil {
			var err error
			size, err = file.Source.Size()
			if err != nil {
				const eio = -5
				return eio
			}
		}
		if file.Name != "" {
			le.PutUint64(buf[16:], 1)
		}
		if file.HardLink != nil {
			le.PutUint64(buf[8:], file.HardLink.Inode)
			le.PutUint64(buf[16:], file.HardLink.Count)
		}
		kind := uint32(0o100000)
		if file.Directory {
			kind = 0o040000
			le.PutUint64(buf[16:], 2)
		} else if file.socket != nil {
			kind = 0o140000
		} else if file.rdev != 0 {
			kind = 0o020000
			le.PutUint64(buf[40:], uint64(file.rdev))
		} else if file.Link != "" {
			kind = 0o120000
			size = int64(len(file.Link))
		}
		le.PutUint32(buf[24:], kind|file.permissions())
		le.PutUint64(buf[48:], uint64(size))
		le.PutUint64(buf[64:], uint64(size+511)/512)
	}
	return t.writeStat(out, &buf, uid, gid, times)
}

func (t *Task) writeStat(out uint64, buf *[144]byte, uid, gid uint32, times *FileTimes) int64 {
	le := binary.LittleEndian
	le.PutUint32(buf[28:], uid)
	le.PutUint32(buf[32:], gid)
	le.PutUint64(buf[56:], 4096)
	if times == nil {
		for _, off := range []int{72, 88, 104} {
			putTimespec(buf[off:], t.rootCreated)
		}
	} else {
		putTimespec(buf[72:], times.Access)
		putTimespec(buf[88:], times.Modify)
		putTimespec(buf[104:], times.Change)
	}
	if err := t.Memory.Write(out, buf[:]); err != nil {
		return efault
	}
	return 0
}

func putTimespec(dst []byte, value time.Time) {
	binary.LittleEndian.PutUint64(dst, uint64(value.Unix()))
	binary.LittleEndian.PutUint64(dst[8:], uint64(value.Nanosecond()))
}

// time 和 gettimeofday 都允许空指针。time 的返回值与写回值须来自同一次采样。
func (t *Task) wallTime(addr uint64, timeval bool) int64 {
	now := time.Now()
	result := now.Unix()
	var b [16]byte
	binary.LittleEndian.PutUint64(b[:], uint64(result))
	size := 8
	if timeval {
		result, size = 0, 16
		binary.LittleEndian.PutUint64(b[8:], uint64(now.Nanosecond()/1000))
	}
	if addr != 0 && t.Memory.Write(addr, b[:size]) != nil {
		return efault
	}
	return result
}

func (t *Task) times(addr uint64) int64 {
	// Linux x86-64 的 USER_HZ 为 100，按累计时间换算，保留不足一拍的子进程用时。
	const tick = time.Second / 100
	if addr != 0 {
		b := t.buf[:32]
		clear(b) // tms_stime 和 tms_cstime 均为零。
		binary.LittleEndian.PutUint64(b, uint64(t.processCPU/tick))
		binary.LittleEndian.PutUint64(b[16:], uint64(t.reapedCPU/tick))
		if t.Memory.Write(addr, b) != nil {
			return efault
		}
	}
	return int64(time.Since(t.rootCreated) / tick)
}

func (t *Task) clockGettime(id int32, addr uint64) int64 {
	b := t.buf[:16]
	switch id {
	case 0:
		putTimespec(b, time.Now())
	case 1, 3: // CLOCK_MONOTONIC、CLOCK_THREAD_CPUTIME_ID
		elapsed := t.threadCPU
		if id == 1 {
			// 以本次执行为时间原点，父子进程共享同一单调时钟。
			elapsed = time.Since(t.rootCreated)
		}
		binary.LittleEndian.PutUint64(b, uint64(elapsed/time.Second))
		binary.LittleEndian.PutUint64(b[8:], uint64(elapsed%time.Second))
	default:
		return einval
	}
	if err := t.Memory.Write(addr, b); err != nil {
		return efault
	}
	return 0
}
