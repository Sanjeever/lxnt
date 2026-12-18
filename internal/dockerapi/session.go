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

	"github.com/Sanjeever/lxnt/internal/oci"
	"github.com/Sanjeever/lxnt/internal/service"
)

// 拉取权限在开放管道前确定，下载时不占用容器操作的锁。
type session struct {
	mu         sync.Mutex                 // 保护镜像列表、网络、容器和事件
	pulling    sync.Mutex                 // 限制同时进行的下载
	allowed    map[oci.HubImage]imagePull // 已授权的清单
	images     []localImage               // 已校验的镜像
	current    *network                   // 会话网络
	containers []*managed                 // 已创建的容器
	history    eventLog                   // 会话事件
}

type managed struct {
	process         *oci.Process // 创建时选定的镜像进程
	name            string
	state           service.State
	aliases         []string
	run             *service.Execution
	exited, removed chan struct{}
}

type containerView struct {
	name     string
	state    service.State
	networks map[string]any
}

func (c *managed) snapshot() service.State {
	if c.run != nil {
		return c.run.Inspect()
	}
	return c.state
}

func (s *session) view(c *managed) containerView {
	return containerView{c.name, c.snapshot(), map[string]any{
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
	port, ok := req.publishedPort()
	if dec.Decode(new(any)) != io.EOF || !req.supported() || !ok {
		failure(w, http.StatusBadRequest, "unsupported container options")
		return
	}
	img := s.lookupImage(req.Image)
	if img == nil {
		failure(w, http.StatusNotFound, "No such image: "+req.Image)
		return
	}
	var id [32]byte
	if _, err := rand.Read(id[:]); err != nil {
		failure(w, http.StatusInternalServerError, err.Error())
		return
	}
	p := img.process
	labels := make(map[string]string)
	maps.Copy(labels, p.Labels)
	maps.Copy(labels, req.Labels)
	c := &managed{
		name: name, process: p, exited: make(chan struct{}), removed: make(chan struct{}),
		state: service.State{
			ID: hex.EncodeToString(id[:]), Created: time.Now().UTC(), ImageID: p.ImageID, Digest: req.Image,
			Command: p.Argv, Labels: labels, Status: "created", GuestPort: port, MountKinds: []string{},
		},
		aliases: req.NetworkingConfig.EndpointsConfig[req.HostConfig.NetworkMode].Aliases,
	}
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
	s.containerEvent(c, "create", nil)
	s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]any{"Id": c.state.ID, "Warnings": []string{}})
}

func (s *session) containerLogs(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	c := s.find(r.PathValue("id"))
	if c == nil {
		s.mu.Unlock()
		failure(w, http.StatusNotFound, "No such container: "+r.PathValue("id"))
		return
	}
	run := c.run
	s.mu.Unlock()
	if run == nil {
		failure(w, http.StatusConflict, "container has not started")
		return
	}
	writeLogs(w, r, run.Logs, run.SubscribeLogs)
}

func (s *session) startContainer(w http.ResponseWriter, r *http.Request) {
	if r.URL.RawQuery != "" || r.ContentLength != 0 {
		failure(w, http.StatusBadRequest, "unsupported container start options")
		return
	}
	s.mu.Lock()
	c := s.find(r.PathValue("id"))
	if c == nil {
		s.mu.Unlock()
		failure(w, http.StatusNotFound, "No such container: "+r.PathValue("id"))
		return
	}
	if c.run != nil {
		status := c.run.Inspect().Status
		s.mu.Unlock()
		if status == "running" {
			w.WriteHeader(http.StatusNotModified)
		} else {
			failure(w, http.StatusConflict, "restart requires a new container")
		}
		return
	}
	c.run = service.Start(c.state, c.process)
	s.containerEvent(c, "start", nil)
	s.mu.Unlock()
	go func() {
		c.run.Wait()
		s.mu.Lock()
		s.reportExit(c, c.run.Inspect())
		s.mu.Unlock()
	}()
	w.WriteHeader(http.StatusNoContent)
}

func (s *session) stopContainer(w http.ResponseWriter, r *http.Request) {
	if r.URL.RawQuery != "" || r.ContentLength != 0 {
		failure(w, http.StatusBadRequest, "unsupported container stop options")
		return
	}
	s.mu.Lock()
	c := s.find(r.PathValue("id"))
	if c == nil {
		s.mu.Unlock()
		failure(w, http.StatusNotFound, "No such container: "+r.PathValue("id"))
		return
	}
	run := c.run
	s.mu.Unlock()
	if run == nil || run.Inspect().Status != "running" {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	run.Stop()
	s.mu.Lock()
	s.reportExit(c, run.Inspect())
	s.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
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
	if c.run != nil {
		state := c.run.Inspect()
		if state.Status == "running" {
			s.mu.Unlock()
			failure(w, http.StatusConflict, "stop the container before removal")
			return
		}
		s.reportExit(c, state)
	}
	i := slices.Index(s.containers, c)
	s.containers = slices.Delete(s.containers, i, i+1)
	s.containerEvent(c, "destroy", nil)
	close(c.removed)
	s.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}
