package main

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Sanjeever/lxnt/internal/dockerapi"
	"github.com/Sanjeever/lxnt/internal/runner"
)

type apiOptions struct {
	pipe          bool
	port          uint16
	state         string
	image, layout string
	pull          dockerapi.PullOptions // 该管道的镜像和挂载权限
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
	if opt.pipe && len(args) >= 4 && args[0] == "--instructions" {
		n, err := strconv.ParseUint(args[1], 10, 64)
		if err != nil || n == 0 || n > runner.MaxImageInstructions {
			return opt, false
		}
		opt.pull.Instructions = n
		args = args[2:]
	}
	if opt.pipe && len(args) >= 4 && args[0] == "--forks" {
		n, err := strconv.ParseUint(args[1], 10, 32)
		if err != nil || n == 0 || n > runner.MaxForkBudget {
			return opt, false
		}
		opt.pull.Forks = int32(n)
		args = args[2:]
	}
	if opt.pipe && len(args) >= 4 && args[0] == "--threads" {
		n, err := strconv.ParseUint(args[1], 10, 32)
		if err != nil || n == 0 || n > runner.MaxThreads {
			return opt, false
		}
		opt.pull.Threads = int(n)
		args = args[2:]
	}
	if opt.pipe && len(args) >= 4 && args[0] == "--dynamic-mib" {
		n, err := strconv.ParseUint(args[1], 10, 32)
		if err != nil || n == 0 || n > runner.MaxDynamicMiB {
			return opt, false
		}
		opt.pull.DynamicMiB = int(n)
		args = args[2:]
	}
	if opt.pipe && len(args) >= 4 && args[0] == "--writable-mib" {
		n, err := strconv.ParseUint(args[1], 10, 32)
		if err != nil || n == 0 || n > runner.MaxWritableMiB {
			return opt, false
		}
		opt.pull.WritableMiB = int(n)
		args = args[2:]
	}
	if opt.pipe && len(args) >= 4 && args[0] == "--cpu-vendor" && args[1] == "intel" {
		opt.pull.IntelVendor = true
		args = args[2:]
	}
	if opt.pipe && len(args) >= 4 && args[0] == "--cpu-level" && args[1] == "x86-64-v2" {
		opt.pull.X86V2 = true
		args = args[2:]
	}
	if opt.pipe && len(args) >= 3 && args[0] == "--large-images" {
		opt.pull.LargeImages = true
		args = args[1:]
	}
	if opt.pipe && len(args) >= 3 && args[0] == "--allow-image-search" {
		opt.pull.ImageSearch = true
		args = args[1:]
	}
	for opt.pipe && len(args) >= 4 && args[0] == "--allow-env" && args[1] != "" {
		opt.pull.AllowEnv = append(opt.pull.AllowEnv, args[1])
		args = args[2:]
	}
	if opt.pipe && len(args) >= 5 && args[0] == "--forward" && args[1] != "" {
		host, guest, ok := strings.Cut(args[2], ":")
		h, herr := strconv.ParseUint(host, 10, 16)
		g, gerr := strconv.ParseUint(guest, 10, 16)
		if !ok || herr != nil || gerr != nil || h == 0 || g == 0 {
			return opt, false
		}
		opt.pull.Forward = dockerapi.LoopbackForward{Image: args[1], Host: uint16(h), Guest: uint16(g)}
		args = args[3:]
	}
	if opt.pipe && len(args) >= 4 && args[0] == "--volume-root" && args[1] != "" {
		opt.pull.VolumeRoot = args[1]
		args = args[2:]
		if len(args) >= 4 && args[0] == "--volume-count" {
			n, err := strconv.ParseUint(args[1], 10, 32)
			if err != nil || n == 0 || n > 2 {
				return opt, false
			}
			opt.pull.VolumeCount = int(n)
			args = args[2:]
		}
		if len(args) >= 4 && args[0] == "--volume-entries" {
			n, err := strconv.ParseUint(args[1], 10, 32)
			if err != nil || n == 0 || n > runner.MaxVolumeEntries {
				return opt, false
			}
			opt.pull.VolumeItems = int(n)
			args = args[2:]
		}
	}
	if opt.pipe && len(args) >= 5 && args[0] == "--allow-bind" && args[1] != "" && args[2] != "" {
		opt.pull.BindFile, opt.pull.BindTarget = args[1], args[2]
		args = args[3:]
	}
	if opt.pipe && len(args) >= 2 && args[0] == "--allow-pull" {
		opt.pull.Allowed = args[1:]
		return opt, true
	}
	return opt, len(args) == 0
}

func serveAPI(opt apiOptions, ready io.Writer) error {
	var handler http.Handler
	var err error
	if opt.pipe && opt.state == "" {
		handler, err = dockerapi.Session(opt.image, opt.layout, opt.pull)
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
	if len(opt.pull.Allowed) != 0 {
		server.WriteTimeout = 130 * time.Second
	}
	return server.Serve(ln)
}
