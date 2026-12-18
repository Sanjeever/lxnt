package oci

import (
	"archive/tar"
	"bytes"
	"testing"
)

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
		layer(t, entry{"truncated", "1234", 0444})[:514],
	} {
		if _, err := assemble([][]byte{data}); err == nil {
			t.Error("accepted invalid layer")
		}
	}
}
