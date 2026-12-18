package main

import (
	"net"
	"testing"
	"time"
	"unsafe"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
)

func TestPipeAccess(t *testing.T) {
	ln, _, err := listenPipe()
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	accepted := make(chan net.Conn, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			t.Errorf("accept: %v", err)
		}
		accepted <- conn
	}()
	timeout := 5 * time.Second
	client, err := winio.DialPipe(ln.Addr().String(), &timeout)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	server := <-accepted
	if server == nil {
		t.Fatal("missing pipe connection")
	}
	defer server.Close()
	handle := windows.Handle(client.(interface{ Fd() uintptr }).Fd())
	sd, err := windows.GetSecurityInfo(handle, windows.SE_KERNEL_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	acl, _, err := sd.DACL()
	if err != nil || acl == nil || acl.AceCount != 1 {
		t.Fatalf("pipe DACL: %v %v", sd, err)
	}
	var ace *windows.ACCESS_ALLOWED_ACE
	if err := windows.GetAce(acl, 0, &ace); err != nil {
		t.Fatal(err)
	}
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	if ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE ||
		!user.User.Sid.Equals((*windows.SID)(unsafe.Pointer(&ace.SidStart))) {
		t.Fatalf("unexpected pipe access: %v", sd)
	}
}

func TestAPITransport(t *testing.T) {
	for _, args := range [][]string{nil, {"--pipe", "--listen", "0"}, {"--listen", "0", "--pipe"},
		{"--pipe", "--state", ""}, {"--listen", "65536"}, {"--pipe", "other"},
		{"--listen", "0", "--image", "name", "layout"}, {"--pipe", "--image", "name"},
		{"--pipe", "--state", "dir", "--image", "name", "layout"}} {
		if _, ok := parseAPI(args); ok {
			t.Errorf("accepted %q", args)
		}
	}
}
