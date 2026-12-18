package runner

import (
	"bytes"
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

func TestPortClose(t *testing.T) {
	var ready bytes.Buffer
	p := PortMapping{Guest: 16379, Ready: &ready}
	ingress := p.ingress()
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
	if other, err := p.ingress().Listen(); err == nil {
		other.Close()
		t.Fatal("published occupied port")
	}
}
