package linux

import (
	"fmt"
	"io"
)

// Ingress 由宿主显式授权。来宾仅选择自己的监听端口，无法指定宿主地址。
type Ingress struct {
	endpoint  *Endpoint // 私有网络接口，与宿主发布端口分开配置
	GuestPort uint16
	Listen    func() (Listener, error)
	Notify    chan struct{} // 私有连接和宿主转发共用的调度通知
	Forward   Listener      // 宿主已打开的回环入口，仅转发到选定的私有通配监听器
}

type Listener interface {
	Ready() bool
	Accept() (Client, uint16, error)
	Close() error
}

type Client interface {
	io.ReadWriteCloser
	Ready() bool
	CloseWrite() error
	SetNoDelay(bool) error
	SetKeepAlive(bool) error
}

func (t *Task) handleSocket(c call) (int64, error) {
	fd := uint32(c.args[0])
	if t.descriptor(fd) != socketFD {
		return t.socketCall(c), nil
	}
	s := t.fds[fd].stream
	if c.number == sysAccept || c.number == sysAccept4 {
		// 检查参数和可用描述符之后才能从私有网络或宿主接收连接。
		if c.number == sysAccept4 && uint32(c.args[3])&^(sockCloexec|sockNonblock) != 0 {
			return einval, nil
		}
		if t.freeFD(0) < 0 {
			return emfile, nil
		}
	}
	if s.unix != nil {
		return t.socketCall(c), nil
	}
	switch c.number {
	case sysListen:
		result := t.socketCall(c)
		if result == 0 && t.Ingress != nil && s.wildcard && t.Ingress.endpoint != nil && s.listener == nil {
			ln, err := t.Ingress.endpoint.listen(s.port, s.backlog, t.Stop)
			if err != nil {
				return 0, err
			}
			if s.port == t.Ingress.GuestPort {
				ln.forward = t.Ingress.Forward
			}
			s.listener = ln
		} else if result == 0 && t.Ingress != nil && t.Ingress.Listen != nil && s.port == t.Ingress.GuestPort && s.listener == nil {
			ln, err := t.Ingress.Listen()
			if err != nil {
				return 0, fmt.Errorf("publish guest port %d: %w", s.port, err)
			}
			s.listener = ln
		}
		return result, nil
	case sysAccept, sysAccept4:
		if len(s.queue) == 0 && s.listener != nil && s.listener.Ready() && t.pending < maxPending {
			conn, peer, err := s.listener.Accept()
			if err != nil {
				return 0, fmt.Errorf("accept on guest port %d: %w", s.port, err)
			}
			if err := conn.SetNoDelay(s.noDelay); err != nil {
				conn.Close()
				return 0, err
			}
			if err := conn.SetKeepAlive(s.keepAlive); err != nil {
				conn.Close()
				return 0, err
			}
			s.queue = append(s.queue, &tcpStream{port: s.port, peer: peer, host: conn, reuseAddr: s.reuseAddr, noDelay: s.noDelay, keepAlive: s.keepAlive, mapped: s.mapped})
			t.pending++
		}
	case sysShutdown:
		if s.host != nil && uint32(c.args[1]) == 1 {
			return 0, s.host.CloseWrite()
		}
	case sysSetsockopt, sysGetsockopt:
		level, option := uint32(c.args[1]), uint32(c.args[2])
		var flag *bool
		var apply func(Client, bool) error
		switch {
		case level == ipprotoTCP && option == tcpNoDelay:
			flag, apply = &s.noDelay, Client.SetNoDelay
		case level == solSocket && option == soKeepAlive:
			flag, apply = &s.keepAlive, Client.SetKeepAlive
		default:
			return t.socketCall(c), nil
		}
		var raw [4]byte
		if c.number == sysGetsockopt {
			if *flag {
				raw[0] = 1
			}
			return t.socketResult(c.args[3], c.args[4], raw[:], false), nil
		}
		if int32(c.args[4]) < 4 {
			return einval, nil
		}
		if t.Memory.Read(c.args[3], raw[:]) != nil {
			return efault, nil
		}
		enabled := raw != [4]byte{}
		if s.host != nil {
			if err := apply(s.host, enabled); err != nil {
				return 0, err
			}
		}
		*flag = enabled
		return 0, nil
	}
	return t.socketCall(c), nil
}

func (t *Task) readHost(f *openFile, addr, count uint64) (int64, error) {
	if count == 0 {
		return 0, nil
	}
	conn := f.stream.host
	if !conn.Ready() && f.flags&nonblockFlag != 0 {
		f.drained(in)
		return eagain, nil
	}
	size := t.Memory.WritablePrefix(addr, int(min(count, uint64(len(t.buf)))))
	if size == 0 {
		return efault, nil
	}
	n, err := conn.Read(t.buf[:size])
	if err == errPrivateReset {
		return econnreset, nil
	}
	if err != nil && err != io.EOF {
		return 0, fmt.Errorf("read published connection: %w", err)
	}
	if n == 0 {
		return 0, nil
	}
	if !conn.Ready() {
		f.drained(in)
	}
	return int64(n), t.Memory.Write(addr, t.buf[:n])
}

// 进程退出或发生执行故障时回收仍打开的宿主资源。
func (t *Task) CloseDescriptors() {
	for fd, entry := range t.fds {
		if entry.openFile != nil {
			t.close(uint32(fd))
		}
	}
}
