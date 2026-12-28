package runner

import (
	"bytes"
	"encoding/binary"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/Sanjeever/lxnt/internal/cpu"
	"github.com/Sanjeever/lxnt/internal/linux"
	"github.com/Sanjeever/lxnt/internal/loader"
)

func TestPrivateLoopbackForward(t *testing.T) {
	n := new(linux.Network)
	server, peer := n.Attach(), n.Attach()
	ingress := server.Ingress()
	var ready bytes.Buffer
	p := PortMapping{Guest: 18080, Ready: &ready}
	ln, err := p.listen(nil, ingress.Notify)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	ingress.GuestPort, ingress.Forward = p.Guest, ln
	mem := new(loader.Memory)
	addr, ok := mem.MapAnonymous(0, 4096, true, true, false)
	if !ok {
		t.Fatal("map socket address")
	}
	srv, client := linux.NewTask(mem, io.Discard, io.Discard), linux.NewTask(mem, io.Discard, io.Discard)
	srv.Ingress, client.Ingress = ingress, peer.Ingress()
	defer srv.CloseDescriptors()
	defer client.CloseDescriptors()
	call := func(task *linux.Task, nr, a, b, c uint64, want int64) {
		t.Helper()
		r := cpu.Registers{cpu.RAX: nr, cpu.RDI: a, cpu.RSI: b, cpu.RDX: c}
		if _, _, err := task.Handle(&r); err != nil || int64(r[cpu.RAX]) != want {
			t.Fatalf("syscall %d = %d %v, want %d", nr, int64(r[cpu.RAX]), err, want)
		}
	}
	sa := [16]byte{2}
	binary.BigEndian.PutUint16(sa[2:], p.Guest)
	if err := mem.Write(addr, sa[:]); err != nil {
		t.Fatal(err)
	}
	call(srv, 41, 2, 1, 0, 3)
	call(srv, 49, 3, addr, 16, 0)
	call(srv, 50, 3, 4, 0, 0)
	target := strings.TrimSpace(ready.String())
	if !strings.HasPrefix(target, "127.0.0.1:") {
		t.Fatalf("unexpected address %s", target)
	}
	accept := cpu.Registers{cpu.RAX: 43, cpu.RDI: 3}
	if _, _, err := srv.Handle(&accept); err != nil {
		t.Fatal(err)
	}
	if tid, _, err := srv.PollThread(); err != nil || tid != 0 {
		t.Fatalf("accept before host connect: %d %v", tid, err)
	}
	host, err := net.DialTimeout("tcp4", target, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer host.Close()
	select {
	case <-ingress.Notify:
	case <-time.After(2 * time.Second):
		t.Fatal("missed host notification")
	}
	if tid, _, err := srv.PollThread(); err != nil || tid != 1 || accept[cpu.RAX] != 4 {
		t.Fatalf("accept after host connect: %d %v %d", tid, err, accept[cpu.RAX])
	}
	copy(sa[4:], net.ParseIP(server.Address()).To4())
	if err := mem.Write(addr, sa[:]); err != nil {
		t.Fatal(err)
	}
	call(client, 41, 2, 1, 0, 3)
	call(client, 42, 3, addr, 16, 0)
	call(srv, 43, 3, 0, 0, 5)
	call(srv, 1, 4, addr, 2, 2)
	if err := host.SetReadDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatal(err)
	}
	var buf [2]byte
	if _, err := io.ReadFull(host, buf[:]); err != nil || buf != [2]byte{2, 0} {
		t.Fatalf("forwarded data %v %v", buf, err)
	}
	call(srv, 1, 5, addr, 2, 2)
	call(client, 0, 3, addr, 2, 2)
}

func TestPortClose(t *testing.T) {
	var ready bytes.Buffer
	p := PortMapping{Guest: 16379, Ready: &ready}
	ingress := p.ingress(nil)
	l, err := ingress.Listen()
	if err != nil {
		t.Fatal(err)
	}
	addr := strings.TrimSpace(ready.String())
	if !strings.HasPrefix(addr, "127.0.0.1:") {
		l.Close()
		t.Fatalf("unexpected mapping %s", addr)
	}
	conn, err := net.DialTimeout("tcp4", addr, time.Second)
	if err != nil {
		l.Close()
		t.Fatal(err)
	}
	defer conn.Close()
	select {
	case <-ingress.Notify:
	case <-time.After(2 * time.Second):
		l.Close()
		t.Fatal("missing notification")
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	if err := conn.SetReadDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if n, err := conn.Read(make([]byte, 1)); n != 0 || err != io.EOF {
		t.Fatalf("queued client: %d %v", n, err)
	}
	ln, err := net.Listen("tcp4", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	p.Host = uint16(ln.Addr().(*net.TCPAddr).Port)
	if other, err := p.ingress(nil).Listen(); err == nil {
		other.Close()
		t.Fatal("published occupied port")
	}
}

func TestStopPublishedRead(t *testing.T) {
	stop := make(chan struct{})
	var ready bytes.Buffer
	ingress := (PortMapping{Guest: 80, Ready: &ready}).ingress(stop)
	l, err := ingress.Listen()
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	conn, err := net.DialTimeout("tcp4", strings.TrimSpace(ready.String()), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	client, _, err := l.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	close(stop)
	if n, err := client.Read(make([]byte, 1)); n != 0 || err != linux.ErrStopped {
		t.Fatalf("read after stop: %d, %v", n, err)
	}
}
