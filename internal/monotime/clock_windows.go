package monotime

import (
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	kernel32  = windows.NewLazySystemDLL("kernel32.dll")
	counter   = kernel32.NewProc("QueryPerformanceCounter")
	frequency = query(kernel32.NewProc("QueryPerformanceFrequency"))
	origin    = query(counter)
)

func query(proc *windows.LazyProc) int64 {
	var value int64
	if ok, _, err := proc.Call(uintptr(unsafe.Pointer(&value))); ok == 0 {
		panic(err)
	}
	return value
}

// Now 返回从固定起点经过的单调时间。Windows 的普通中断时钟可能在多次系统调用间保持不变。
func Now() time.Duration {
	ticks := query(counter) - origin
	return time.Duration(ticks/frequency)*time.Second + time.Duration(ticks%frequency)*time.Second/time.Duration(frequency)
}
