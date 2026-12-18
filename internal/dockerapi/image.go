package dockerapi

import (
	"encoding/json"
	"fmt"
	"net/http"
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
	json.NewEncoder(w).Encode(map[string]any{
		"Id": p.ImageID, "RepoDigests": []string{img.reference}, "Config": p.ImageConfig,
		"Architecture": "amd64", "Os": "linux",
	})
}
