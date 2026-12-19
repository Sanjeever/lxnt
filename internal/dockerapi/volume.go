package dockerapi

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
)

// 调用方持有会话锁。卷名由服务端生成，客户端无法指定宿主路径。
func (s *session) allocateVolume() error {
	dir, err := os.MkdirTemp(s.volumeRoot, "lxnt-volume-")
	if err != nil {
		return err
	}
	s.volume = dir
	return nil
}

func (c *managed) mountVolume(dir string) {
	c.resources.Volume = filepath.Join(dir, "data")
	c.state.MountKinds = []string{"volume"}
	c.state.VolumeDir = c.process.VolumeDir
	c.state.VolumeName = filepath.Base(dir)
}

func (s *session) deleteVolume() error {
	if err := os.RemoveAll(s.volume); err != nil {
		return err
	}
	s.volume = ""
	return nil
}

func volumeInfo(dir string) map[string]string {
	return map[string]string{"Name": filepath.Base(dir), "Driver": "local", "Scope": "local"}
}

func (s *session) listVolumes(w http.ResponseWriter, r *http.Request) {
	if r.URL.RawQuery != "" {
		failure(w, http.StatusBadRequest, "unsupported volume list options")
		return
	}
	s.mu.Lock()
	dir := s.volume
	s.mu.Unlock()
	items := []map[string]string{}
	if dir != "" {
		items = append(items, volumeInfo(dir))
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"Volumes": items})
}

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
	if err := s.allocateVolume(); err != nil {
		s.mu.Unlock()
		failure(w, http.StatusInternalServerError, err.Error())
		return
	}
	dir := s.volume
	s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(volumeInfo(dir))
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
	if err := s.deleteVolume(); err != nil {
		s.mu.Unlock()
		failure(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}
