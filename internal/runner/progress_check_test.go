//go:build lxntcheck

package runner

import (
	"errors"
	"io"
	"testing"

	"github.com/Sanjeever/lxnt/internal/cpu"
	"github.com/Sanjeever/lxnt/internal/linux"
)

func TestRunProgress(t *testing.T) {
	machine := cpu.New(nil, 0, 0, 123)
	task := linux.NewTask(nil, io.Discard, io.Discard)
	task.VolumeDir = "data"
	failure := errors.New("save failed")
	calls := 0
	task.SyncVolume = func(files []linux.File) error {
		calls++
		if len(files) != 1 || files[0].Name != "data/file" {
			t.Fatal("changed volume contents")
		}
		return failure
	}
	var p runProgress
	for _, enabled := range []string{"", "1"} {
		t.Setenv("LXNT_CHECK_PROGRESS", enabled)
		p.start(machine, task)
		if err := task.SyncVolume([]linux.File{{Name: "data/file"}}); err != failure {
			t.Fatal("lost save error")
		}
		if enabled == "" && p.budget != 0 {
			t.Fatal("enabled without request")
		}
	}
	if calls != 2 || p.saves != 1 || p.budget != 123 || p.volume != "data" {
		t.Fatalf("calls=%d progress=%+v", calls, p)
	}
}
