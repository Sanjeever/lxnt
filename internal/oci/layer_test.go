package oci

import (
	"archive/tar"
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/Sanjeever/lxnt/internal/linux"
)

func assemble(layers [][]byte) ([]linux.File, error) {
	var tree layerTree
	if err := tree.assemble(layers); err != nil {
		return nil, err
	}
	return tree.sortedFiles(), nil
}

func TestExplicitRootDirectory(t *testing.T) {
	dir := tar.Header{Name: "./", Typeflag: tar.TypeDir, Mode: 0755}
	tool := tar.Header{Name: "tool", Mode: 0755, Size: 3}
	img := image{layers: [][]byte{treeLayer(t, dir, tool)}}
	img.config.Cmd = []string{"/tool"}
	if _, err := img.process(); err == nil || !strings.Contains(err.Error(), "root directory owner") {
		t.Fatalf("ignored root ownership: %v", err)
	}
	p, err := img.processWith(Options{ImageUser: true})
	if err != nil || len(p.Files) != 1 || p.Files[0].Name != "tool" {
		t.Fatalf("explicit root: %+v %v", p, err)
	}
	dot := dir
	dot.Name = "."
	img.layers = [][]byte{treeLayer(t, dir, dot, tool)}
	if _, err := img.processWith(Options{ImageUser: true}); err == nil {
		t.Fatal("accepted duplicate root")
	}
	for _, h := range []tar.Header{
		{Name: "/", Typeflag: tar.TypeDir, Mode: 0755},
		{Name: "./", Typeflag: tar.TypeDir, Mode: 0777},
		{Name: "./.", Typeflag: tar.TypeDir, Mode: 0755},
	} {
		if _, err := assemble([][]byte{treeLayer(t, h)}); err == nil {
			t.Fatalf("accepted root %+v", h)
		}
	}
}

type entry struct {
	name, content string
	mode          int64
}

func layer(t *testing.T, entries ...entry) []byte {
	t.Helper()
	var b bytes.Buffer
	w := tar.NewWriter(&b)
	for _, e := range entries {
		h := tar.Header{Name: e.name, Size: int64(len(e.content)), Mode: e.mode, Uid: 1000, Gid: 1000}
		if err := w.WriteHeader(&h); err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(e.content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestMergedEntryLimit(t *testing.T) {
	entries := make([]entry, 4096)
	for i := range entries {
		entries[i] = entry{fmt.Sprintf("file%d", i), "", 0444}
	}
	layers := [][]byte{layer(t, entries[:2048]...), layer(t, entries[2048:]...)}
	files, err := assemble(layers)
	if err != nil || len(files) != len(entries) {
		t.Fatalf("merged %d entries: %v", len(files), err)
	}
	extra := layer(t, entry{"extra", "", 0444})
	if _, err := assemble(append(layers, extra)); err == nil || !strings.Contains(err.Error(), "4097/4096 entries") {
		t.Fatalf("expected merged entry limit, got %v", err)
	}
}

func TestWhiteoutOrdering(t *testing.T) {
	base := layer(t, entry{"a", "lower", 0444}, entry{"b", "delete", 0444}, entry{"c", "keep", 0444})
	top := layer(t, entry{"./a", "upper", 0555}, entry{".wh.b", "", 0}, entry{".wh.a", "", 0})
	files, err := assemble([][]byte{base, top})
	if err != nil || len(files) != 2 || files[0].Name != "a" || !files[0].Executable ||
		string(files[0].Data) != "upper" || files[1].Name != "c" || string(files[1].Data) != "keep" {
		t.Fatalf("merged files %+v: %v", files, err)
	}
	opaque := layer(t, entry{"d", "only", 0444}, entry{".wh..wh..opq", "", 0})
	files, err = assemble([][]byte{base, top, opaque})
	if err != nil || len(files) != 1 || files[0].Name != "d" {
		t.Fatalf("opaque root %+v: %v", files, err)
	}
}

func TestDirectoryLayers(t *testing.T) {
	base := treeLayer(t, tar.Header{Name: "dir/", Typeflag: tar.TypeDir, Mode: 0755},
		tar.Header{Name: "dir/file", Mode: 0644}, tar.Header{Name: "other", Mode: 0644})
	top := layer(t, entry{"dir/new", "new", 0444}, entry{"dir/.wh..wh..opq", "", 0})
	files, err := assemble([][]byte{base, top})
	if err != nil || len(files) != 3 || files[1].Name != "dir/new" || files[2].Name != "other" {
		t.Fatalf("nested opaque whiteout: %+v, %v", files, err)
	}
	files, err = assemble([][]byte{base, layer(t, entry{".wh.dir", "", 0})})
	if err != nil || len(files) != 1 || files[0].Name != "other" {
		t.Fatalf("directory whiteout: %+v, %v", files, err)
	}
	for _, name := range []string{"dir/../evil", "dir/./evil", "dir//evil", "other/file"} {
		if _, err := assemble([][]byte{base, layer(t, entry{name, "", 0444})}); err == nil {
			t.Errorf("accepted %q", name)
		}
	}
}

func TestLinkedImageFiles(t *testing.T) {
	base := treeLayer(t,
		tar.Header{Name: "dir/", Typeflag: tar.TypeDir, Mode: 02755, Gid: 42},
		tar.Header{Name: "dir/item", Mode: 0644, Size: 3},
		tar.Header{Name: "alias", Typeflag: tar.TypeLink, Linkname: "dir/item", Mode: 0644},
	)
	files, err := assemble([][]byte{base})
	if err != nil || len(files) != 3 || files[1].Mode != 02755 || string(files[0].Data) != "elf" {
		t.Fatalf("linked file and setgid directory: %+v, %v", files, err)
	}
	if link := files[0].HardLink; link == nil || link != files[2].HardLink || link.Count != 2 || link.Inode != 2 {
		t.Fatal("hard links must share a guest inode")
	}
	files, err = assemble([][]byte{base, layer(t, entry{"dir/item", "other", 0644})})
	if err != nil || string(files[0].Data) != "elf" || string(files[2].Data) != "other" || files[0].HardLink.Count != 1 {
		t.Fatalf("replaced link destination: %+v, %v", files, err)
	}
	for _, target := range []string{"../item", "/item", "dir", "missing", "alias"} {
		bad := treeLayer(t, tar.Header{Name: "dir/", Typeflag: tar.TypeDir, Mode: 0755},
			tar.Header{Name: "alias", Typeflag: tar.TypeLink, Linkname: target})
		if _, err := assemble([][]byte{bad}); err == nil {
			t.Errorf("accepted hard link to %q", target)
		}
	}
}

func TestRejectUnrepresentableLayers(t *testing.T) {
	for _, name := range []string{"/app", "../app", "dir/app", "dir\\app", ".", "..", ".wh.", ".wh..."} {
		if _, err := assemble([][]byte{layer(t, entry{name, "", 0444})}); err == nil {
			t.Errorf("accepted %q", name)
		}
	}
	for _, data := range [][]byte{
		layer(t, entry{"a", "x", 0444}, entry{"./a", "y", 0444}),
		layer(t, entry{".wh.a", "x", 0}),
		layer(t, entry{"script", "x", 04755}),
		layer(t, entry{"script", "x", 02755}),
		layer(t, entry{"truncated", "1234", 0444})[:514],
	} {
		if _, err := assemble([][]byte{data}); err == nil {
			t.Error("accepted invalid layer")
		}
	}
}
