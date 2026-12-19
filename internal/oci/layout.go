// Package oci 读取 OCI 镜像，所有内容在交给运行器之前完成校验。
package oci

import (
	"bytes"
	"compress/gzip"
	_ "crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/opencontainers/go-digest"
	v1 "github.com/opencontainers/image-spec/specs-go/v1"
)

const (
	maxJSON          = 1 << 20
	maxLayers        = 32
	maxLayerBytes    = 32 << 20
	maxExpandedBytes = 48 << 20
)

type image struct {
	configID   string         // 镜像配置摘要
	created    time.Time      // 镜像创建时间
	config     v1.ImageConfig // 原始镜像配置
	layers     [][]byte       // 本地布局的解压层
	layerBytes int64          // 实际通过校验的解压字节总量
}

func resolve(dir, pin string) (*image, error) {
	id, err := digest.Parse(pin)
	if err != nil || id.Algorithm() != digest.SHA256 {
		return nil, fmt.Errorf("expected a sha256 manifest digest, got %q", pin)
	}
	var layout v1.ImageLayout
	if err := readJSON(dir, v1.ImageLayoutFile, &layout); err != nil {
		return nil, err
	}
	if layout.Version != v1.ImageLayoutVersion {
		return nil, fmt.Errorf("unsupported OCI layout version %q", layout.Version)
	}
	var index v1.Index
	if err := readJSON(dir, v1.ImageIndexFile, &index); err != nil {
		return nil, err
	}
	if index.SchemaVersion != 2 || index.MediaType != "" && index.MediaType != v1.MediaTypeImageIndex {
		return nil, fmt.Errorf("invalid OCI image index")
	}
	for _, desc := range index.Manifests {
		if desc.Digest != id {
			continue
		}
		if p := desc.Platform; p != nil && (p.OS != "linux" || p.Architecture != "amd64") {
			return nil, fmt.Errorf("unsupported index platform %s/%s", p.OS, p.Architecture)
		}
		if desc.MediaType != v1.MediaTypeImageManifest {
			return nil, fmt.Errorf("unsupported manifest type %q", desc.MediaType)
		}
		read := blobReader(func(id digest.Digest, size int64) ([]byte, error) {
			return readRegular(filepath.Join(dir, v1.ImageBlobsDir, "sha256", id.Encoded()), size)
		})
		raw, err := read.blob(desc, maxJSON)
		if err != nil {
			return nil, err
		}
		var layers [][]byte
		img, err := read.manifest(raw, maxLayerBytes, maxExpandedBytes, func(r io.Reader, _ int64) error {
			data, err := io.ReadAll(r)
			layers = append(layers, data)
			return err
		})
		if err != nil {
			return nil, err
		}
		img.layers = layers
		return img, nil
	}
	return nil, fmt.Errorf("manifest %s not found in OCI index", id)
}

type blobReader func(digest.Digest, int64) ([]byte, error)

func (read blobReader) manifest(raw []byte, stored, maxExpanded int64, consume func(io.Reader, int64) error) (*image, error) {
	var manifest v1.Manifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return nil, fmt.Errorf("decode manifest: %w", err)
	}
	if manifest.SchemaVersion != 2 || manifest.MediaType != "" && manifest.MediaType != v1.MediaTypeImageManifest ||
		manifest.Config.MediaType != v1.MediaTypeImageConfig || len(manifest.Layers) == 0 || len(manifest.Layers) > maxLayers {
		return nil, fmt.Errorf("expected an OCI image manifest with 1 to %d layers", maxLayers)
	}
	raw, err := read.blob(manifest.Config, maxJSON)
	if err != nil {
		return nil, fmt.Errorf("image config: %w", err)
	}
	var config v1.Image
	if err := json.Unmarshal(raw, &config); err != nil {
		return nil, fmt.Errorf("decode image config: %w", err)
	}
	if config.OS != "linux" || config.Architecture != "amd64" {
		return nil, fmt.Errorf("unsupported image platform %s/%s", config.OS, config.Architecture)
	}
	if config.RootFS.Type != "layers" || len(config.RootFS.DiffIDs) != len(manifest.Layers) {
		return nil, fmt.Errorf("rootfs does not match manifest layers")
	}
	img := &image{configID: manifest.Config.Digest.String(), config: config.Config}
	if config.Created != nil {
		img.created = *config.Created
	}
	expanded := maxExpanded
	for i, layer := range manifest.Layers {
		if layer.MediaType != v1.MediaTypeImageLayer && layer.MediaType != v1.MediaTypeImageLayerGzip {
			return nil, fmt.Errorf("unsupported layer %d type %q", i, layer.MediaType)
		}
		data, err := read.blob(layer, stored)
		if err != nil {
			return nil, fmt.Errorf("layer %d: %w", i, err)
		}
		stored -= int64(len(data))
		var src io.Reader = bytes.NewReader(data)
		var z *gzip.Reader
		if layer.MediaType == v1.MediaTypeImageLayerGzip {
			z, err = gzip.NewReader(src)
			if err != nil {
				return nil, fmt.Errorf("gzip layer %d: %w", i, err)
			}
			src = z
		}
		// tar 读取器可在尾部填充之前结束。整个解压流都要计入额度并校验 DiffID。
		hash := digest.SHA256.Digester()
		limit := &io.LimitedReader{R: src, N: expanded + 1}
		stream := io.TeeReader(limit, hash.Hash())
		applyErr := consume(stream, expanded)
		_, err = io.Copy(io.Discard, stream)
		if z != nil {
			z.Close()
		}
		if err != nil {
			return nil, fmt.Errorf("decompress layer %d: %w", i, err)
		}
		expanded = limit.N - 1
		if expanded < 0 {
			return nil, fmt.Errorf("expanded layers exceed %d bytes", maxExpanded)
		}
		if hash.Digest() != config.RootFS.DiffIDs[i] {
			return nil, fmt.Errorf("layer %d DiffID mismatch", i)
		}
		if applyErr != nil {
			return nil, fmt.Errorf("apply layer %d: %w", i, applyErr)
		}
	}
	img.layerBytes = maxExpanded - expanded
	return img, nil
}

func readJSON(dir, name string, dst any) error {
	raw, err := readRegular(filepath.Join(dir, name), maxJSON)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return fmt.Errorf("decode %s: %w", name, err)
	}
	return nil
}

func (read blobReader) blob(desc v1.Descriptor, limit int64) ([]byte, error) {
	if desc.Digest.Validate() != nil || desc.Digest.Algorithm() != digest.SHA256 {
		return nil, fmt.Errorf("invalid sha256 blob digest %q", desc.Digest)
	}
	if desc.Size < 0 || desc.Size > limit {
		return nil, fmt.Errorf("blob %s size %d outside remaining limit %d", desc.Digest, desc.Size, limit)
	}
	data, err := read(desc.Digest, desc.Size)
	if err != nil {
		return nil, err
	}
	if int64(len(data)) != desc.Size {
		return nil, fmt.Errorf("blob %s size mismatch", desc.Digest)
	}
	if digest.FromBytes(data) != desc.Digest {
		return nil, fmt.Errorf("blob %s digest mismatch", desc.Digest)
	}
	return data, nil
}

func readRegular(path string, limit int64) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > limit {
		return nil, fmt.Errorf("expected a regular file of at most %d bytes at %q", limit, path)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, fmt.Errorf("%q exceeds %d bytes", path, limit)
	}
	return b, nil
}
