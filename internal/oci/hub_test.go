package oci

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"debug/elf"
	"encoding/binary"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strings"
	"testing"

	"github.com/Sanjeever/lxnt/internal/cpu"
	"github.com/Sanjeever/lxnt/internal/linux"
	"github.com/Sanjeever/lxnt/internal/loader"
	"github.com/opencontainers/go-digest"
	"github.com/opencontainers/image-spec/specs-go"
	v1 "github.com/opencontainers/image-spec/specs-go/v1"
)

type hubTransport func(*http.Request) (*http.Response, error)

func pullLayers(t *testing.T, large bool, cmd string, layers ...[]byte) (*Process, error) {
	t.Helper()
	blobs := make(map[digest.Digest][]byte)
	add := func(media string, data []byte) v1.Descriptor {
		id := digest.FromBytes(data)
		blobs[id] = data
		return v1.Descriptor{MediaType: media, Digest: id, Size: int64(len(data))}
	}
	config := v1.Image{
		Platform: v1.Platform{OS: "linux", Architecture: "amd64"},
		Config:   v1.ImageConfig{Cmd: []string{cmd}, Env: []string{"PATH=/"}},
		RootFS:   v1.RootFS{Type: "layers"},
	}
	m := v1.Manifest{Versioned: specs.Versioned{SchemaVersion: 2}}
	for _, data := range layers {
		desc := add(v1.MediaTypeImageLayer, data)
		m.Layers = append(m.Layers, desc)
		config.RootFS.DiffIDs = append(config.RootFS.DiffIDs, desc.Digest)
	}
	m.Config = add(v1.MediaTypeImageConfig, encode(t, config))
	read := blobReader(func(id digest.Digest, _ int64) ([]byte, error) { return blobs[id], nil })
	return read.pullManifest(encode(t, m), large)
}

func TestHubDeviceEntries(t *testing.T) {
	tool := tar.Header{Name: "tool", Mode: 0755, Size: 3}
	dev := tar.Header{Name: "dev/", Typeflag: tar.TypeDir, Mode: 0755}
	null := tar.Header{Name: "dev/null", Typeflag: tar.TypeChar, Mode: 0666, Devmajor: 1, Devminor: 3}
	fifo := tar.Header{Name: "dev/initctl", Typeflag: tar.TypeFifo, Mode: 0600}
	base := treeLayer(t, tool, dev, tar.Header{Name: "dev/null", Mode: 0755, Size: 3})
	top := treeLayer(t, null, fifo, tar.Header{Name: "dev/console", Typeflag: tar.TypeChar, Devmajor: 5, Devminor: 1})
	p, err := pullLayers(t, false, "/tool", base, top)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Files) != 2 || p.Files[0].Name != "dev" || p.Files[1].Name != "tool" {
		t.Fatal("device entries or the lower executable leaked into the guest")
	}
	files, err := linux.MountNull(p.Files)
	if err != nil || len(files) != 3 || files[2].Name != "dev/null" {
		t.Fatalf("guest null device: %v", err)
	}
	if _, err := assemble([][]byte{base, top}); err == nil {
		t.Fatal("local layout accepted special entries")
	}
	for _, headers := range [][]tar.Header{
		{tool, null},
		{tool, dev, {Name: "etc", Typeflag: tar.TypeChar}},
		{tool, dev, {Name: "pipe", Typeflag: tar.TypeFifo}},
		{tool, dev, {Name: "dev/disk", Typeflag: tar.TypeBlock}},
		{tool, dev, null, {Name: "alias", Typeflag: tar.TypeLink, Linkname: "dev/null"}},
		{tool, dev, fifo, fifo},
	} {
		if _, err := pullLayers(t, true, "/tool", treeLayer(t, headers...)); err == nil {
			t.Fatalf("accepted invalid device tree %+v", headers)
		}
	}
}

func TestLibraryWithInterpreter(t *testing.T) {
	z, err := zip.OpenReader("../../test/reference/elf.zip")
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	data, err := fs.ReadFile(z, "interpreter")
	if err != nil {
		t.Fatal(err)
	}
	f, err := elf.NewFile(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	// 给现有 ET_DYN 用例增加解释器和 SONAME，代码段保持原样。
	var h elf.Header64
	if _, err := binary.Decode(data, f.ByteOrder, &h); err != nil {
		t.Fatal(err)
	}
	interp := elf.Prog64{Type: uint32(elf.PT_INTERP), Flags: uint32(elf.PF_R), Off: uint64(len(data)), Filesz: 4, Memsz: 4, Align: 1}
	data = append(data, "/ld\x00"...)
	if _, err := binary.Encode(data[h.Phoff+uint64(h.Phnum-1)*uint64(h.Phentsize):], f.ByteOrder, interp); err != nil {
		t.Fatal(err)
	}
	if libraryText(data) != nil {
		t.Fatal("accepted interpreter without a shared object name")
	}
	dyn := f.SectionByType(elf.SHT_DYNAMIC)
	if dyn == nil {
		t.Fatal("missing dynamic section")
	}
	if _, err := binary.Encode(data[dyn.Offset:], f.ByteOrder, elf.Dyn64{Tag: int64(elf.DT_SONAME), Val: 1}); err != nil {
		t.Fatal(err)
	}
	if text := libraryText(data); text == nil || text.Start != 4096 || text.End != 8192 {
		t.Fatalf("missing shared object text: %+v", text)
	}
	if _, err := binary.Encode(data[dyn.Offset+dyn.Entsize:], f.ByteOrder, elf.Dyn64{Tag: int64(elf.DT_FLAGS_1), Val: uint64(elf.DF_1_PIE)}); err != nil {
		t.Fatal(err)
	}
	if libraryText(data) != nil {
		t.Fatal("accepted a position-independent executable")
	}
}

func TestSharedObjectMapping(t *testing.T) {
	z, err := zip.OpenReader("../../test/reference/elf.zip")
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	elf, err := fs.ReadFile(z, "interpreter")
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []int64{0644, 04644, 02644} {
		base := layer(t, entry{"tool", "elf", 0755}, entry{"library", string(elf), mode})
		p, err := pullLayers(t, false, "/tool", base)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := p.Identity.Executable(p.CWD, p.Files, "/library"); err == nil {
			t.Fatal("executed a library without execute permission")
		}
		if p.Files[0].Name != "library" || p.Files[0].CanMountOver() {
			t.Fatal("allowed replacement of a library or set-ID file")
		}
		mem := new(loader.Memory)
		addr, ok := mem.MapAnonymous(0, 4096, true, true, false)
		if !ok || mem.Write(addr, []byte("/library\x00")) != nil {
			t.Fatal("map library path")
		}
		task := linux.NewTaskAs(mem, io.Discard, io.Discard, p.Identity)
		task.LoadFiles(p.Files)
		r := cpu.Registers{cpu.RAX: 2, cpu.RDI: addr}
		if _, _, err := task.Handle(&r); err != nil || r[cpu.RAX] != 3 {
			t.Fatalf("open library: %d %v", r[cpu.RAX], err)
		}
		for _, tc := range []struct{ off, size, prot uint64 }{
			{4096, 4096, 5}, {4096, 4096, 7}, {4096, 4097, 5}, {0, 4096, 5}, {8192, 4096, 5}, {4096, ^uint64(0), 5},
		} {
			r = cpu.Registers{cpu.RAX: 9, cpu.RSI: tc.size, cpu.RDX: tc.prot, cpu.R10: 0x802, cpu.R8: 3, cpu.R9: tc.off}
			if _, _, err := task.Handle(&r); err != nil {
				t.Fatal(err)
			}
			got := int64(r[cpu.RAX])
			if mode != 0644 || tc.off != 4096 || tc.prot != 5 || tc.size != 4096 {
				if got != -13 {
					t.Fatalf("mode %o mmap %+v = %d, want EACCES", mode, tc, got)
				}
				continue
			}
			var buf [8]byte
			if n, err := mem.Fetch(uint64(got), buf[:]); got < 0 || err != nil || n != 8 || !bytes.Equal(buf[:], elf[4096:4104]) {
				t.Fatalf("executable text mapping = %d, fetch %d %v", got, n, err)
			}
		}
	}
}

func TestHubEntryBudget(t *testing.T) {
	entries := make([]entry, linux.MaxLargeFiles)
	for i := range entries {
		entries[i] = entry{fmt.Sprintf("file%05d", i), "", 0444}
	}
	entries[len(entries)-1] = entry{"tool", "elf", 0755}
	base := layer(t, entries...)
	if _, err := pullLayers(t, false, "/tool", base); err == nil || !strings.Contains(err.Error(), "layer exceeds guest root limits") {
		t.Fatalf("default entry budget: %v", err)
	}
	p, err := pullLayers(t, true, "/tool", base)
	if err != nil || len(p.Files) != len(entries) || string(p.ELF) != "elf" {
		t.Fatalf("large image at entry limit: %v", err)
	}
	extra := layer(t, entry{"extra", "", 0444})
	if _, err := pullLayers(t, true, "/tool", base, extra); err == nil || !strings.Contains(err.Error(), "28673/28672 entries") {
		t.Fatalf("merged entry budget: %v", err)
	}
}

func TestHubSetIDFiles(t *testing.T) {
	base := treeLayer(t,
		tar.Header{Name: "tool", Mode: 0755, Size: 3},
		tar.Header{Name: "group", Mode: 02755, Gid: 42, Size: 3},
		tar.Header{Name: "alias", Typeflag: tar.TypeLink, Linkname: "group", Mode: 0755},
		tar.Header{Name: "owner", Mode: 04755, Size: 3},
		tar.Header{Name: "link", Typeflag: tar.TypeSymlink, Linkname: "owner"},
	)
	script := layer(t, entry{"start", "#!/alias\n", 0755})
	pull := func(cmd string) (*Process, error) {
		return pullLayers(t, true, cmd, base, script)
	}
	p, err := pull("/tool")
	if err != nil {
		t.Fatal(err)
	}
	if f := p.Files[0]; f.Name != "alias" || f.HardLink == nil || f.Mode != 02755 || f.Owner.GID != 42 || string(f.Data) != "elf" {
		t.Fatalf("lost setgid metadata: %+v", f)
	}
	mem := new(loader.Memory)
	addr, ok := mem.MapAnonymous(0, 4096, true, true, false)
	if !ok {
		t.Fatal("map path")
	}
	task := linux.NewTaskAs(mem, io.Discard, io.Discard, p.Identity)
	task.LoadFiles(p.Files)
	task.ReplaceImage = func([]byte, []string, []string) error {
		t.Fatal("executed set-ID file")
		return nil
	}
	call := func(regs cpu.Registers) int64 {
		t.Helper()
		if _, exit, err := task.Handle(&regs); err != nil || exit {
			t.Fatalf("syscall: exit=%t err=%v", exit, err)
		}
		return int64(regs[cpu.RAX])
	}
	for _, path := range []string{"/group", "/alias", "/owner", "/link", "owner", "/start"} {
		if _, err := pull(path); err == nil {
			t.Fatalf("accepted entrypoint %s", path)
		}
		if err := mem.Write(addr, []byte(path+"\x00")); err != nil {
			t.Fatal(err)
		}
		if got := call(cpu.Registers{cpu.RAX: 59, cpu.RDI: addr}); got != -13 {
			t.Fatalf("execve %s = %d, want EACCES", path, got)
		}
		if path == "/start" {
			continue // 脚本自身可执行，拒绝的是解释器。
		}
		fd := call(cpu.Registers{cpu.RAX: 2, cpu.RDI: addr})
		if fd < 0 {
			t.Fatalf("open %s = %d", path, fd)
		}
		if got := call(cpu.Registers{cpu.RAX: 9, cpu.RSI: 4096, cpu.RDX: 5, cpu.R10: 2, cpu.R8: uint64(fd)}); got != -13 {
			t.Fatalf("executable mmap %s = %d, want EACCES", path, got)
		}
	}
}

func TestPullLayerStream(t *testing.T) {
	// tar 在补零区之前结束，尾部仍属于解压层。重复引用同一层也要累计计费。
	layer := treeLayer(t, tar.Header{Name: "tool", Size: 3, Mode: 0755})
	data := append(bytes.Clone(layer), make([]byte, 2<<20)...)
	var buf bytes.Buffer
	z := gzip.NewWriter(&buf)
	if _, err := z.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	desc := v1.Descriptor{MediaType: v1.MediaTypeImageLayerGzip, Digest: digest.FromBytes(buf.Bytes()), Size: int64(buf.Len())}
	config := v1.Image{
		Platform: v1.Platform{OS: "linux", Architecture: "amd64"},
		Config:   v1.ImageConfig{Cmd: []string{"/tool"}},
		RootFS:   v1.RootFS{Type: "layers"},
	}
	m := v1.Manifest{Versioned: specs.Versioned{SchemaVersion: 2}}
	id := digest.FromBytes(data)
	for range 24 {
		m.Layers = append(m.Layers, desc)
		config.RootFS.DiffIDs = append(config.RootFS.DiffIDs, id)
	}
	read := blobReader(func(key digest.Digest, _ int64) ([]byte, error) {
		if key == desc.Digest {
			return buf.Bytes(), nil
		}
		return encode(t, config), nil
	})
	manifest := func() []byte {
		b := encode(t, config)
		m.Config = v1.Descriptor{MediaType: v1.MediaTypeImageConfig, Digest: digest.FromBytes(b), Size: int64(len(b))}
		return encode(t, m)
	}
	raw := manifest()
	if p, err := read.pullManifest(raw, false); p != nil || err == nil || !strings.Contains(err.Error(), "expanded layers exceed") {
		t.Fatalf("default budget: %v", err)
	}
	p, err := read.pullManifest(raw, true)
	if err != nil || p.LayerBytes != int64(24*len(data)) || string(p.ELF) != "elf" {
		t.Fatalf("large image: %+v %v", p, err)
	}
	config.RootFS.DiffIDs[0] = digest.FromBytes(layer)
	if p, err := read.pullManifest(manifest(), true); p != nil || err == nil || !strings.Contains(err.Error(), "DiffID mismatch") {
		t.Fatalf("unchecked tar padding: %v", err)
	}
}

func (f hubTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestHubImage(t *testing.T) {
	layer := treeLayer(t, tar.Header{Name: "app", Size: 3, Mode: 0755})
	config := encode(t, v1.Image{
		Platform: v1.Platform{OS: "linux", Architecture: "amd64"},
		Config:   v1.ImageConfig{Cmd: []string{"/app"}},
		RootFS:   v1.RootFS{Type: "layers", DiffIDs: []digest.Digest{digest.FromBytes(layer)}},
	})
	desc := func(media string, data []byte) v1.Descriptor {
		return v1.Descriptor{MediaType: media, Size: int64(len(data)), Digest: digest.FromBytes(data)}
	}
	manifest := encode(t, v1.Manifest{
		Versioned: specs.Versioned{SchemaVersion: 2}, MediaType: v1.MediaTypeImageManifest,
		Config: desc(v1.MediaTypeImageConfig, config), Layers: []v1.Descriptor{desc(v1.MediaTypeImageLayer, layer)},
	})
	pin := digest.FromBytes(manifest).String()
	for _, bad := range []string{"../app@", "example.org/app@", "docker.io/library/../app@", "app?x=1@", "app:latest@"} {
		if _, err := ParseHubImage(bad + pin); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
	h, err := ParseHubImage("docker.io/library/demo@" + pin)
	if err != nil {
		t.Fatal(err)
	}
	const base = "/v2/library/demo/"
	corrupt := ""
	client := &http.Client{CheckRedirect: hubRedirect, Transport: hubTransport(func(r *http.Request) (*http.Response, error) {
		resp := &http.Response{StatusCode: 200, Header: make(http.Header)}
		var data []byte
		switch r.URL.Host {
		case "auth.docker.io":
			if r.URL.Query().Get("scope") != "repository:library/demo:pull" || r.Header.Get("Authorization") != "" {
				t.Fatal("unexpected token request")
			}
			data = []byte(`{"token":"test"}`)
		case "registry-1.docker.io":
			if r.Header.Get("Authorization") != "Bearer test" {
				t.Fatal("missing token")
			}
			switch r.URL.Path {
			case base + "manifests/" + pin:
				data = manifest
				if corrupt == "manifest" {
					data = []byte("{}")
				}
			case base + "blobs/" + digest.FromBytes(config).String():
				data = config
			case base + "blobs/" + digest.FromBytes(layer).String():
				resp.StatusCode = 307
				resp.Header.Set("Location", "https://cdn.example/blob")
			default:
				t.Fatal(r.URL.Path)
			}
		case "cdn.example":
			if r.Header.Get("Authorization") != "" {
				t.Fatal("forwarded token")
			}
			data = layer
			if corrupt == "layer" {
				data = make([]byte, len(layer))
			}
		default:
			t.Fatal(r.URL.Host)
		}
		resp.Body = io.NopCloser(bytes.NewReader(data))
		return resp, nil
	})}
	p, err := h.pull(context.Background(), client, false)
	if err != nil || string(p.ELF) != "elf" || p.ImageID != digest.FromBytes(config).String() {
		t.Fatalf("pull: %+v %v", p, err)
	}
	for _, corrupt = range []string{"manifest", "layer"} {
		if _, err := h.pull(context.Background(), client, false); err == nil || !strings.Contains(err.Error(), "digest mismatch") {
			t.Fatalf("corrupt %s: %v", corrupt, err)
		}
	}
}
