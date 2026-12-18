package dockerapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/Sanjeever/lxnt/internal/oci"
)

type localImage struct {
	reference string
	process   *oci.Process
}

// Session 在开放管道前验证并加载镜像。请求中的名称不参与宿主路径解析。
func Session(reference, layout string) (http.Handler, error) {
	var image *localImage
	if reference != "" || layout != "" {
		name, digest, ok := strings.Cut(reference, "@")
		if !ok || name == "" || layout == "" {
			return nil, fmt.Errorf("expected image name@sha256:<digest> and local layout")
		}
		p, err := oci.Load(layout, digest)
		if err != nil {
			return nil, err
		}
		image = &localImage{reference, p}
	}
	return routes(container{}, &session{image: image}), nil
}

func (s *session) listImages(w http.ResponseWriter, r *http.Request) {
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		failure(w, http.StatusBadRequest, "invalid image query")
		return
	}
	var dangling bool
	for key, values := range q {
		if len(values) != 1 {
			failure(w, http.StatusBadRequest, "duplicate image option "+key)
			return
		}
		switch key {
		case "all":
			// 会话没有中间镜像，两种取值对应同一份列表。
			if _, err := strconv.ParseBool(values[0]); err != nil {
				failure(w, http.StatusBadRequest, "invalid all option")
				return
			}
		case "only_ids":
			if values[0] != "0" {
				failure(w, http.StatusBadRequest, "unsupported only_ids option")
				return
			}
		case "filters":
			filters, ok := decodeFilters(values[0])
			if !ok {
				failure(w, http.StatusBadRequest, "invalid image filters")
				return
			}
			for name, flags := range filters {
				if name != "dangling" || len(flags) != 1 || !flags["true"] && !flags["false"] {
					failure(w, http.StatusBadRequest, "unsupported image filter "+name)
					return
				}
				dangling = flags["true"]
			}
		default:
			failure(w, http.StatusBadRequest, "unsupported image option "+key)
			return
		}
	}
	items := []map[string]any{}
	if s != nil && s.image != nil && !dangling {
		p := s.image.process
		s.mu.Lock()
		count := len(s.containers)
		s.mu.Unlock()
		items = append(items, map[string]any{
			"Id": p.ImageID, "ParentId": "", "RepoTags": []string{}, "RepoDigests": []string{s.image.reference},
			"Created": p.Created.Unix(), "Size": p.LayerBytes, "SharedSize": -1, "Labels": p.Labels, "Containers": count,
		})
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(items)
}

func (img *localImage) inspect(w http.ResponseWriter, r *http.Request) {
	key, ok := strings.CutSuffix(r.PathValue("path"), "/json")
	p := img.process
	if !ok || key != img.reference && key != p.ImageID {
		failure(w, http.StatusNotFound, "No such image: "+key)
		return
	}
	if r.URL.RawQuery != "" {
		failure(w, http.StatusBadRequest, "unsupported image inspect options")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	item := map[string]any{
		"Id": p.ImageID, "RepoDigests": []string{img.reference}, "Config": p.ImageConfig,
		"Architecture": "amd64", "Os": "linux", "Size": p.LayerBytes,
	}
	if !p.Created.IsZero() {
		item["Created"] = p.Created
	}
	json.NewEncoder(w).Encode(item)
}
