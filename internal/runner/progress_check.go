//go:build lxntcheck

package runner

import (
	"fmt"
	"os"
	"time"

	"github.com/Sanjeever/lxnt/internal/cpu"
	"github.com/Sanjeever/lxnt/internal/linux"
)

// 同一进程树串行执行，共用指令预算和卷保存回调。仅计量来宾显式同步。
type runProgress struct {
	started time.Time
	volume  string
	budget  uint64
	last    uint64
	saves   uint64
	saving  time.Duration
}

func (p *runProgress) start(c *cpu.CPU, task *linux.Task) {
	save := task.SyncVolume
	if save == nil || os.Getenv("LXNT_CHECK_PROGRESS") != "1" {
		return
	}
	p.volume = task.VolumeDir
	p.budget = c.Remaining()
	p.started = time.Now()
	task.SyncVolume = func(files []linux.File) error {
		start := time.Now()
		err := save(files)
		p.saving += time.Since(start)
		p.saves++
		return err
	}
}

func (p *runProgress) sample(c *cpu.CPU) {
	if p.budget == 0 {
		return
	}
	used := p.budget - c.Remaining()
	if used-p.last < 100_000_000 {
		return
	}
	p.last = used
	fmt.Fprintf(os.Stderr, "lxnt volume=%q instructions=%d elapsed_ms=%d saves=%d save_ms=%d\n",
		p.volume, used, time.Since(p.started).Milliseconds(), p.saves, p.saving.Milliseconds())
}
