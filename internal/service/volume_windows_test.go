package service

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/Sanjeever/lxnt/internal/linux"
)

func TestGuestVolumeBusyArchive(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "volume")
	v, _, err := openVolume(dir, nil, "", 32, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	files := []linux.File{{Name: "data", Created: true, Mode: 0600, Data: make([]byte, 1<<20)}}
	write := guestWriter(t, files, "data")
	if err := v.saveGuest(files); err != nil {
		t.Fatal(err)
	}
	prev := v.compressed["data"]
	write(0, []byte{42})
	// 读句柄允许共读，但在关闭之前禁止替换归档。
	reader, err := os.Open(filepath.Join(dir, "files.zip"))
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	if err := v.saveGuest(files); !errors.Is(err, syscall.ERROR_ACCESS_DENIED) {
		t.Fatalf("expected a blocked rename, got %v", err)
	}
	got, err := v.load(nil)
	if err != nil || len(got) != 1 || got[0].Data[0] != 0 || v.compressed["data"] != prev {
		t.Fatalf("lost previous commit during contention: %v", err)
	}
	// 同步期间读者离开，写入方应能提交同一份已刷盘的归档。
	closed := make(chan error, 1)
	time.AfterFunc(20*time.Millisecond, func() { closed <- reader.Close() })
	err = v.saveGuest(files)
	if closeErr := <-closed; closeErr != nil {
		t.Fatal(closeErr)
	}
	if err != nil {
		t.Fatal(err)
	}
	got, err = v.load(nil)
	if err != nil || len(got) != 1 || got[0].Data[0] != 42 || v.compressed["data"] == prev {
		t.Fatalf("missing replacement after reader closed: %v", err)
	}
}
