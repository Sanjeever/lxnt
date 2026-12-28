//go:build !lxntcheck

package runner

import (
	"github.com/Sanjeever/lxnt/internal/cpu"
	"github.com/Sanjeever/lxnt/internal/linux"
)

// 普通构建不采样。内联后调度循环中不保留计数或时钟读取。
type runProgress struct{}

func (*runProgress) start(*cpu.CPU, *linux.Task) {}
func (*runProgress) sample(*cpu.CPU)             {}
