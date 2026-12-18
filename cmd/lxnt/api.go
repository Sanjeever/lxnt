package main

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"time"

	"github.com/Sanjeever/lxnt/internal/dockerapi"
)

func serveAPI(port uint16, state string, ready io.Writer) error {
	handler, err := dockerapi.Handler(state)
	if err != nil {
		return err
	}
	ln, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: int(port)})
	if err != nil {
		return err
	}
	defer ln.Close()
	if _, err := fmt.Fprintf(ready, "tcp://%s\n", ln.Addr()); err != nil {
		return err
	}
	server := http.Server{
		Handler: handler, ReadHeaderTimeout: 5 * time.Second,
		WriteTimeout: 10 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 32 << 10,
	}
	return server.Serve(ln)
}
