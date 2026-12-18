package dockerapi

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"sync"
	"time"

	"github.com/Sanjeever/lxnt/internal/service"
)

// 会话只持有启动时校验的镜像。容器名和别名不参与宿主路径解析。
type session struct {
	mu         sync.Mutex
	image      *localImage
	current    *network
	containers []*managed
}

type managed struct {
	name    string
	state   service.State
	aliases []string
}

type containerView struct {
	name     string
	state    service.State
	networks map[string]any
}

func (s *session) view(c *managed) containerView {
	return containerView{c.name, c.state, map[string]any{
		s.current.Name: map[string]any{"NetworkID": s.current.ID, "Aliases": c.aliases},
	}}
}

func (s *session) find(id string) *managed {
	for _, c := range s.containers {
		if id == c.name || id == c.state.ID {
			return c
		}
	}
	return nil
}

func (s *session) listContainers(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	views := make([]containerView, 0, len(s.containers))
	for _, c := range s.containers {
		views = append(views, s.view(c))
	}
	s.mu.Unlock()
	writeList(w, r, views)
}

func (s *session) inspectContainer(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	c := s.find(r.PathValue("id"))
	if c == nil {
		s.mu.Unlock()
		failure(w, http.StatusNotFound, "No such container: "+r.PathValue("id"))
		return
	}
	v := s.view(c)
	s.mu.Unlock()
	writeInspect(w, r, v.name, v.state, v.networks)
}

func (s *session) createContainer(w http.ResponseWriter, r *http.Request) {
	q, err := url.ParseQuery(r.URL.RawQuery)
	name := q.Get("name")
	if err != nil || len(q) != 1 || len(q["name"]) != 1 || !networkName.MatchString(name) {
		failure(w, http.StatusBadRequest, "expected one container name")
		return
	}
	var req createRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		failure(w, http.StatusBadRequest, "invalid container request: "+err.Error())
		return
	}
	if dec.Decode(new(any)) != io.EOF || !req.supported() {
		failure(w, http.StatusBadRequest, "unsupported container options")
		return
	}
	if req.Image != s.image.reference {
		failure(w, http.StatusNotFound, "No such image: "+req.Image)
		return
	}
	var id [32]byte
	if _, err := rand.Read(id[:]); err != nil {
		failure(w, http.StatusInternalServerError, err.Error())
		return
	}
	p := s.image.process
	labels := make(map[string]string)
	maps.Copy(labels, p.Labels)
	maps.Copy(labels, req.Labels)
	c := &managed{name: name, state: service.State{
		ID: hex.EncodeToString(id[:]), Created: time.Now().UTC(), ImageID: p.ImageID, Digest: req.Image,
		Command: p.Argv, Labels: labels, Status: "created",
	}, aliases: req.NetworkingConfig.EndpointsConfig[req.HostConfig.NetworkMode].Aliases}
	s.mu.Lock()
	if s.current == nil || req.HostConfig.NetworkMode != s.current.Name {
		s.mu.Unlock()
		failure(w, http.StatusNotFound, "session network not found")
		return
	}
	if s.find(name) != nil || len(s.containers) >= 2 {
		s.mu.Unlock()
		failure(w, http.StatusConflict, "container name in use or session limit reached")
		return
	}
	s.containers = append(s.containers, c)
	s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]any{"Id": c.state.ID, "Warnings": []string{}})
}

func (s *session) stopContainer(w http.ResponseWriter, r *http.Request) {
	if r.URL.RawQuery != "" {
		failure(w, http.StatusBadRequest, "unsupported container stop options")
		return
	}
	s.mu.Lock()
	c := s.find(r.PathValue("id"))
	s.mu.Unlock()
	if c == nil {
		failure(w, http.StatusNotFound, "No such container: "+r.PathValue("id"))
		return
	}
	w.WriteHeader(http.StatusNotModified)
}

func (s *session) removeContainer(w http.ResponseWriter, r *http.Request) {
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || len(q) != 0 && (len(q) != 1 || len(q["force"]) != 1 || q.Get("force") != "1") {
		failure(w, http.StatusBadRequest, "unsupported container removal options")
		return
	}
	s.mu.Lock()
	c := s.find(r.PathValue("id"))
	if c == nil {
		s.mu.Unlock()
		failure(w, http.StatusNotFound, "No such container: "+r.PathValue("id"))
		return
	}
	i := slices.Index(s.containers, c)
	s.containers = slices.Delete(s.containers, i, i+1)
	s.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}
