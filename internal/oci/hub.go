package oci

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/Sanjeever/lxnt/internal/linux"
	"github.com/opencontainers/go-digest"
	v1 "github.com/opencontainers/image-spec/specs-go/v1"
)

// HubImage 限定为 Docker Hub 官方仓库的直接清单，不能由请求指定宿主或下载地址。
type HubImage struct {
	name string        // library 下的仓库名
	pin  digest.Digest // 用户授权的清单摘要
}

var libraryName = regexp.MustCompile(`^[a-z0-9]+([._-][a-z0-9]+)*$`)

func ParseHubImage(ref string) (HubImage, error) {
	name, pin, _ := strings.Cut(strings.TrimPrefix(ref, "docker.io/library/"), "@")
	id, err := digest.Parse(pin)
	if len(name) > 247 || !libraryName.MatchString(name) || err != nil || id.Algorithm() != digest.SHA256 {
		return HubImage{}, fmt.Errorf("expected docker.io/library/name@sha256:<digest>")
	}
	return HubImage{name, id}, nil
}

func (h HubImage) String() string {
	return "docker.io/library/" + h.name + "@" + h.pin.String()
}

func (h HubImage) Pull(ctx context.Context, large bool) (*Process, error) {
	client := &http.Client{Timeout: 45 * time.Second, CheckRedirect: hubRedirect}
	return h.pull(ctx, client, large)
}

func hubRedirect(req *http.Request, via []*http.Request) error {
	if len(via) > 5 || req.URL.Scheme != "https" || req.URL.User != nil {
		return http.ErrUseLastResponse
	}
	// 镜像层可能跳转到带签名的 CDN 地址，不能转发仓库令牌。
	req.Header.Del("Authorization")
	req.Header.Del("Referer")
	return nil
}

func (h HubImage) pull(ctx context.Context, client *http.Client, large bool) (*Process, error) {
	repo := "library/" + h.name
	q := url.Values{"service": {"registry.docker.io"}, "scope": {"repository:" + repo + ":pull"}}
	raw, err := hubGet(ctx, client, "https://auth.docker.io/token?"+q.Encode(), "", maxJSON)
	if err != nil {
		return nil, fmt.Errorf("Docker Hub token: %w", err)
	}
	var auth struct {
		Token string `json:"token"` // 匿名拉取令牌
	}
	if json.Unmarshal(raw, &auth) != nil || auth.Token == "" {
		return nil, fmt.Errorf("invalid Docker Hub token response")
	}
	base := "https://registry-1.docker.io/v2/" + repo
	raw, err = hubGet(ctx, client, base+"/manifests/"+h.pin.String(), auth.Token, maxJSON)
	if err != nil {
		return nil, fmt.Errorf("manifest %s: %w", h.pin, err)
	}
	if digest.FromBytes(raw) != h.pin {
		return nil, fmt.Errorf("manifest %s digest mismatch", h.pin)
	}
	read := blobReader(func(id digest.Digest, size int64) ([]byte, error) {
		return hubGet(ctx, client, base+"/blobs/"+id.String(), auth.Token, size)
	})
	return read.pullManifest(raw, large)
}

func (read blobReader) pullManifest(raw []byte, large bool) (*Process, error) {
	stored, expanded := int64(maxLayerBytes), int64(maxExpandedBytes)
	maxFiles := linux.MaxFiles
	if large {
		stored, expanded = 192<<20, 512<<20
		maxFiles = linux.MaxLargeFiles
	}
	// 拉取期间的文件表仅在所有层和 DiffID 校验通过之后才能交给会话。
	tree := layerTree{retainSetID: true}
	img, err := read.manifest(raw, stored, expanded, func(r io.Reader, remaining int64) error {
		return tree.apply(r, remaining, expanded, maxFiles)
	})
	if err != nil {
		return nil, err
	}
	return img.prepare(Options{ImageUser: true}, &tree, img.layerBytes)
}

func hubGet(ctx context.Context, client *http.Client, endpoint, token string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Accept-Encoding", "identity")
		if strings.Contains(req.URL.Path, "/manifests/") {
			req.Header.Set("Accept", v1.MediaTypeImageManifest)
		}
	}
	resp, err := client.Do(req)
	if err != nil {
		// url.Error 的 URL 可能包含 CDN 签名。
		if e, ok := err.(*url.Error); ok {
			return nil, e.Err
		}
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d %s", resp.StatusCode, http.StatusText(resp.StatusCode))
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("response exceeds %d bytes", limit)
	}
	return data, nil
}
