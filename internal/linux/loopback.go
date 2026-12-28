package linux

import "errors"

// 待接收连接也可能已缓冲数据。队列上限由每次执行共享。
const maxPending = 128

func (t *Task) listen(s *tcpStream, backlog int32) int64 {
	if s.peer != 0 {
		return einval
	}
	if s.port == 0 {
		return enosys
	}
	for _, other := range t.ports[s.port] {
		if other != s && other.backlog != 0 {
			return eaddrinuse
		}
	}
	s.backlog = min(int(uint32(backlog))+1, maxPending)
	return 0
}

func (t *Task) connect(f *openFile, addr uint64, size int32) int64 {
	ip, port, errno := t.ipv4Address(addr, size)
	if errno != 0 {
		return errno
	}
	client := f.stream
	if client.peer != 0 || client.backlog != 0 {
		return eisconn
	}
	if ip != loopback {
		if t.Ingress == nil || t.Ingress.endpoint == nil || ip>>24 != 10 {
			return eaddrnotavail
		}
		if client.port == 0 {
			if errno := t.reservePort(client, 0); errno != 0 {
				return errno
			}
		}
		conn := t.Ingress.endpoint.connect(ip, port, client.port, t.Stop)
		if conn == nil {
			return econnrefused
		}
		client.host, client.peer = conn, port
		return 0
	}
	if f.flags&sockNonblock != 0 {
		return enosys
	}
	for _, listener := range t.ports[port] {
		if listener.backlog == 0 {
			continue
		}
		if len(listener.queue) >= listener.backlog || t.pending >= maxPending {
			return enosys
		}
		if client.port == 0 {
			if errno := t.reservePort(client, 0); errno != 0 {
				return errno
			}
		}
		client.peer = port
		client.rx = &pipe{readers: 1, writers: 1}
		client.tx = &pipe{readers: 1, writers: 1}
		server := &tcpStream{port: port, peer: client.port, rx: client.tx, tx: client.rx, reuseAddr: listener.reuseAddr, noDelay: listener.noDelay, keepAlive: listener.keepAlive, mapped: listener.mapped}
		listener.queue = append(listener.queue, server)
		t.pending++
		return 0
	}
	return econnrefused
}

func (t *Task) accept(f *openFile, addr, length uint64, flags uint32) int64 {
	s := f.stream
	if flags&^(sockCloexec|sockNonblock) != 0 || s.backlog == 0 {
		return einval
	}
	if len(s.queue) == 0 {
		if f.flags&sockNonblock != 0 {
			return eagain
		}
		return enosys
	}
	peer := s.queue[0]
	fd := t.install(0, &openFile{kind: socketFD, flags: 2 | flags&sockNonblock, stream: peer}, flags&sockCloexec != 0)
	if fd < 0 {
		return fd
	}
	if peer.unix == nil {
		// 已接收端仍持有本地端口，即使随后关闭监听描述符。
		peer.root = t.guestRoot
		t.ports[peer.port] = append(t.ports[peer.port], peer)
	}
	s.queue[0] = nil
	s.queue = s.queue[1:]
	t.pending--
	if addr != 0 {
		var errno int64
		if peer.unix != nil {
			errno = t.unixAddress(peer.unix.peer, addr, length)
		} else {
			errno = t.streamAddress(peer, peer.peerAddress(), peer.peer, addr, length)
		}
		if errno != 0 {
			t.close(uint32(fd))
			return errno
		}
	}
	return fd
}

func (t *Task) writeStream(f *openFile, vectors []buffer) (int64, error) {
	p := f.stream.tx
	if p == nil {
		return enotconn, nil
	}
	var written int64
	for _, v := range vectors {
		if v.size == 0 {
			continue
		}
		if p.writers == 0 || p.readers == 0 {
			return 0, errors.New("guest socket write requires SIGPIPE delivery")
		}
		n := min(v.size, uint64(pipeCapacity-p.data.Len()))
		if n == 0 {
			if written != 0 {
				break
			}
			if f.flags&sockNonblock != 0 {
				return eagain, nil
			}
			return 0, errors.New("guest socket write would block")
		}
		p.data.Grow(int(n))
		b := p.data.AvailableBuffer()[:n]
		if err := t.Memory.Read(v.addr, b); err != nil {
			if written != 0 {
				break
			}
			return efault, nil
		}
		p.data.Write(b)
		if p.data.Len() == pipeCapacity {
			f.drained(out)
		}
		p.notifyInput()
		written += int64(n)
		if n < v.size {
			break
		}
	}
	return written, nil
}

func (s *tcpStream) events(events uint16) uint16 {
	if s.backlog != 0 {
		if len(s.queue) > 0 || s.listener != nil && s.listener.Ready() {
			return events & in
		}
		return 0
	}
	if s.host != nil {
		ready := events & out
		if stream, ok := s.host.(*privateStream); ok && stream.pendingReset(false) {
			ready |= pollErr
		}
		if s.host.Ready() {
			ready |= events & in
		}
		return ready
	}
	if s.rx == nil {
		return events&out | hup
	}
	var ready uint16
	if s.rx.reset {
		ready |= pollErr
	}
	if s.rx.data.Len() > 0 || s.rx.writers == 0 {
		ready |= events & in
	}
	if s.rx.writers == 0 {
		ready |= events & 0x2000 // POLLRDHUP
		if s.tx.writers == 0 {
			ready |= hup
		}
	}
	if s.tx.data.Len() < pipeCapacity || s.tx.writers == 0 {
		ready |= events & out
	}
	return ready
}
