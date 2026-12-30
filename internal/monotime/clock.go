//go:build !windows

package monotime

import "time"

var origin = time.Now()

// Now 返回从固定起点经过的单调时间。
func Now() time.Duration { return time.Since(origin) }
