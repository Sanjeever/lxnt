package linux

import "encoding/binary"

const (
	afInet       = 2
	sockStream   = 1
	ipprotoTCP   = 6
	sockNonblock = 0x800
	sockCloexec  = 0x80000
	solSocket    = 1
	soReuseAddr  = 2
	soType       = 3
	soProtocol   = 38
	soDomain     = 39
	enotsock     = -88
	enotconn     = -107
)

// 尚未绑定的来宾套接字只持有协议状态，不分配宿主端口。
type tcpStream struct {
	reuseAddr bool
}

func (t *Task) socket(domain, kind, protocol uint32) int64 {
	if domain != afInet || kind&15 != sockStream || protocol != 0 && protocol != ipprotoTCP {
		return enosys
	}
	if kind&^(sockStream|sockNonblock|sockCloexec) != 0 {
		return einval
	}
	f := &openFile{kind: socketFD, flags: 2 | kind&sockNonblock, stream: new(tcpStream)}
	return t.install(0, f, kind&sockCloexec != 0)
}

func (t *Task) socketInfo(c call) int64 {
	fd := uint32(c.args[0])
	switch t.descriptor(fd) {
	case closedFD:
		return ebadf
	case socketFD:
	default:
		return enotsock
	}
	s := t.fds[fd].stream
	switch c.number {
	case sysGetpeername:
		return enotconn
	case sysGetsockname:
		var addr [16]byte
		binary.LittleEndian.PutUint16(addr[:], afInet)
		return t.socketResult(c.args[1], c.args[2], addr[:], true)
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
	case soType:
		b[0] = sockStream
	case soProtocol:
		b[0] = ipprotoTCP
	case soDomain:
		b[0] = afInet
	case soReuseAddr:
		if s.reuseAddr {
			b[0] = 1
		}
	default:
		return enosys
	}
	return t.socketResult(buf, length, b[:], false)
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
