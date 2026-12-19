package runner

import (
	"fmt"
	"io"
	"net"
	"time"

	"github.com/Sanjeever/lxnt/internal/linux"
)

type PortMapping struct {
	Host, Guest uint16
	Ready       io.Writer
}

// 通知只用于唤醒调度器。就绪状态保留在各自的有界队列中。
type notification chan struct{}

func (n notification) signal() {
	select {
	case n <- struct{}{}:
	default:
	}
}

func (p PortMapping) ingress(cancel <-chan struct{}) *linux.Ingress {
	notify := make(notification, 1)
	return &linux.Ingress{GuestPort: p.Guest, Notify: notify, Listen: func() (linux.Listener, error) {
		return p.listen(cancel, notify)
	}}
}

func (p PortMapping) listen(cancel <-chan struct{}, notify notification) (linux.Listener, error) {
	ln, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: int(p.Host)})
	if err != nil {
		return nil, err
	}
	if p.Ready != nil {
		if _, err := fmt.Fprintln(p.Ready, ln.Addr()); err != nil {
			ln.Close()
			return nil, err
		}
	}
	l := &listener{TCPListener: ln, notify: notify, queue: make(chan accepted, 1), stop: make(chan struct{}), cancel: cancel}
	go l.receive()
	return l, nil
}

type accepted struct {
	conn *net.TCPConn
	err  error
}

type listener struct {
	*net.TCPListener
	notify notification
	queue  chan accepted
	stop   chan struct{}
	cancel <-chan struct{}
}

func (l *listener) receive() {
	defer close(l.queue)
	for {
		conn, err := l.AcceptTCP()
		select {
		case l.queue <- accepted{conn, err}:
			l.notify.signal()
		case <-l.stop:
			if conn != nil {
				conn.Close()
			}
			return
		}
		if err != nil {
			return
		}
	}
}

func (l *listener) Ready() bool { return len(l.queue) > 0 }

func (l *listener) Accept() (linux.Client, uint16, error) {
	a := <-l.queue
	if a.err != nil {
		return nil, 0, a.err
	}
	c := &client{TCPConn: a.conn, notify: l.notify, queue: make(chan packet, 1), stop: make(chan struct{}), cancel: l.cancel}
	go c.receive()
	return c, uint16(c.RemoteAddr().(*net.TCPAddr).Port), nil
}

func (l *listener) Close() error {
	close(l.stop)
	err := l.TCPListener.Close()
	for a := range l.queue {
		if a.conn != nil {
			a.conn.Close()
		}
	}
	return err
}

type packet struct {
	data []byte
	err  error
}

type client struct {
	*net.TCPConn
	notify  notification
	queue   chan packet
	stop    chan struct{}
	cancel  <-chan struct{}
	current packet
}

func (c *client) receive() {
	defer close(c.queue)
	for {
		b := make([]byte, 16<<10)
		n, err := c.TCPConn.Read(b)
		select {
		case c.queue <- packet{b[:n], err}:
			c.notify.signal()
		case <-c.stop:
			return
		}
		if err != nil {
			return
		}
	}
}

func (c *client) Ready() bool {
	return len(c.current.data) != 0 || c.current.err != nil || len(c.queue) > 0
}

func (c *client) Read(dst []byte) (int, error) {
	if len(c.current.data) == 0 && c.current.err == nil {
		select {
		case c.current = <-c.queue:
		case <-c.cancel:
			return 0, linux.ErrStopped
		case <-time.After(30 * time.Second):
			return 0, fmt.Errorf("published connection read timed out")
		}
	}
	if len(c.current.data) == 0 {
		return 0, c.current.err
	}
	n := copy(dst, c.current.data)
	c.current.data = c.current.data[n:]
	return n, nil
}

func (c *client) Write(src []byte) (int, error) {
	if err := c.SetWriteDeadline(time.Now().Add(30 * time.Second)); err != nil {
		return 0, err
	}
	return c.TCPConn.Write(src)
}

func (c *client) Close() error {
	close(c.stop)
	err := c.TCPConn.Close()
	for range c.queue {
	}
	return err
}
