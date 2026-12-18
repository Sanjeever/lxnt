package main

import (
	"fmt"
	"io"
	"net"
	"time"
)

// 每次显式请求仅接受一个本机连接。来宾通过标准流收发，无法选择宿主监听地址。
func acceptLoopback(port int, ready io.Writer) (*net.TCPConn, error) {
	const timeout = 30 * time.Second
	ln, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port})
	if err != nil {
		return nil, err
	}
	defer ln.Close()
	if err := ln.SetDeadline(time.Now().Add(timeout)); err != nil {
		return nil, err
	}
	if _, err := fmt.Fprintln(ready, ln.Addr()); err != nil {
		return nil, err
	}
	conn, err := ln.AcceptTCP()
	if err != nil {
		return nil, err
	}
	if err := conn.SetDeadline(time.Now().Add(timeout)); err != nil {
		conn.Close()
		return nil, err
	}
	return conn, nil
}
