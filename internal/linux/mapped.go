package linux

import "encoding/binary"

// 只复用已授权的 IPv4 入口。来宾不能通过 IPv6 地址选择宿主接口或其他端口。
func (t *Task) bindMapped(s *tcpStream, addr uint64, size int32) int64 {
	var raw [128]byte
	if size < 24 || size > int32(len(raw)) {
		return einval
	}
	if t.Memory.Read(addr, raw[:size]) != nil {
		return efault
	}
	if binary.LittleEndian.Uint16(raw[:]) != afInet6 {
		return eafnosupport
	}
	port := binary.BigEndian.Uint16(raw[2:])
	if [16]byte(raw[8:24]) != [16]byte{} || port == 0 || port != t.Ingress.GuestPort {
		return eaddrnotavail
	}
	if errno := t.reservePort(s, port); errno != 0 {
		return errno
	}
	s.wildcard = true
	return 0
}

func (t *Task) mappedAddress(ip uint32, port uint16, buf, length uint64) int64 {
	var raw [28]byte
	raw[0] = afInet6
	binary.BigEndian.PutUint16(raw[2:], port)
	if port != 0 && ip != 0 {
		raw[18], raw[19] = 0xff, 0xff
		binary.BigEndian.PutUint32(raw[20:], ip)
	}
	return t.socketResult(buf, length, raw[:], true)
}

// 未绑定的数据报套接字可查询本地地址和类型。没有宿主 UDP 端点。
func (t *Task) unboundUDP6(c call) int64 {
	switch c.number {
	case sysGetsockname:
		return t.mappedAddress(0, 0, c.args[1], c.args[2])
	case sysGetpeername:
		return enotconn
	case sysGetsockopt:
		if uint32(c.args[1]) != solSocket {
			return enosys
		}
		var raw [4]byte
		switch uint32(c.args[2]) {
		case soDomain:
			raw[0] = afInet6
		case soType:
			raw[0] = sockDgram
		case soProtocol:
			raw[0] = ipprotoUDP
		default:
			return enosys
		}
		return t.socketResult(c.args[3], c.args[4], raw[:], false)
	}
	return enosys
}
