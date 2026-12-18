package runner

import (
	"archive/tar"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/Sanjeever/lxnt/internal/oci"
	"github.com/opencontainers/go-digest"
	"github.com/opencontainers/image-spec/specs-go"
	v1 "github.com/opencontainers/image-spec/specs-go/v1"
)

const redisPin = "sha256:3803408132f8826fc04620c149ce6c42fb228f6a35f50d4c203278adba84ce89"

// 使用验证器已核对摘要的四份 ELF 在本地组装镜像，不将第三方程序写入仓库。
func redisLayout(t *testing.T, guests string) (string, string) {
	t.Helper()
	dir := filepath.Join(guests, "redis-oci")
	files := []string{"lib/ld-musl-x86_64.so.1", "usr/lib/libcrypto.so.3", "usr/lib/libssl.so.3", "usr/bin/redis-server"}
	got := testLayout(t, dir, filepath.Join(guests, "alpine"), files, redisCommand)
	if got != redisPin {
		t.Fatalf("Redis image digest %s, want %s", got, redisPin)
	}
	return dir, redisPin
}

func checkBuildKit(t *testing.T, cli, reference, root string) {
	want, err := os.ReadFile(filepath.Join(reference, "hello"))
	if err != nil {
		t.Fatal(err)
	}
	var cold string
	for _, pass := range []string{"cold", "warm"} {
		t.Run(pass, func(t *testing.T) {
			layout := filepath.Join(root, pass)
			raw, err := os.ReadFile(filepath.Join(layout, "index.json"))
			if err != nil {
				t.Fatal(err)
			}
			var index v1.Index
			if err := json.Unmarshal(raw, &index); err != nil || len(index.Manifests) != 1 {
				t.Fatalf("expected one BuildKit manifest: %v", err)
			}
			pin := index.Manifests[0].Digest.String()
			if pass == "cold" {
				cold = pin
			} else if pin != cold {
				t.Fatalf("warm manifest %s differs from cold %s", pin, cold)
			}
			p, err := oci.Load(layout, pin)
			if err != nil {
				t.Fatal(err)
			}
			if len(p.Files) != 1 || !bytes.Equal(p.ELF, want) || len(p.Argv) != 1 || p.Argv[0] != "/hello" || p.User != "1000:1000" {
				t.Fatal("BuildKit image differs from the pinned hello input")
			}
			out, errout, status, diag := runCLI(t, cli, input("hello"), "run", "--digest", pin, layout)
			if len(diag) != 0 {
				t.Fatalf("BuildKit image diagnostics: %s", diag)
			}
			checkOutput(t, reference, "hello", out, errout, status)
		})
	}
}

func testLayout(t *testing.T, dir, root string, files, args []string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, "blobs", "sha256"), 0700); err != nil {
		t.Fatal(err)
	}
	write := func(name string, data []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	blob := func(media string, data []byte) v1.Descriptor {
		id := digest.FromBytes(data)
		write(filepath.Join("blobs", "sha256", id.Encoded()), data)
		return v1.Descriptor{MediaType: media, Size: int64(len(data)), Digest: id}
	}
	encode := func(v any) []byte {
		t.Helper()
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	var layer bytes.Buffer
	tw := tar.NewWriter(&layer)
	for _, file := range files {
		data, err := os.ReadFile(filepath.Join(root, file))
		if err != nil {
			t.Fatal(err)
		}
		h := tar.Header{Name: filepath.Base(file), Mode: 0555, Uid: 1000, Gid: 1000, Size: int64(len(data)), Format: tar.FormatUSTAR}
		if err := tw.WriteHeader(&h); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	fs := blob(v1.MediaTypeImageLayer, layer.Bytes())
	config := blob(v1.MediaTypeImageConfig, encode(v1.Image{
		Platform: v1.Platform{OS: "linux", Architecture: "amd64"},
		Config:   v1.ImageConfig{User: "1000:1000", WorkingDir: "/", Entrypoint: []string{"./" + filepath.Base(files[0])}, Cmd: args},
		RootFS:   v1.RootFS{Type: "layers", DiffIDs: []digest.Digest{fs.Digest}},
	}))
	version := specs.Versioned{SchemaVersion: 2}
	manifest := blob(v1.MediaTypeImageManifest, encode(v1.Manifest{Versioned: version, Config: config, Layers: []v1.Descriptor{fs}}))
	write("index.json", encode(v1.Index{Versioned: version, Manifests: []v1.Descriptor{manifest}}))
	write("oci-layout", encode(v1.ImageLayout{Version: v1.ImageLayoutVersion}))
	return manifest.Digest.String()
}
