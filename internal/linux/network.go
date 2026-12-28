package linux

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"net/netip"
	"slices"
	"sync"
	"time"
)

// MountHosts 在容器自己的文件表内安装名称快照，不写入镜像或宿主。
func MountHosts(files []File, hosts string) ([]File, error) {
	dir := findNode(files, "etc")
	if dir == 0 || !files[dir-1].Directory {
		return nil, errors.New("missing guest /etc directory")
	}
	root := slices.Clone(files)
	f := File{Name: "etc/hosts", Data: []byte(hosts), Mode: 0444, Owner: &Owner{}}
	if node := findNode(root, f.Name); node != 0 {
		old := root[node-1]
		if !old.CanMountOver() {
			return nil, errors.New("invalid guest hosts file")
		}
		root[node-1] = f
		return root, nil
	}
	if len(root) >= FileLimit(root) {
		return nil, errors.New("no guest file slot for /etc/hosts")
	}
	return append(root, f), nil
}

// Network 只连接同一会话里的来宾，地址和端口从不传给宿主网络。
type Network struct {
	mu        sync.Mutex                  // 保护地址分配、监听器和待接收队列
	next      uint32                      // 会话内递增的地址序号
	pending   int                         // 所有私有监听器尚未接收的连接数
	listeners map[uint64]*privateListener // 以 IPv4 地址和端口组成的键索引
}

type Endpoint struct {
	network *Network      // 所属的私有网络
	ip      uint32        // 来宾 IPv4 地址
	notify  chan struct{} // 通知本容器的调度器
}

func (n *Network) Attach() *Endpoint {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.next >= 0xfffffe {
		return nil
	}
	if n.listeners == nil {
		n.listeners = make(map[uint64]*privateListener)
	}
	n.next++
	return &Endpoint{n, 0x0a000000 + n.next, make(chan struct{}, 1)}
}

func (e *Endpoint) Address() string {
	var b [4]byte
	binary.BigEndian.PutUint32(b[:], e.ip)
	return netip.AddrFrom4(b).String()
}

func (e *Endpoint) signal() {
	select {
	case e.notify <- struct{}{}:
	default:
	}
}

func (e *Endpoint) Ingress() *Ingress {
	return &Ingress{Notify: e.notify, endpoint: e}
}

type privateListener struct {
	forward  Listener            // 生命周期由宿主管理的回环入口
	endpoint *Endpoint           // 监听方及其调度器
	key      uint64              // 绑定的地址及端口
	pending  chan *privateStream // 受监听队列上限约束的连接
	stop     <-chan struct{}     // 监听方执行取消通知
}

func (e *Endpoint) listen(port uint16, backlog int, stop <-chan struct{}) (*privateListener, error) {
	n := e.network
	n.mu.Lock()
	defer n.mu.Unlock()
	key := uint64(e.ip)<<16 | uint64(port)
	if n.listeners[key] != nil {
		return nil, errors.New("private port in use")
	}
	l := &privateListener{endpoint: e, key: key, pending: make(chan *privateStream, backlog), stop: stop}
	n.listeners[key] = l
	return l, nil
}

func (l *privateListener) Ready() bool {
	return len(l.pending) > 0 || l.forward != nil && l.forward.Ready()
}

func (l *privateListener) Accept() (Client, uint16, error) {
	if len(l.pending) == 0 && l.forward != nil && l.forward.Ready() {
		return l.forward.Accept()
	}
	n := l.endpoint.network
	n.mu.Lock()
	defer n.mu.Unlock()
	if len(l.pending) == 0 {
		return nil, 0, errors.New("no pending private connection")
	}
	c := <-l.pending
	n.pending--
	return c, c.peerPort, nil
}

func (l *privateListener) Close() error {
	n := l.endpoint.network
	n.mu.Lock()
	defer n.mu.Unlock()
	delete(n.listeners, l.key)
	n.pending -= len(l.pending)
	for len(l.pending) > 0 {
		(<-l.pending).Close()
	}
	return nil
}

func (e *Endpoint) connect(ip uint32, port, source uint16, stop <-chan struct{}) *privateStream {
	n := e.network
	n.mu.Lock()
	defer n.mu.Unlock()
	l := n.listeners[uint64(ip)<<16|uint64(port)]
	if l == nil || len(l.pending) == cap(l.pending) || n.pending >= maxPending {
		return nil
	}
	request, response := &streamBuffer{reader: l.endpoint}, &streamBuffer{reader: e}
	l.pending <- &privateStream{rx: request, tx: response, peerIP: e.ip, peerPort: source, stop: l.stop}
	n.pending++
	l.endpoint.signal()
	return &privateStream{rx: response, tx: request, peerIP: ip, peerPort: port, stop: stop}
}

type streamBuffer struct {
	mu     sync.Mutex   // 跨解释器保护缓冲区和关闭状态
	reader *Endpoint    // 接收数据的一方
	data   bytes.Buffer // 尚未消费的字节，上限与来宾管道一致
	closed bool         // 写端已关闭，读完剩余数据后返回 EOF
	reset  bool         // 对端关闭时丢弃了未读数据，由读操作或 SO_ERROR 消费
}

var errPrivateReset = errors.New("private stream reset by peer")

type privateStream struct {
	rx, tx   *streamBuffer   // 两个方向的独立缓冲区
	peerIP   uint32          // 对端来宾地址
	peerPort uint16          // 对端来宾端口
	stop     <-chan struct{} // 当前容器取消信号
}

func (s *privateStream) Ready() bool {
	s.rx.mu.Lock()
	defer s.rx.mu.Unlock()
	return s.rx.closed || s.rx.data.Len() > 0
}

func (s *privateStream) pendingReset(clear bool) bool {
	s.rx.mu.Lock()
	defer s.rx.mu.Unlock()
	reset := s.rx.reset
	if clear {
		s.rx.reset = false
	}
	return reset
}

func (s *privateStream) Read(dst []byte) (int, error) {
	if len(dst) == 0 {
		return 0, nil
	}
	var timeout <-chan time.Time
	for {
		s.rx.mu.Lock()
		if s.rx.data.Len() == 0 && s.rx.reset {
			s.rx.reset = false
			s.rx.mu.Unlock()
			return 0, errPrivateReset
		}
		if s.rx.data.Len() > 0 || s.rx.closed {
			n, err := s.rx.data.Read(dst)
			s.rx.mu.Unlock()
			return n, err
		}
		s.rx.mu.Unlock()
		if timeout == nil {
			timeout = time.After(30 * time.Second)
		}
		select {
		case <-s.stop:
			return 0, ErrStopped
		case <-timeout:
			return 0, errors.New("private connection read timed out")
		case <-s.rx.reader.notify:
		}
	}
}

func (s *privateStream) Write(src []byte) (int, error) {
	s.tx.mu.Lock()
	defer s.tx.mu.Unlock()
	if s.tx.closed {
		return 0, io.ErrClosedPipe
	}
	if len(src) > pipeCapacity-s.tx.data.Len() {
		return 0, errors.New("private connection buffer full")
	}
	n, err := s.tx.data.Write(src)
	s.tx.reader.signal()
	return n, err
}

func (s *privateStream) CloseWrite() error {
	s.tx.mu.Lock()
	s.tx.closed = true
	s.tx.mu.Unlock()
	s.tx.reader.signal()
	return nil
}

func (s *privateStream) Close() error {
	s.rx.mu.Lock()
	unread := s.rx.data.Len() != 0
	s.rx.closed = true
	s.rx.mu.Unlock()
	s.tx.mu.Lock()
	s.tx.reset = unread
	s.tx.closed = true
	s.tx.mu.Unlock()
	s.tx.reader.signal()
	return nil
}

// 内存流立即通知读端，没有 Nagle 延迟。
func (s *privateStream) SetNoDelay(bool) error { return nil }

// 端点在同一进程内，关闭时直接通知对端，无需网络存活探测。
func (s *privateStream) SetKeepAlive(bool) error { return nil }
