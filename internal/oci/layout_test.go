package oci

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/opencontainers/go-digest"
	"github.com/opencontainers/image-spec/specs-go"
	v1 "github.com/opencontainers/image-spec/specs-go/v1"
)

func encode(t *testing.T, value any) []byte {
	t.Helper()
	b, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func put(t *testing.T, dir, name string, data []byte) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
		t.Fatal(err)
	}
}

func putBlob(t *testing.T, dir, media string, data []byte) v1.Descriptor {
	t.Helper()
	id := digest.FromBytes(data)
	put(t, dir, filepath.Join("blobs", "sha256", id.Encoded()), data)
	return v1.Descriptor{MediaType: media, Digest: id, Size: int64(len(data))}
}

func layout(t *testing.T, change func(*v1.Image, *v1.Manifest)) (string, string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "blobs", "sha256"), 0700); err != nil {
		t.Fatal(err)
	}
	put(t, dir, "oci-layout", []byte(`{"imageLayoutVersion":"1.0.0"}`))
	var compressed bytes.Buffer
	z := gzip.NewWriter(&compressed)
	if _, err := z.Write([]byte("top")); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	version := specs.Versioned{SchemaVersion: 2}
	manifest := v1.Manifest{Versioned: version, Layers: []v1.Descriptor{
		putBlob(t, dir, v1.MediaTypeImageLayer, []byte("base")),
		putBlob(t, dir, v1.MediaTypeImageLayerGzip, compressed.Bytes()),
	}}
	config := v1.Image{
		Platform: v1.Platform{OS: "linux", Architecture: "amd64"},
		Config:   v1.ImageConfig{Entrypoint: []string{"/app"}, Cmd: []string{"demo"}},
		RootFS:   v1.RootFS{Type: "layers", DiffIDs: []digest.Digest{digest.FromString("base"), digest.FromString("top")}},
	}
	if change != nil {
		change(&config, &manifest)
	}
	manifest.Config = putBlob(t, dir, v1.MediaTypeImageConfig, encode(t, config))
	desc := putBlob(t, dir, v1.MediaTypeImageManifest, encode(t, manifest))
	index := v1.Index{Versioned: version, Manifests: []v1.Descriptor{{Digest: digest.FromString("other")}, desc}}
	put(t, dir, "index.json", encode(t, index))
	return dir, desc.Digest.String()
}

func TestResolve(t *testing.T) {
	created := time.Unix(1700000000, 0).UTC()
	dir, pin := layout(t, func(c *v1.Image, _ *v1.Manifest) { c.Created = &created })
	img, err := resolve(dir, pin)
	if err != nil {
		t.Fatal(err)
	}
	if !img.created.Equal(created) || len(img.layers) != 2 || string(img.layers[0]) != "base" || string(img.layers[1]) != "top" ||
		img.config.Entrypoint[0] != "/app" || img.config.Cmd[0] != "demo" {
		t.Fatalf("unexpected image %+v", img)
	}
	for _, bad := range []string{"latest", "sha256:../escape", digest.FromString("absent").String()} {
		if _, err := resolve(dir, bad); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
	put(t, dir, filepath.Join("blobs", "sha256", digest.FromString("base").Encoded()), []byte("BASE"))
	if _, err := resolve(dir, pin); err == nil || !strings.Contains(err.Error(), "digest mismatch") {
		t.Fatalf("corrupt layer: %v", err)
	}
}

func TestExpandedLayerBudget(t *testing.T) {
	// 重复引用同一小型压缩块，每次都要计入解压总量。
	data := make([]byte, 2<<20)
	var compressed bytes.Buffer
	z := gzip.NewWriter(&compressed)
	if _, err := z.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	desc := v1.Descriptor{
		MediaType: v1.MediaTypeImageLayerGzip, Digest: digest.FromBytes(compressed.Bytes()), Size: int64(compressed.Len()),
	}
	for _, count := range []int{24, 25} {
		dir, pin := layout(t, func(c *v1.Image, m *v1.Manifest) {
			m.Layers, c.RootFS.DiffIDs = nil, nil
			id := digest.FromBytes(data)
			for range count {
				m.Layers = append(m.Layers, desc)
				c.RootFS.DiffIDs = append(c.RootFS.DiffIDs, id)
			}
		})
		putBlob(t, dir, v1.MediaTypeImageLayerGzip, compressed.Bytes())
		_, err := resolve(dir, pin)
		if count == 24 && err != nil {
			t.Fatal(err)
		}
		if count == 25 && (err == nil || !strings.Contains(err.Error(), "expanded layers exceed")) {
			t.Fatalf("expected expansion limit, got %v", err)
		}
	}
}

func TestRejectInvalidImage(t *testing.T) {
	for _, tc := range []struct {
		want   string
		change func(*v1.Image, *v1.Manifest)
	}{
		{"platform", func(c *v1.Image, m *v1.Manifest) { c.Architecture = "arm64" }},
		{"rootfs", func(c *v1.Image, m *v1.Manifest) { c.RootFS.DiffIDs = nil }},
		{"DiffID", func(c *v1.Image, m *v1.Manifest) { c.RootFS.DiffIDs[1] = m.Layers[1].Digest }},
		{"size mismatch", func(c *v1.Image, m *v1.Manifest) { m.Layers[0].Size++ }},
		{"remaining limit", func(c *v1.Image, m *v1.Manifest) { m.Layers[1].Size = maxLayerBytes }},
		{"invalid sha256", func(c *v1.Image, m *v1.Manifest) { m.Layers[1].Digest = "sha256:../../outside" }},
		{"gzip", func(c *v1.Image, m *v1.Manifest) { m.Layers[0].MediaType = v1.MediaTypeImageLayerGzip }},
		{"unsupported layer", func(c *v1.Image, m *v1.Manifest) { m.Layers[1].MediaType = "unknown" }},
	} {
		t.Run(tc.want, func(t *testing.T) {
			dir, pin := layout(t, tc.change)
			if _, err := resolve(dir, pin); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want %q, got %v", tc.want, err)
			}
		})
	}
}
