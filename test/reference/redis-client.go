// 宿主客户端在两端使用相同的连接、命令和原始 RESP 回复。
package main

import (
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"time"
)

func main() {
	switch os.Args[1] {
	case "save":
		exchange("SET lxnt-key LXNT", "+OK\r\n")
		exchange("GET lxnt-key", "$4\r\nLXNT\r\n")
		exchange("SAVE", "+OK\r\n")
		exchange("SET lxnt-key unsaved", "+OK\r\n")
	case "recover":
		exchange("GET lxnt-key", "$4\r\nLXNT\r\n")
	default:
		log.Fatal("expected save or recover")
	}
	exchange("SHUTDOWN NOSAVE", "")
}

func exchange(command, want string) {
	conn, err := net.DialTimeout("tcp4", "127.0.0.1:16379", 3*time.Second)
	if err != nil {
		log.Fatal(err)
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
		log.Fatal(err)
	}
	if _, err := io.WriteString(conn, command+"\r\n"); err != nil {
		log.Fatal(err)
	}
	reply := make([]byte, len(want))
	if want == "" {
		reply, err = io.ReadAll(io.LimitReader(conn, 4096))
	} else {
		_, err = io.ReadFull(conn, reply)
	}
	fmt.Printf("%s -> %q\n", command, reply)
	if err != nil || string(reply) != want {
		log.Fatalf("expected %q, error %v", want, err)
	}
}
