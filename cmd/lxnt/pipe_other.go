//go:build !windows

package main

import (
	"errors"
	"net"
)

func listenPipe() (net.Listener, string, error) {
	return nil, "", errors.New("--pipe requires Windows")
}
