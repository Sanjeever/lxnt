package dockerapi

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
)

// 宿主目录由服务端新建。客户端只可引用此次会话返回的卷名。
func (s *session) createVolume(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name, Driver       string
		DriverOpts, Labels map[string]string
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10))
	dec.DisallowUnknownFields()
	if r.URL.RawQuery != "" || dec.Decode(&req) != nil || dec.Decode(new(any)) != io.EOF ||
		req.Name != "" || req.Driver != "" && req.Driver != "local" || len(req.DriverOpts) != 0 || len(req.Labels) != 0 {
		failure(w, http.StatusBadRequest, "expected an anonymous local volume without options")
		return
	}
	s.mu.Lock()
	if s.volume != "" {
		s.mu.Unlock()
		failure(w, http.StatusConflict, "session volume already exists")
		return
	}
	dir, err := os.MkdirTemp(s.volumeRoot, "lxnt-volume-")
	if err != nil {
		s.mu.Unlock()
		failure(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.volume = dir
	s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]string{"Name": filepath.Base(dir), "Driver": "local", "Scope": "local"})
}

func (s *session) removeVolume(w http.ResponseWriter, r *http.Request) {
	if r.URL.RawQuery != "" || r.ContentLength != 0 {
		failure(w, http.StatusBadRequest, "unsupported volume removal options")
		return
	}
	s.mu.Lock()
	if s.volume == "" || filepath.Base(s.volume) != r.PathValue("id") {
		s.mu.Unlock()
		failure(w, http.StatusNotFound, "session volume not found")
		return
	}
	for _, c := range s.containers {
		if c.resources.Volume != "" {
			s.mu.Unlock()
			failure(w, http.StatusConflict, "volume is in use")
			return
		}
	}
	if err := os.RemoveAll(s.volume); err != nil {
		s.mu.Unlock()
		failure(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.volume = ""
	s.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}
