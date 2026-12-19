package runner

import (
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/Sanjeever/lxnt/internal/linux"
)

func TestBindAtImageFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "page.html")
	if err := os.WriteFile(path, []byte("mounted"), 0600); err != nil {
		t.Fatal(err)
	}
	root := []linux.File{
		{Name: "web", Directory: true},
		{Name: "web/index.html", Data: []byte("image")},
		{Name: "link", Link: "web/index.html"},
		{Name: "app", Executable: true},
		{Name: "restricted", Mode: 02755},
	}
	for _, target := range []string{"web/index.html", "/", "/web/", "/web/../app", "/missing", "/link", "/app", "/web", "/restricted"} {
		if _, h, err := BindAt(path, target, root); err == nil {
			h.Close()
			t.Fatalf("accepted %q", target)
		}
	}
	files, closer, err := BindAt(path, "/web/index.html", root)
	if err != nil {
		t.Fatal(err)
	}
	defer closer.Close()
	f := files[1]
	if f.Source == nil || f.Name != "web/index.html" || f.Created || f.Executable || f.Mode != 0444 ||
		len(f.Data) != 0 || string(root[1].Data) != "image" || root[1].Source != nil {
		t.Fatal("mount changed the underlying image or allowed writes")
	}
	var buf [7]byte
	if n, err := f.Source.ReadAt(buf[:], 0); n != len(buf) || err != nil || string(buf[:]) != "mounted" {
		t.Fatalf("read bound page: %q %v", buf, err)
	}
}

func TestBindLiveFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data")
	if err := os.WriteFile(path, []byte("first"), 0600); err != nil {
		t.Fatal(err)
	}
	files, handle, err := Bind(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer handle.Close()
	file := files[0]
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

func TestBindDirectory(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"b", "a"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(name), 0600); err != nil {
			t.Fatal(err)
		}
	}
	root := []linux.File{{Name: "app", Data: make([]byte, (16<<20)-2)}}
	files, handles, err := Bind(dir, root)
	if err != nil {
		t.Fatal(err)
	}
	defer handles.Close()
	if len(files) != 3 || files[1].Name != "a" || files[2].Name != "b" {
		t.Fatal("missing directory entries")
	}
	if err := os.WriteFile(filepath.Join(dir, "a"), []byte("ab"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := files[1].Source.Size(); err == nil {
		t.Fatal("exceeded shared quota")
	}
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, closer, err := Bind(dir, nil); err == nil {
		closer.Close()
		t.Fatal("accepted nested directory")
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
