package dockerapi

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
)

type sessionVolume struct {
	Name   string            // Docker 客户端使用的卷名
	Driver string            // 会话支持的本地存储驱动
	Scope  string            // 卷仅在本机可用
	Labels map[string]string // Compose 项目和卷标签
	dir    string            // 宿主私有目录，不能由客户端指定或通过 API 返回
}

// 调用方持有会话锁。即使指定了卷名，宿主目录也由系统独立生成。
func (s *session) allocateVolume(name string, labels map[string]string) (sessionVolume, error) {
	dir, err := os.MkdirTemp(s.volumeRoot, "lxnt-volume-")
	if err != nil {
		return sessionVolume{}, err
	}
	if name == "" {
		name = filepath.Base(dir)
		if _, exists := s.volumes[name]; exists {
			if err := os.Remove(dir); err != nil {
				return sessionVolume{}, err
			}
			return sessionVolume{}, os.ErrExist
		}
	}
	if s.volumes == nil {
		s.volumes = make(map[string]sessionVolume)
	}
	v := sessionVolume{Name: name, Driver: "local", Scope: "local", Labels: labels, dir: dir}
	s.volumes[name] = v
	return v, nil
}

func (c *managed) mountVolume(v sessionVolume) {
	c.resources.Volume = filepath.Join(v.dir, "data")
	c.state.MountKinds = []string{"volume"}
	c.state.VolumeDir = c.process.VolumeDir
	c.state.VolumeName = v.Name
}

func (s *session) deleteVolume(name string) error {
	v, ok := s.volumes[name]
	if !ok {
		return os.ErrNotExist
	}
	if err := os.RemoveAll(v.dir); err != nil {
		return err
	}
	delete(s.volumes, name)
	return nil
}

func (s *session) inspectVolume(w http.ResponseWriter, r *http.Request) {
	if r.URL.RawQuery != "" {
		failure(w, http.StatusBadRequest, "unsupported volume inspect options")
		return
	}
	s.mu.Lock()
	v, ok := s.volumes[r.PathValue("id")]
	s.mu.Unlock()
	if !ok {
		failure(w, http.StatusNotFound, "session volume not found")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func (s *session) listVolumes(w http.ResponseWriter, r *http.Request) {
	if r.URL.RawQuery != "" {
		failure(w, http.StatusBadRequest, "unsupported volume list options")
		return
	}
	s.mu.Lock()
	items := make([]sessionVolume, 0, len(s.volumes))
	for _, v := range s.volumes {
		items = append(items, v)
	}
	s.mu.Unlock()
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
		req.Name != "" && !networkName.MatchString(req.Name) || req.Driver != "" && req.Driver != "local" || len(req.DriverOpts) != 0 {
		failure(w, http.StatusBadRequest, "expected a local volume without driver options")
		return
	}
	s.mu.Lock()
	v, exists := s.volumes[req.Name]
	if !exists {
		if len(s.volumes) >= max(1, s.volumeCount) {
			s.mu.Unlock()
			failure(w, http.StatusConflict, "session volume limit reached")
			return
		}
		var err error
		v, err = s.allocateVolume(req.Name, req.Labels)
		if err != nil {
			s.mu.Unlock()
			failure(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(v)
}

func (s *session) removeVolume(w http.ResponseWriter, r *http.Request) {
	if r.URL.RawQuery != "" && r.URL.RawQuery != "force=1" || r.ContentLength != 0 {
		failure(w, http.StatusBadRequest, "unsupported volume removal options")
		return
	}
	s.mu.Lock()
	name := r.PathValue("id")
	if _, ok := s.volumes[name]; !ok {
		s.mu.Unlock()
		failure(w, http.StatusNotFound, "session volume not found")
		return
	}
	for _, c := range s.containers {
		if c.state.VolumeName == name {
			s.mu.Unlock()
			failure(w, http.StatusConflict, "volume is in use")
			return
		}
	}
	if err := s.deleteVolume(name); err != nil {
		s.mu.Unlock()
		failure(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}
