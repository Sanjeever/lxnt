package linux

import (
	"bytes"
	"encoding/binary"
)

// 地址查询保留 bind 的原始路径。连接查找则按来宾文件表解析，可跟随中间链接。
type unixSocket struct {
	path  string     // 本端地址，未绑定时为空
	peer  string     // 建立连接时记录的对端地址
	bound *tcpStream // 持有该路径的端点，最后一次关闭后清空
}

func (s *tcpStream) connectedUnix() bool {
	return s != nil && s.unix != nil && s.rx != nil
}

func (t *Task) sendUnix(f *openFile, args [6]uint64) (int64, error) {
	const msgNoSignal = 0x4000
	flags := uint32(args[3])
	if f.stream.unix == nil || flags&^msgNoSignal != 0 || args[4] != 0 {
		return enosys, nil
	}
	p := f.stream.tx
	if p == nil {
		return enotconn, nil
	}
	if (p.writers == 0 || p.readers == 0) && (flags&msgNoSignal != 0 || t.actions[sigPipe-1].handler == 1) {
		return epipe, nil
	}
	return t.writeStream(f, []buffer{{args[1], args[2]}})
}

func (t *Task) unixPath(addr uint64, size int32) (string, int64) {
	var raw [110]byte
	if size < 3 || size > int32(len(raw)) {
		return "", einval
	}
	if t.Memory.Read(addr, raw[:size]) != nil {
		return "", efault
	}
	if binary.LittleEndian.Uint16(raw[:]) != afUnix {
		return "", einval
	}
	if raw[2] == 0 {
		return "", enosys // 抽象地址没有来宾文件节点。
	}
	path, _, _ := bytes.Cut(raw[2:size], []byte{0})
	return string(path), 0
}

func (t *Task) unixAddress(path string, addr, length uint64) int64 {
	var raw [111]byte
	raw[0] = afUnix
	n := 2
	if path != "" {
		n += copy(raw[2:], path) + 1
	}
	return t.socketResult(addr, length, raw[:n], true)
}

func (t *Task) bindUnix(s *tcpStream, addr uint64, size int32) int64 {
	if s.unix.path != "" || s.rx != nil {
		return einval
	}
	path, errno := t.unixPath(addr, size)
	if errno != 0 {
		return errno
	}
	_, name, errno := t.Identity().resolve(t.Files, t.CWD.node, path, false)
	if errno == 0 {
		return eaddrinuse
	}
	if name == "" {
		return errno
	}
	if errno := t.canCreate(name); errno != 0 {
		return errno
	}
	if t.inVolume(name) {
		return enosys // 卷归档只支持普通文件和目录。
	}
	node := t.freeNode()
	if node == 0 {
		return enospc
	}
	if int(node) > len(t.Files) {
		t.Files = append(t.Files, File{})
	}
	s.root = t.guestRoot
	s.unix.path, s.unix.bound = path, s
	t.Files[node-1] = File{Name: name, Created: true, Owner: t.newFileOwner(name), Mode: 0755, shm: t.inShm(name), socket: s.unix}
	return 0
}

func (t *Task) connectUnix(f *openFile, addr uint64, size int32) int64 {
	client := f.stream
	if client.rx != nil || client.backlog != 0 {
		return eisconn
	}
	path, errno := t.unixPath(addr, size)
	if errno != 0 {
		return errno
	}
	node, _, errno := t.Identity().resolve(t.Files, t.CWD.node, path, true)
	if errno != 0 {
		return errno
	}
	if node == 0 {
		return econnrefused
	}
	file := &t.Files[node-1]
	if file.access(t.Identity())&2 == 0 {
		return eacces
	}
	if file.socket == nil || file.socket.bound == nil || file.socket.bound.backlog == 0 {
		return econnrefused
	}
	listener := file.socket.bound
	if len(listener.queue) >= listener.backlog || t.pending >= maxPending {
		if f.flags&sockNonblock != 0 {
			return eagain
		}
		return enosys
	}
	client.unix.peer = listener.unix.path
	client.rx = &pipe{readers: 1, writers: 1}
	client.tx = &pipe{readers: 1, writers: 1}
	server := &tcpStream{
		unix: &unixSocket{path: listener.unix.path, peer: client.unix.path},
		rx:   client.tx, tx: client.rx,
	}
	listener.queue = append(listener.queue, server)
	t.pending++
	return 0
}
