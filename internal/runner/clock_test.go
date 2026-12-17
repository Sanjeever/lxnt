//go:build !windows

package runner

import "time"

var origin = time.Now()

func benchmarkTime() time.Duration { return time.Since(origin) }
