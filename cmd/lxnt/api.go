package main

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/Sanjeever/lxnt/internal/dockerapi"
)

type apiOptions struct {
	pipe          bool
	port          uint16
	state         string
	image, layout string
	allowed       []string // 允许此管道按摘要拉取的镜像
	volumeRoot    string   // API 创建私有卷的宿主目录
}

func parseAPI(args []string) (apiOptions, bool) {
	var opt apiOptions
	switch {
	case len(args) >= 1 && args[0] == "--pipe":
		opt.pipe = true
		args = args[1:]
	case len(args) >= 2 && args[0] == "--listen":
		port, err := strconv.ParseUint(args[1], 10, 16)
		if err != nil {
			return opt, false
		}
		opt.port = uint16(port)
		args = args[2:]
	default:
		return opt, false
	}
	if len(args) == 2 && args[0] == "--state" && args[1] != "" {
		opt.state = args[1]
		return opt, true
	}
	if opt.pipe && len(args) == 3 && args[0] == "--image" && args[1] != "" && args[2] != "" {
		opt.image, opt.layout = args[1], args[2]
		return opt, true
	}
	if opt.pipe && len(args) >= 4 && args[0] == "--volume-root" && args[1] != "" && args[2] == "--allow-pull" {
		opt.volumeRoot = args[1]
		args = args[2:]
	}
	if opt.pipe && len(args) >= 2 && args[0] == "--allow-pull" {
		opt.allowed = args[1:]
		return opt, true
	}
	return opt, len(args) == 0
}

func serveAPI(opt apiOptions, ready io.Writer) error {
	var handler http.Handler
	var err error
	if opt.pipe && opt.state == "" {
		handler, err = dockerapi.Session(opt.image, opt.layout, opt.volumeRoot, opt.allowed...)
	} else {
		handler, err = dockerapi.Handler(opt.state)
	}
	if err != nil {
		return err
	}
	var ln net.Listener
	var endpoint string
	if opt.pipe {
		ln, endpoint, err = listenPipe()
	} else {
		ln, err = net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: int(opt.port)})
		if err == nil {
			endpoint = "tcp://" + ln.Addr().String()
		}
	}
	if err != nil {
		return err
	}
	defer ln.Close()
	if _, err := fmt.Fprintln(ready, endpoint); err != nil {
		return err
	}
	server := http.Server{
		Handler: handler, ReadHeaderTimeout: 5 * time.Second,
		WriteTimeout: 10 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 32 << 10,
	}
	if len(opt.allowed) != 0 {
		server.WriteTimeout = 130 * time.Second
	}
	return server.Serve(ln)
}
