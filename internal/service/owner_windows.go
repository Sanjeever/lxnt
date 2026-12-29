package service

import (
	"errors"
	"os"
	"syscall"
	"time"
)

func createOwner(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
}

// 读者未共享删除权限时，替换现有 ZIP 会短暂返回拒绝访问。
// 保持卷锁和已刷盘的临时文件，累计等待最多 127 ms，持续失败仍交给来宾处理。
func replaceVolume(src, dst string) error {
	err := os.Rename(src, dst)
	for delay := time.Millisecond; delay <= 64*time.Millisecond && errors.Is(err, syscall.ERROR_ACCESS_DENIED); delay *= 2 {
		time.Sleep(delay)
		err = os.Rename(src, dst)
	}
	return err
}

func lockVolume(path string, create bool) (*os.File, error) {
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	mode := uint32(syscall.OPEN_EXISTING)
	if create {
		mode = syscall.CREATE_NEW
	}
	h, err := syscall.CreateFile(name, syscall.GENERIC_READ|syscall.GENERIC_WRITE, 0, nil, mode, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return nil, &os.PathError{Op: "lock volume", Path: path, Err: err}
	}
	return os.NewFile(uintptr(h), path), nil
}

// 运行器在整个执行期间持有写句柄。禁止共享写入的探测句柄与它互斥。
func active(path string) (bool, error) {
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return false, err
	}
	h, err := syscall.CreateFile(name, syscall.GENERIC_READ, syscall.FILE_SHARE_READ, nil, syscall.OPEN_EXISTING, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	const sharingViolation = syscall.Errno(32)
	if errors.Is(err, sharingViolation) {
		return true, nil
	}
	if err != nil {
		return false, &os.PathError{Op: "open", Path: path, Err: err}
	}
	return false, syscall.CloseHandle(h)
}
