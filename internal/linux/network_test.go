package linux

import (
	"encoding/binary"
	"errors"
	"io"
	"testing"

	"github.com/Sanjeever/lxnt/internal/cpu"
)

func TestPrivateNetwork(t *testing.T) {
	n := new(Network)
	server, client := n.Attach(), n.Attach()
	l, err := server.listen(80, 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	other := new(Network).Attach()
	if other.connect(server.ip, 80, 2000, nil) != nil || client.connect(server.ip, 81, 2000, nil) != nil {
		t.Fatal("connected outside the selected network or port")
	}
	c := client.connect(server.ip, 80, 2000, nil)
	if c == nil || client.connect(server.ip, 80, 2001, nil) != nil || !l.Ready() {
		t.Fatal("listener backlog")
	}
	peer, port, err := l.Accept()
	if err != nil || port != 2000 || l.Ready() || n.pending != 0 {
		t.Fatalf("accept: %d %v", port, err)
	}
	defer peer.Close()
	defer c.Close()
	if _, err := c.Write([]byte("test")); err != nil || c.CloseWrite() != nil {
		t.Fatal("send request")
	}
	if got, err := io.ReadAll(peer); err != nil || string(got) != "test" {
		t.Fatalf("request %q %v", got, err)
	}
	if _, err := peer.Write([]byte("ok")); err != nil || peer.CloseWrite() != nil {
		t.Fatal("send response")
	}
	if got, err := io.ReadAll(c); err != nil || string(got) != "ok" {
		t.Fatalf("response %q %v", got, err)
	}
	pending := client.connect(server.ip, 80, 2002, nil)
	if pending == nil || l.Close() != nil || !pending.Ready() || n.pending != 0 || client.connect(server.ip, 80, 2003, nil) != nil {
		t.Fatal("listener cleanup")
	}
	if _, err := pending.Write([]byte("x")); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatal("wrote to closed listener")
	}
}

func TestPrivatePollAndReadv(t *testing.T) {
	n := new(Network)
	server, client := n.Attach(), n.Attach()
	l, err := server.listen(80, 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	mem := make(data, 128)
	task := NewTask(mem, io.Discard, io.Discard)
	task.Ingress = client.Ingress()
	defer task.CloseDescriptors()
	if task.socket(afInet, sockStream, 0) != 3 {
		t.Fatal("socket")
	}
	mem[0] = afInet
	binary.BigEndian.PutUint16(mem[2:], 80)
	binary.BigEndian.PutUint32(mem[4:], 0x08080808)
	f := task.fds[3].openFile
	if task.connect(f, 0, 16) != eaddrnotavail {
		t.Fatal("accepted external address")
	}
	binary.BigEndian.PutUint32(mem[4:], server.ip)
	if task.connect(f, 0, 16) != 0 {
		t.Fatal("private connect")
	}
	peer, _, err := l.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()
	mem[16], mem[20] = 3, 1
	r := cpu.Registers{cpu.RAX: sysPoll, cpu.RDI: 16, cpu.RSI: 1, cpu.RDX: 1000}
	if _, _, err := task.Handle(&r); err != nil || task.pollWait == nil {
		t.Fatal("poll did not wait")
	}
	if _, err := peer.Write([]byte("response")); err != nil {
		t.Fatal(err)
	}
	if id, err := task.NextThread(); err != nil || id != 1 || r[cpu.RAX] != 1 || mem[22] != 1 {
		t.Fatal("poll wake")
	}
	mem[32], mem[40], mem[48], mem[56] = 72, 2, 96, 8
	if got, err := task.readv(3, 32, 2); err != nil || got != 8 || string(mem[72:74]) != "re" || string(mem[96:102]) != "sponse" {
		t.Fatalf("readv: %d %v", got, err)
	}
	if _, err := peer.Write(make([]byte, pipeCapacity+1)); err == nil {
		t.Fatal("unbounded private stream")
	}
}

func TestPrivateHosts(t *testing.T) {
	image := []File{{Name: "etc", Directory: true}, {Name: "etc/hosts", Data: []byte("old")}}
	files, err := MountHosts(image, "10.0.0.1 web\n")
	if err != nil || string(files[1].Data) != "10.0.0.1 web\n" || files[1].Mode != 0444 || string(image[1].Data) != "old" {
		t.Fatal("private hosts snapshot")
	}
	image[1].Link = "/tmp/other"
	if _, err := MountHosts(image, ""); err == nil {
		t.Fatal("replaced symlink")
	}
}
