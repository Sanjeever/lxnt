package linux

import (
	"encoding/binary"
	"errors"
	"io"
	"slices"
)

const (
	afUnix        = 1
	afInet        = 2
	afInet6       = 10
	sockStream    = 1
	sockDgram     = 2
	ipprotoTCP    = 6
	tcpNoDelay    = 1
	ipprotoUDP    = 17
	sockNonblock  = nonblockFlag
	sockCloexec   = cloexecFlag
	msgDontWait   = 0x40
	solSocket     = 1
	soReuseAddr   = 2
	soType        = 3
	soError       = 4
	soKeepAlive   = 9
	soAcceptConn  = 30
	soProtocol    = 38
	soDomain      = 39
	enotsock      = -88
	eafnosupport  = -97
	eaddrinuse    = -98
	eaddrnotavail = -99
	econnreset    = -104
	enotconn      = -107
	eisconn       = -106
	econnrefused  = -111
	loopback      = 0x7f000001
)

// 绑定表属于本次执行。父子进程共享端口，最后一个引用关闭时释放。
type tcpStream struct {
	unix      *unixSocket  // 非空时使用来宾 Unix 域地址
	mapped    bool         // IPv6 通配监听及其接受的 IPv4 映射连接
	reuseAddr bool         // SO_REUSEADDR 开关
	noDelay   bool         // TCP_NODELAY 在连接前即可设置，重复描述符共享
	keepAlive bool         // SO_KEEPALIVE 由监听端传给新接收的连接
	wildcard  bool         // 绑定来宾通配地址
	port      uint16       // 本地来宾端口
	refs      int          // 当前端点的描述符引用数
	root      *guestRoot   // 管理端口绑定和连接配额的运行实例
	peer      uint16       // 对端端口
	backlog   int          // 等待接收的连接数上限
	queue     []*tcpStream // 尚未被 accept 取走的连接
	rx        *pipe        // 来宾端点的接收队列
	tx        *pipe        // 来宾端点的发送队列
	listener  Listener     // 已发布端口对应的宿主监听器
	host      Client       // 已接收的宿主客户端连接
}

func (s *tcpStream) ref(delta int) {
	s.refs += delta
	if s.refs != 0 {
		return
	}
	if s.listener != nil {
		s.listener.Close()
	}
	if s.host != nil {
		s.host.Close()
	}
	if s.rx != nil {
		if s.unix != nil && s.rx.data.Len() != 0 {
			s.tx.reset = true
		}
		s.rx.readers = 0
		s.tx.writers = 0
		s.tx.notifyInput()
	}
	if s.unix != nil {
		s.unix.bound = nil
	}
	if s.root == nil {
		return
	}
	for _, pending := range s.queue {
		if pending.host != nil {
			pending.host.Close()
			continue
		}
		pending.rx.readers = 0
		pending.tx.writers = 0
		if pending.unix != nil {
			pending.tx.reset = true
			pending.tx.notifyInput()
		}
	}
	s.root.pending -= len(s.queue)
	if s.unix != nil {
		return
	}
	group := slices.DeleteFunc(s.root.ports[s.port], func(peer *tcpStream) bool { return peer == s })
	if len(group) == 0 {
		delete(s.root.ports, s.port)
	} else {
		s.root.ports[s.port] = group
	}
}

func (t *Task) ipv4Address(addr uint64, size int32) (uint32, uint16, int64) {
	if size < 16 || size > 128 {
		return 0, 0, einval
	}
	var raw [128]byte
	if err := t.Memory.Read(addr, raw[:size]); err != nil {
		return 0, 0, efault
	}
	if binary.LittleEndian.Uint16(raw[:]) != afInet {
		return 0, 0, eafnosupport
	}
	return binary.BigEndian.Uint32(raw[4:]), binary.BigEndian.Uint16(raw[2:]), 0
}

func (t *Task) bind(s *tcpStream, addr uint64, size int32) int64 {
	if s.mapped {
		return t.bindMapped(s, addr, size)
	}
	ip, port, errno := t.ipv4Address(addr, size)
	if errno != 0 {
		return errno
	}
	if ip != loopback && !(ip == 0 && t.Ingress != nil && (port != 0 && port == t.Ingress.GuestPort || t.Ingress.endpoint != nil)) {
		return eaddrnotavail
	}
	if errno := t.reservePort(s, port); errno != 0 {
		return errno
	}
	s.wildcard = ip == 0
	return 0
}

func (t *Task) reservePort(s *tcpStream, port uint16) int64 {
	if s.port != 0 {
		return einval
	}
	if port == 0 {
		for candidate := uint16(32768); candidate <= 60999; candidate++ {
			if len(t.ports[candidate]) == 0 {
				port = candidate
				break
			}
		}
		if port == 0 {
			return eaddrinuse
		}
	}
	for _, existing := range t.ports[port] {
		if !s.reuseAddr || !existing.reuseAddr || existing.backlog != 0 {
			return eaddrinuse
		}
	}
	if t.ports == nil {
		t.ports = make(map[uint16][]*tcpStream)
	}
	s.port, s.root = port, t.guestRoot
	t.ports[port] = append(t.ports[port], s)
	return 0
}

func (t *Task) socket(domain, kind, protocol uint32) int64 {
	if domain == afInet6 {
		if t.Ingress == nil || t.Ingress.endpoint == nil || t.Ingress.Forward == nil {
			return eafnosupport
		}
		if kind&^(sockNonblock|sockCloexec) == sockDgram && (protocol == 0 || protocol == ipprotoUDP) {
			return t.install(0, &openFile{kind: udp6FD, flags: 2 | kind&sockNonblock}, kind&sockCloexec != 0)
		}
	}
	if kind&15 != sockStream || domain != afInet && domain != afInet6 && domain != afUnix {
		return enosys
	}
	if protocol != 0 && (domain == afUnix || protocol != ipprotoTCP) {
		return enosys
	}
	if kind&^(sockStream|sockNonblock|sockCloexec) != 0 {
		return einval
	}
	f := &openFile{kind: socketFD, flags: 2 | kind&sockNonblock, stream: new(tcpStream)}
	if domain == afUnix {
		f.stream.unix = new(unixSocket)
	}
	f.stream.mapped = domain == afInet6
	return t.install(0, f, kind&sockCloexec != 0)
}

func (t *Task) socketpair(domain, kind, protocol uint32, addr uint64) int64 {
	if domain != afUnix || kind&15 != sockStream || protocol != 0 {
		return enosys
	}
	if kind&^(sockStream|sockNonblock|sockCloexec) != 0 {
		return einval
	}
	a, b := &pipe{readers: 1, writers: 1}, &pipe{readers: 1, writers: 1}
	flags := 2 | kind&sockNonblock
	return t.installPair(addr, kind&sockCloexec != 0,
		&openFile{kind: socketFD, flags: flags, stream: &tcpStream{unix: new(unixSocket), rx: a, tx: b}},
		&openFile{kind: socketFD, flags: flags, stream: &tcpStream{unix: new(unixSocket), rx: b, tx: a}})
}

func (t *Task) socketCall(c call) int64 {
	fd := uint32(c.args[0])
	switch t.descriptor(fd) {
	case closedFD:
		return ebadf
	case udp6FD:
		return t.unboundUDP6(c)
	case socketFD:
	default:
		return enotsock
	}
	f := t.fds[fd].openFile
	s := f.stream
	if s.unix != nil {
		switch c.number {
		case sysBind:
			return t.bindUnix(s, c.args[1], int32(c.args[2]))
		case sysListen:
			if s.unix.path == "" || s.rx != nil {
				return einval
			}
			s.backlog = min(int(uint32(c.args[1]))+1, maxPending)
			return 0
		case sysConnect:
			return t.connectUnix(f, c.args[1], int32(c.args[2]))
		case sysGetsockname:
			return t.unixAddress(s.unix.path, c.args[1], c.args[2])
		case sysGetpeername:
			if s.rx == nil {
				return enotconn
			}
			return t.unixAddress(s.unix.peer, c.args[1], c.args[2])
		}
	}
	switch c.number {
	case sysBind:
		return t.bind(s, c.args[1], int32(c.args[2]))
	case sysListen:
		return t.listen(s, int32(c.args[1]))
	case sysConnect:
		if s.mapped {
			return enosys
		}
		return t.connect(f, c.args[1], int32(c.args[2]))
	case sysAccept, sysAccept4:
		var flags uint32
		if c.number == sysAccept4 {
			flags = uint32(c.args[3])
		}
		return t.accept(f, c.args[1], c.args[2], flags)
	case sysShutdown:
		if s.tx == nil {
			return enotconn
		}
		if uint32(c.args[1]) != 1 {
			return enosys
		}
		s.tx.writers = 0
		s.tx.notifyInput()
		return 0
	case sysGetpeername:
		if s.peer == 0 {
			return enotconn
		}
		return t.streamAddress(s, s.peerAddress(), s.peer, c.args[1], c.args[2])
	case sysGetsockname:
		ip := uint32(loopback)
		if s.wildcard && s.peer == 0 {
			ip = 0
		} else if stream, ok := s.host.(*privateStream); ok {
			ip = stream.rx.reader.ip
		}
		return t.streamAddress(s, ip, s.port, c.args[1], c.args[2])
	}
	if uint32(c.args[1]) != solSocket {
		return enosys
	}
	option, buf, length := uint32(c.args[2]), c.args[3], c.args[4]
	var b [4]byte
	if c.number == sysSetsockopt {
		if option != soReuseAddr {
			return enosys
		}
		if int32(length) < 4 {
			return einval
		}
		if err := t.Memory.Read(buf, b[:]); err != nil {
			return efault
		}
		s.reuseAddr = binary.LittleEndian.Uint32(b[:]) != 0
		return 0
	}
	switch option {
	case soError:
		if stream, ok := s.host.(*privateStream); ok {
			if stream.pendingReset(true) {
				binary.LittleEndian.PutUint32(b[:], -econnreset)
			}
		} else if s.unix == nil {
			return enosys
		} else if s.rx != nil && s.rx.reset {
			binary.LittleEndian.PutUint32(b[:], -econnreset)
			s.rx.reset = false
		}
	case soType:
		b[0] = sockStream
	case soProtocol:
		if s.unix == nil {
			b[0] = ipprotoTCP
		}
	case soDomain:
		b[0] = afInet
		if s.unix != nil {
			b[0] = afUnix
		} else if s.mapped {
			b[0] = afInet6
		}
	case soAcceptConn:
		if s.backlog != 0 {
			b[0] = 1
		}
	case soReuseAddr:
		if s.reuseAddr {
			b[0] = 1
		}
	default:
		return enosys
	}
	return t.socketResult(buf, length, b[:], false)
}

func (t *Task) sendto(fd uint32, args [6]uint64) (int64, error) {
	const msgNoSignal = 0x4000
	s := t.fds[fd].stream
	flags := uint32(args[3])
	_, private := s.host.(*privateStream)
	var allowed uint32
	if s.unix != nil {
		allowed = msgNoSignal | msgDontWait
	} else if private {
		allowed = msgNoSignal
	}
	if args[4] != 0 || flags&^allowed != 0 {
		return enosys, nil
	}
	if s.tx == nil && s.host == nil {
		return enotconn, nil
	}
	noSignal := flags&msgNoSignal != 0 || t.actions[sigPipe-1].handler == 1
	if p := s.tx; p != nil && (p.writers == 0 || p.readers == 0) && noSignal {
		return epipe, nil
	}
	if flags&msgDontWait != 0 {
		return t.writeStream(t.fds[fd].openFile, []buffer{{args[1], args[2]}}, true)
	}
	n, err := t.write(fd, args[1], args[2])
	if private && noSignal && errors.Is(err, io.ErrClosedPipe) {
		return epipe, nil
	}
	return n, err
}

func (s *tcpStream) peerAddress() uint32 {
	if stream, ok := s.host.(*privateStream); ok {
		return stream.peerIP
	}
	return loopback
}

func (t *Task) streamAddress(s *tcpStream, ip uint32, port uint16, buf, length uint64) int64 {
	if s.mapped {
		return t.mappedAddress(ip, port, buf, length)
	}
	var addr [16]byte
	binary.LittleEndian.PutUint16(addr[:], afInet)
	if port != 0 {
		binary.BigEndian.PutUint16(addr[2:], port)
		binary.BigEndian.PutUint32(addr[4:], ip)
	}
	return t.socketResult(buf, length, addr[:], true)
}

// 地址查询返回完整地址长度，选项查询返回实际复制的长度。
func (t *Task) socketResult(buf, length uint64, data []byte, address bool) int64 {
	var raw [4]byte
	if err := t.Memory.Read(length, raw[:]); err != nil {
		return efault
	}
	size := int32(binary.LittleEndian.Uint32(raw[:]))
	if size < 0 {
		return einval
	}
	n := min(int(size), len(data))
	if n != 0 && t.Memory.Write(buf, data[:n]) != nil {
		return efault
	}
	if address {
		n = len(data)
	}
	binary.LittleEndian.PutUint32(raw[:], uint32(n))
	if err := t.Memory.Write(length, raw[:]); err != nil {
		return efault
	}
	return 0
}
