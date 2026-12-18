package runner

import (
	"os"
	"path/filepath"
	"testing"
)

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
