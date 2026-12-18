// 宿主客户端在两端使用相同的连接、命令和原始 RESP 回复。
package main

import (
	"bufio"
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
	var reply []byte
	if want == "" {
		reply, err = io.ReadAll(io.LimitReader(conn, 4096))
	} else {
		reader := bufio.NewReader(conn)
		// 错误回复的长度与预期成功回复不同，保留整行诊断。
		if first, _ := reader.Peek(1); len(first) == 1 && first[0] == '-' {
			reply, err = reader.ReadSlice('\n')
		} else {
			reply = make([]byte, len(want))
			var n int
			n, err = io.ReadFull(reader, reply)
			reply = reply[:n]
		}
	}
	fmt.Printf("%s -> %q\n", command, reply)
	if err != nil || string(reply) != want {
		log.Fatalf("expected %q, error %v", want, err)
	}
}
