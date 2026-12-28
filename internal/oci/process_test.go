package oci

import (
	"archive/tar"
	"bytes"
	"encoding/binary"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/Sanjeever/lxnt/internal/cpu"
	"github.com/Sanjeever/lxnt/internal/linux"
	"github.com/Sanjeever/lxnt/internal/loader"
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

func TestImageUser(t *testing.T) {
	img := image{layers: [][]byte{treeLayer(t,
		tar.Header{Name: "work/", Typeflag: tar.TypeDir, Mode: 0700},
		tar.Header{Name: "work/app", Mode: 0700, Size: 3},
		tar.Header{Name: "work/data", Mode: 0600, Size: 3},
	)}}
	img.config.Cmd, img.config.WorkingDir = []string{"./app"}, "/work"
	if _, err := img.process(); err == nil {
		t.Fatal("default identity entered private directory")
	}
	opts := Options{ImageUser: true}
	for _, user := range []string{"", "0", "0:0"} {
		img.config.User = user
		p, err := img.processWith(opts)
		if err != nil || p.Identity.UID != 0 || p.Identity.GID != 0 || string(p.ELF) != "elf" {
			t.Fatalf("image user %q: %+v, %v", user, p, err)
		}
	}
	img.config.Cmd = []string{"./data"}
	if _, err := img.processWith(opts); err == nil {
		t.Fatal("executed non-executable image data")
	}
	img.config.Cmd, img.config.User = []string{"./app"}, "1000:1000"
	if _, err := img.processWith(opts); err == nil {
		t.Fatal("overrode explicit image user")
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

func TestNamedImageUser(t *testing.T) {
	base := treeLayer(t,
		tar.Header{Name: "etc/", Typeflag: tar.TypeDir, Mode: 0755},
		tar.Header{Name: "work/", Typeflag: tar.TypeDir, Mode: 0700, Uid: 100},
		tar.Header{Name: "work/app", Mode: 0050, Gid: 101, Size: 3},
		tar.Header{Name: "work/helper", Mode: 0050, Gid: 77, Size: 3},
	)
	const account = "worker:x:100:101::/home/worker:/sbin/nologin\n"
	accounts := func(passwd, group string) []byte {
		return layer(t, entry{"etc/passwd", passwd, 0644}, entry{"etc/group", group, 0644})
	}
	img := image{config: v1.ImageConfig{User: "worker", WorkingDir: "/work", Cmd: []string{"./app"}},
		layers: [][]byte{base, accounts("worker:x:0:0::/:/bin/sh\n", ""), accounts(account, "worker:x:101:worker\nstaff:x:77:other,worker\n")}}
	if _, err := img.process(); err == nil {
		t.Fatal("used named user without image-user")
	}
	opts := Options{ImageUser: true}
	p, err := img.processWith(opts)
	if err != nil || p.Identity.UID != 100 || p.Identity.GID != 101 || string(p.ELF) != "elf" {
		t.Fatalf("named user: %+v %v", p, err)
	}
	if _, err := p.Identity.Executable(p.CWD, p.Files, "./helper"); err != nil {
		t.Fatalf("supplementary group: %v", err)
	}
	mem := new(loader.Memory)
	addr, ok := mem.MapAnonymous(0, 4096, true, true, false)
	if !ok {
		t.Fatal("map group list")
	}
	task := linux.NewTaskAs(mem, io.Discard, io.Discard, p.Identity)
	regs := cpu.Registers{cpu.RAX: 115, cpu.RDI: 3, cpu.RSI: addr}
	if _, _, err := task.Handle(&regs); err != nil || regs[cpu.RAX] != 3 {
		t.Fatalf("getgroups = %d, %v", regs[cpu.RAX], err)
	}
	var ids [12]byte
	if err := mem.Read(addr, ids[:]); err != nil || binary.LittleEndian.Uint32(ids[:]) != 77 ||
		binary.LittleEndian.Uint32(ids[4:]) != 101 || binary.LittleEndian.Uint32(ids[8:]) != 101 {
		t.Fatalf("expected primary group and both memberships: %v, %v", ids, err)
	}
	img.config.WorkingDir, img.config.Cmd = "/", []string{"/public"}
	public := layer(t, entry{"public", "elf", 0755})
	for _, bad := range [][]byte{
		accounts("other:x:1:1::/:/bin/sh\n", ""),
		accounts(account+account, ""),
		accounts("worker:x:bad:101::/:/bin/sh", ""),
		accounts("worker:x:1:4294967295::/:/bin/sh", ""),
		accounts(account, "staff:x:-1:worker"),
		treeLayer(t, tar.Header{Name: "etc/passwd", Typeflag: tar.TypeSymlink, Linkname: "/etc/other"}),
	} {
		img.layers = [][]byte{base, public, bad}
		if _, err := img.processWith(opts); err == nil {
			t.Fatal("accepted invalid image account")
		}
	}
}

func TestImageVolume(t *testing.T) {
	img := image{layers: [][]byte{treeLayer(t,
		tar.Header{Name: "app", Mode: 0755, Size: 3},
		tar.Header{Name: "empty/", Typeflag: tar.TypeDir, Mode: 0755},
		tar.Header{Name: "full/", Typeflag: tar.TypeDir, Mode: 0755},
		tar.Header{Name: "full/item", Mode: 0644},
		tar.Header{Name: "links/", Typeflag: tar.TypeDir, Mode: 0755},
		tar.Header{Name: "links/alias", Typeflag: tar.TypeSymlink, Linkname: "/app"},
		tar.Header{Name: "data/", Typeflag: tar.TypeDir, Mode: 0755},
		tar.Header{Name: "data/content/", Typeflag: tar.TypeDir, Mode: 01777, Uid: 33, Gid: 33},
		tar.Header{Name: "data/content/cache/", Typeflag: tar.TypeDir, Mode: 01777, Uid: 33, Gid: 33},
	)}}
	img.config.Cmd = []string{"/app"}
	img.config.Volumes = map[string]struct{}{"/empty": {}}
	if _, err := img.process(); err != nil {
		t.Fatal(err)
	}
	img.config.Volumes = map[string]struct{}{"/data": {}}
	p, err := img.process()
	if err != nil || p.VolumeDir != "data" {
		t.Fatalf("volume with initial directories: %v", err)
	}
	if _, err := p.Identity.WorkingDirectory(p.Files, "/data/content/cache"); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{"", "/", "/app", "/full", "/links", "/missing", "empty"} {
		img.config.Volumes = map[string]struct{}{dir: {}}
		if _, err := img.process(); err == nil {
			t.Errorf("accepted volume at %q", dir)
		}
	}
}

func TestImageScriptOnPath(t *testing.T) {
	img := image{layers: [][]byte{
		treeLayer(t, tar.Header{Name: "bin/", Typeflag: tar.TypeDir, Mode: 0755}),
		layer(t, entry{"bin/sh", "elf", 0755}, entry{"bin/start", "#! /bin/sh\t-e -x \n", 0755},
			entry{"start", "private", 0644}),
	}}
	img.config = v1.ImageConfig{Entrypoint: []string{"start"}, Cmd: []string{"arg"}, Env: []string{"PATH=/missing:/:/bin"}}
	p, err := img.process()
	if err != nil || string(p.ELF) != "elf" || !slices.Equal(p.Argv, []string{"/bin/sh", "-e -x", "/bin/start", "arg"}) {
		t.Fatalf("image script: %+v %v", p, err)
	}
	img.layers = append(img.layers, layer(t,
		entry{"bin/sh", "#!/bin/tools --as shell\n", 0755},
		entry{"bin/tools", "binary", 0755}))
	p, err = img.process()
	if err != nil || string(p.ELF) != "binary" || !slices.Equal(p.Argv, []string{"/bin/tools", "--as shell", "/bin/sh", "-e -x", "/bin/start", "arg"}) {
		t.Fatalf("nested script: %+v %v", p, err)
	}
	img.layers = append(img.layers, layer(t, entry{"bin/tools", "#!/bin/start\n", 0755}))
	if _, err := img.process(); err == nil || !strings.Contains(err.Error(), "too many script interpreters") {
		t.Fatalf("interpreter loop: %v", err)
	}
	img.config.Env = []string{"PATH=/"}
	if _, err := img.process(); err == nil {
		t.Fatal("ran a non-executable script or searched outside PATH")
	}
	img.config.Entrypoint = []string{"/bin/start"}
	img.layers = append(img.layers, layer(t, entry{"bin/start", "#!/absent\n", 0755}))
	if _, err := img.process(); err == nil {
		t.Fatal("missing interpreter")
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
