package runner

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Sanjeever/lxnt/internal/monotime"
)

type timedOutput struct {
	start  time.Duration
	first  time.Duration
	output bytes.Buffer
}

func (w *timedOutput) Write(p []byte) (int, error) {
	if w.output.Len() == 0 {
		w.first = monotime.Now() - w.start
	}
	return w.output.Write(p)
}

func BenchmarkHello(b *testing.B) {
	dir, cli := os.Getenv("LXNT_REFERENCE"), os.Getenv("LXNT_CLI")
	if dir == "" || cli == "" {
		b.Skip("set LXNT_REFERENCE and LXNT_CLI")
	}
	path := filepath.Join(dir, "hello")
	b.Run("FirstWrite", func(b *testing.B) {
		samples := make([]time.Duration, b.N)
		b.ResetTimer()
		for i := range samples {
			var out timedOutput
			var stderr bytes.Buffer
			out.start = monotime.Now()
			f, err := os.Open(path)
			if err != nil {
				b.Fatal(err)
			}
			status, err := Exec([]string{path}, Program{ELF: f}, nil, &out, &stderr)
			closeErr := f.Close()
			if err != nil || closeErr != nil || status != 42 || out.output.String() != "LXNT\n" || stderr.String() != "ok\n" {
				b.Fatalf("status %d, stdout %q, stderr %q, exec %v, close %v", status, out.output.Bytes(), stderr.Bytes(), err, closeErr)
			}
			samples[i] = out.first
		}
		reportLatency(b, samples)
	})
	b.Run("Process", func(b *testing.B) {
		samples := make([]time.Duration, b.N)
		b.ResetTimer()
		for i := range samples {
			cmd := exec.Command(cli, "exec", path)
			var out, stderr bytes.Buffer
			cmd.Stdout, cmd.Stderr = &out, &stderr
			start := monotime.Now()
			err := cmd.Run()
			samples[i] = monotime.Now() - start
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != 42 || out.String() != "LXNT\n" || stderr.String() != "ok\n" {
				b.Fatalf("stdout %q, stderr %q, exec %v", out.Bytes(), stderr.Bytes(), err)
			}
		}
		reportLatency(b, samples)
	})
}

func reportLatency(b *testing.B, samples []time.Duration) {
	b.StopTimer()
	if slices.Min(samples) <= 0 {
		b.Fatal("non-positive latency sample")
	}
	// Go 基准测试先单独运行一次，再按指定次数采样。
	if len(samples) == 1 {
		b.Logf("first observation: %v", samples[0])
		return
	}
	slices.Sort(samples)
	b.ReportMetric(float64(samples[(len(samples)-1)/2].Nanoseconds())/1e3, "us/p50")
	b.ReportMetric(float64(samples[(len(samples)*95-1)/100].Nanoseconds())/1e3, "us/p95")
}
