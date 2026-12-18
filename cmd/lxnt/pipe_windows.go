package main

import (
	"crypto/rand"
	"encoding/hex"
	"net"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
)

func listenPipe() (net.Listener, string, error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, "", err
	}
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return nil, "", err
	}
	name := "lxnt-" + hex.EncodeToString(id[:])
	// 使用受保护的 DACL，授权启动进程的用户。go-winio 拒绝远程客户端。
	ln, err := winio.ListenPipe("\\\\.\\pipe\\"+name, &winio.PipeConfig{
		// Docker 在结束 stdin 时调用 CloseWrite，仍须继续接收两路输出。
		MessageMode:        true,
		SecurityDescriptor: "D:P(A;;GA;;;" + user.User.Sid.String() + ")",
	})
	if err != nil {
		return nil, "", err
	}
	return ln, "npipe:////./pipe/" + name, nil
}
