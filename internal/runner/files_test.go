package runner

import (
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/Sanjeever/lxnt/internal/linux"
)

func TestBindLiveFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data")
	if err := os.WriteFile(path, []byte("first"), 0600); err != nil {
		t.Fatal(err)
	}
	file, handle, err := Bind(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer handle.Close()
	if err := os.WriteFile(path, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	var buf [8]byte
	if n, err := file.Source.ReadAt(buf[:], 2); n != 5 || err != io.EOF || string(buf[:n]) != "anged" {
		t.Fatalf("live read: %q %v", buf[:n], err)
	}
	if err := os.Truncate(path, 16<<20+1); err != nil {
		t.Fatal(err)
	}
	if _, err := file.Source.ReadAt(buf[:], 0); err == nil {
		t.Fatal("read past import quota")
	}
	for _, files := range [][]linux.File{nil, make([]linux.File, 256)} {
		if _, f, err := Bind(path, files); err == nil {
			f.Close()
			t.Fatal("accepted excessive mount")
		}
	}
}

func TestSnapshot(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "data")
	if err := os.WriteFile(path, []byte("first"), 0600); err != nil {
		t.Fatal(err)
	}
	files, err := snapshot([]string{path}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0].Name != "data" || string(files[0].Data) != "first" {
		t.Fatal("snapshot changed")
	}
	for _, paths := range [][]string{{dir}, {path, path}, make([]string, 257)} {
		if _, err := snapshot(paths, nil); err == nil {
			t.Fatal("accepted invalid file selection")
		}
	}
	if _, err := snapshot([]string{path}, []string{path}); err == nil {
		t.Fatal("duplicate executable name")
	}
}
