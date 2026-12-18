package oci

import (
	"archive/tar"
	"bytes"
	"slices"
	"testing"

	v1 "github.com/opencontainers/image-spec/specs-go/v1"
)

func treeLayer(t *testing.T, headers ...tar.Header) []byte {
	t.Helper()
	var b bytes.Buffer
	w := tar.NewWriter(&b)
	for _, h := range headers {
		if err := w.WriteHeader(&h); err != nil {
			t.Fatal(err)
		}
		if h.Size != 0 {
			if _, err := w.Write([]byte("elf")); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestImageCommandLinks(t *testing.T) {
	img := image{layers: [][]byte{treeLayer(t,
		tar.Header{Name: "bin/", Typeflag: tar.TypeDir, Mode: 0755},
		tar.Header{Name: "bin/tool", Mode: 0755, Size: 3},
		tar.Header{Name: "bin/sh", Typeflag: tar.TypeSymlink, Linkname: "/bin/tool"},
		tar.Header{Name: "alias", Typeflag: tar.TypeSymlink, Linkname: "bin"},
		tar.Header{Name: "loop", Typeflag: tar.TypeSymlink, Linkname: "loop"},
		tar.Header{Name: "outside", Typeflag: tar.TypeSymlink, Linkname: "../../etc/passwd"},
		tar.Header{Name: "private", Mode: 0700, Size: 3},
	)}}
	for _, command := range []string{"/bin/sh", "./alias/sh", "/alias/../bin/tool"} {
		img.config.Cmd = []string{command, "-e"}
		p, err := img.process()
		if err != nil || !slices.Equal(p.Argv, img.config.Cmd) || string(p.ELF) != "elf" {
			t.Fatalf("%s: %+v, %v", command, p, err)
		}
	}
	for _, command := range []string{"/bin", "/loop", "/outside", "/private", "/absent/../bin/tool", "/bin/sh/"} {
		img.config.Cmd = []string{command}
		if _, err := img.process(); err == nil {
			t.Errorf("accepted %q", command)
		}
	}
}

func TestImageWorkingDirectory(t *testing.T) {
	img := image{layers: [][]byte{treeLayer(t,
		tar.Header{Name: "work/", Typeflag: tar.TypeDir, Mode: 0755},
		tar.Header{Name: "work/app", Mode: 0755, Size: 3},
		tar.Header{Name: "alias", Typeflag: tar.TypeSymlink, Linkname: "work"},
	)}}
	img.config.Cmd = []string{"./app"}
	img.config.WorkingDir = "/alias"
	p, err := img.process()
	if err != nil || string(p.ELF) != "elf" || p.Argv[0] != "./app" {
		t.Fatalf("relative command in working directory: %+v %v", p, err)
	}
	img.config.Cmd = []string{"/work/app"}
	for _, dir := range []string{"work", "/work/app", "/absent"} {
		img.config.WorkingDir = dir
		if _, err := img.process(); err == nil {
			t.Errorf("accepted working directory %q", dir)
		}
	}
}

func TestImageVolume(t *testing.T) {
	img := image{layers: [][]byte{treeLayer(t,
		tar.Header{Name: "app", Mode: 0755, Size: 3},
		tar.Header{Name: "empty/", Typeflag: tar.TypeDir, Mode: 0755},
		tar.Header{Name: "full/", Typeflag: tar.TypeDir, Mode: 0755},
		tar.Header{Name: "full/item", Mode: 0644},
	)}}
	img.config.Cmd = []string{"/app"}
	img.config.Volumes = map[string]struct{}{"/empty": {}}
	if _, err := img.process(); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{"", "/", "/app", "/full", "/missing", "empty"} {
		img.config.Volumes = map[string]struct{}{dir: {}}
		if _, err := img.process(); err == nil {
			t.Errorf("accepted volume at %q", dir)
		}
	}
}

func TestImageCommand(t *testing.T) {
	img := image{layers: [][]byte{layer(t, entry{"app", "elf", 0555}, entry{"data", "file", 0444})}}
	for _, cfg := range []v1.ImageConfig{
		{Cmd: []string{"/app", "arg"}}, {Entrypoint: []string{"/app"}, Cmd: []string{"arg"}},
	} {
		img.config = cfg
		p, err := img.process()
		if err != nil || !slices.Equal(p.Argv, []string{"/app", "arg"}) || string(p.ELF) != "elf" ||
			p.LayerBytes != int64(len(img.layers[0])) || !p.Created.IsZero() {
			t.Fatalf("%+v: %v", p, err)
		}
	}
	for _, cfg := range []v1.ImageConfig{
		{}, {Cmd: []string{"app"}}, {Cmd: []string{"./data"}}, {Cmd: []string{"/absent"}},
		{Cmd: []string{"../app"}}, {Cmd: []string{"/app"}, User: "0"},
		{Cmd: []string{"/app"}, WorkingDir: "/var"}, {Cmd: []string{"/app"}, Volumes: map[string]struct{}{"/data": {}}},
	} {
		img.config = cfg
		if _, err := img.process(); err == nil {
			t.Errorf("accepted %+v", cfg)
		}
	}
}
