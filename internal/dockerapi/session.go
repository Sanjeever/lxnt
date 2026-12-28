package dockerapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Sanjeever/lxnt/internal/linux"
	"github.com/Sanjeever/lxnt/internal/oci"
	"github.com/Sanjeever/lxnt/internal/service"
)

// 拉取权限在开放管道前确定，下载时不占用容器操作的锁。
type session struct {
	dynamicMiB   int                        // 管道启动者设置的来宾动态内存预算
	writableMiB  int                        // 管道启动者设置的可写文件预算
	forks        int32                      // 启动者授权的累计 fork 上限
	threads      int                        // 启动者授权的每进程存活线程上限
	intelVendor  bool                       // 由管道启动者选择的虚拟 CPU 厂商
	x86V2        bool                       // 由管道启动者选择的 x86-64-v2 特性位
	imageSearch  bool                       // 是否允许来宾 UID 0 列出和搜索镜像目录
	forward      LoopbackForward            // 私有网络的固定宿主入口，零值禁止转发
	allowEnv     map[string]bool            // 会话允许客户端添加的来宾变量名
	instructions uint64                     // 启动者授权的容器指令上限
	bindFile     string                     // 授权的宿主文件路径
	bindTarget   string                     // 对应的来宾挂载点
	volumeRoot   string                     // 用户授权的宿主卷存储目录
	volumeItems  int                        // 管道启动者授权的卷条目上限
	volumeCount  int                        // 管道启动者授权的卷数，零值允许一个
	volumes      map[string]sessionVolume   // 会话内卷名对应的宿主私有存储
	mu           sync.Mutex                 // 保护镜像列表、网络、容器和事件
	pulling      sync.Mutex                 // 限制同时进行的下载
	allowed      map[oci.HubImage]imagePull // 已授权的清单
	images       []localImage               // 已校验的镜像
	tags         map[string]string          // 官方仓库名和标签到本地已验证清单的映射
	current      *network                   // 会话网络
	containers   []*managed                 // 已创建的容器
	history      eventLog                   // 会话事件
}

type managed struct {
	anonymousVolume bool              // 镜像卷由本次创建分配，删除容器时可随之移除
	next            *exitNotice       // 等待下一次来宾退出的订阅者，跨自动重启分代
	env             []string          // 此容器的来宾环境，创建后只读
	resources       service.Resources // 启动时传给服务的独立资源
	autoRemove      bool              // 退出时移除，保留已订阅的等待结果
	openStdin       bool              // 是否需要先连接标准输入
	attached        *attachment       // 启动前建立的非终端连接
	network         *network          // 自定义网络，默认隔离时为空
	process         *oci.Process      // 创建时选定的镜像进程
	name            string
	state           service.State
	aliases         []string
	run             *service.Execution
	exited, removed chan struct{}
}

type containerView struct {
	env      []string // inspect 返回的来宾环境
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
	networks := map[string]any{}
	if c.network != nil {
		view := map[string]any{"NetworkID": c.network.ID, "Aliases": c.aliases}
		if c.resources.Endpoint != nil {
			view["IPAddress"] = c.resources.Endpoint.Address()
		}
		networks[c.network.Name] = view
	}
	return containerView{name: c.name, state: c.snapshot(), networks: networks, env: c.env}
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
	v.writeInspect(w, r)
}

func (s *session) createContainer(w http.ResponseWriter, r *http.Request) {
	q, err := url.ParseQuery(r.URL.RawQuery)
	name := q.Get("name")
	if err != nil || len(q) != 0 && (len(q) != 1 || len(q["name"]) != 1 || !networkName.MatchString(name)) {
		failure(w, http.StatusBadRequest, "invalid container name")
		return
	}
	var req createRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		failure(w, http.StatusBadRequest, "invalid container request: "+err.Error())
		return
	}
	if dec.Decode(new(any)) != io.EOF {
		failure(w, http.StatusBadRequest, "unexpected data after container request")
		return
	}
	img := s.lookupImage(req.Image)
	if img == nil {
		failure(w, http.StatusNotFound, "No such image: "+req.Image)
		return
	}
	p := img.process
	env, err := req.environment(p.Env, s.allowEnv)
	if err != nil {
		failure(w, http.StatusBadRequest, err.Error())
		return
	}
	pulled := len(s.allowed) != 0
	shm := req.HostConfig.ShmSize
	if shm != 0 && (!pulled || shm < 0 || shm > linux.MaxShmSize || shm%4096 != 0 ||
		p.VolumeDir == "dev" || p.VolumeDir == "dev/shm" || strings.HasPrefix(p.VolumeDir, "dev/shm/")) {
		failure(w, http.StatusBadRequest, "unsupported container shared memory size or mount")
		return
	}
	forward := s.forward.Image != "" && s.forward.Image == img.reference && req.HostConfig.NetworkMode != "default"
	port, host, ok := req.publishedPort(pulled, forward)
	if !ok {
		failure(w, http.StatusBadRequest, "unsupported container port binding")
		return
	}
	if !req.supported(pulled) {
		failure(w, http.StatusBadRequest, "unsupported container options")
		return
	}
	var id [32]byte
	if _, err := rand.Read(id[:]); err != nil {
		failure(w, http.StatusInternalServerError, err.Error())
		return
	}
	if name == "" {
		name = "lxnt-" + hex.EncodeToString(id[:6])
	}
	labels := make(map[string]string)
	maps.Copy(labels, p.Labels)
	maps.Copy(labels, req.Labels)
	c := &managed{
		autoRemove: req.HostConfig.AutoRemove, openStdin: req.OpenStdin,
		name: name, process: p, env: env, exited: make(chan struct{}), removed: make(chan struct{}),
		state: service.State{
			ShmSize:       int(shm),
			RestartAlways: req.HostConfig.RestartPolicy.Name == "always",
			Instructions:  s.instructions,
			ID:            hex.EncodeToString(id[:]), Created: time.Now().UTC(), ImageID: p.ImageID, Digest: req.Image,
			Command: p.Argv, Labels: labels, Status: "created", GuestPort: port, MountKinds: []string{},
		},
		aliases: req.NetworkingConfig.EndpointsConfig[req.HostConfig.NetworkMode].Aliases,
	}
	s.mu.Lock()
	c.resources.HostPort = host
	var volume, target string
	if mounts := req.HostConfig.Mounts; len(mounts) != 0 {
		m := mounts[0]
		if len(mounts) != 1 || len(req.HostConfig.Binds) != 0 {
			s.mu.Unlock()
			failure(w, http.StatusBadRequest, "expected one container mount")
			return
		}
		switch {
		case m.Type == "volume" && !m.ReadOnly && m.Source != "":
			volume, target = m.Source, m.Target
		case m.Type == "bind" && m.ReadOnly && s.bindFile != "" && s.bindTarget != "" && m.Source == s.bindFile && m.Target == s.bindTarget:
			c.resources.BindFile, c.resources.BindTarget = s.bindFile, s.bindTarget
			c.state.MountKinds = []string{"bind"}
			c.state.BindTargets = []string{s.bindTarget}
		default:
			s.mu.Unlock()
			failure(w, http.StatusBadRequest, "expected the authorized read-only file or a writable volume")
			return
		}
	}
	if binds := req.HostConfig.Binds; len(binds) != 0 {
		volume, target, _ = strings.Cut(strings.TrimSuffix(binds[0], ":rw"), ":")
		if len(binds) != 1 || volume == "" {
			s.mu.Unlock()
			failure(w, http.StatusBadRequest, "expected one session volume")
			return
		}
	}
	if volume != "" {
		v, ok := s.volumes[volume]
		if !ok || p.VolumeDir == "" || target != "/"+p.VolumeDir {
			s.mu.Unlock()
			failure(w, http.StatusBadRequest, "expected the session volume at the declared image directory")
			return
		}
		for _, other := range s.containers {
			if other.state.VolumeName == volume {
				s.mu.Unlock()
				failure(w, http.StatusConflict, "volume is in use")
				return
			}
		}
		c.mountVolume(v)
	}
	limit := 2
	if req.HostConfig.NetworkMode != "default" {
		if s.current == nil || req.HostConfig.NetworkMode != s.current.Name {
			s.mu.Unlock()
			failure(w, http.StatusNotFound, "session network not found")
			return
		}
		c.network = s.current
		if c.network.private != nil {
			if port != 0 && (!forward || host != s.forward.Host || port != s.forward.Guest) {
				s.mu.Unlock()
				failure(w, http.StatusBadRequest, "private network requires the authorized loopback forward")
				return
			}
			limit = 3
		}
	}
	if s.find(name) != nil || len(s.containers) >= limit {
		s.mu.Unlock()
		failure(w, http.StatusConflict, "container name in use or session limit reached")
		return
	}
	if c.network != nil && c.network.private != nil {
		c.resources.Endpoint = c.network.private.Attach()
		if c.resources.Endpoint == nil {
			s.mu.Unlock()
			failure(w, http.StatusConflict, "private address pool exhausted")
			return
		}
	}
	if s.volumeRoot != "" && p.VolumeDir != "" && c.resources.Volume == "" {
		if c.resources.BindFile != "" || c.autoRemove {
			s.mu.Unlock()
			failure(w, http.StatusBadRequest, "implicit image volume requires manual removal without bind mounts")
			return
		}
		if len(s.volumes) >= max(1, s.volumeCount) {
			s.mu.Unlock()
			failure(w, http.StatusConflict, "session volume limit reached")
			return
		}
		v, err := s.allocateVolume("", nil)
		if err != nil {
			s.mu.Unlock()
			failure(w, http.StatusInternalServerError, err.Error())
			return
		}
		c.mountVolume(v)
		c.anonymousVolume = true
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
	resources := c.resources
	resources.IntelVendor = s.intelVendor
	resources.X86V2 = s.x86V2
	resources.Forks = s.forks
	resources.Threads = s.threads
	resources.DynamicMiB = s.dynamicMiB
	resources.WritableMiB = s.writableMiB
	resources.VolumeItems = s.volumeItems
	if c.state.RestartAlways {
		resources.RestartEvent = func(code *uint8) {
			s.mu.Lock()
			defer s.mu.Unlock()
			if code == nil {
				s.containerEvent(c, "start", nil)
				return
			}
			s.containerEvent(c, "die", code)
			c.notifyExit(service.State{Status: "exited", ExitCode: code})
		}
	}
	if resources.Endpoint != nil {
		var hosts strings.Builder
		hosts.WriteString("127.0.0.1 localhost\n")
		for _, peer := range s.containers {
			if peer.network == c.network {
				hosts.WriteString(peer.resources.Endpoint.Address() + " " + peer.name)
				for _, alias := range peer.aliases {
					hosts.WriteString(" " + alias)
				}
				hosts.WriteByte('\n')
			}
		}
		resources.Hosts = hosts.String()
	}
	if c.openStdin {
		if c.attached == nil {
			s.mu.Unlock()
			failure(w, http.StatusConflict, "attach stdin before starting the container")
			return
		}
		resources.Stdin = c.attached.input
	}
	process := *c.process
	process.Env = c.env
	c.run = service.Start(c.state, &process, resources)
	if c.attached != nil {
		c.attached.started <- c.run
	}
	s.containerEvent(c, "start", nil)
	s.mu.Unlock()
	go func() {
		c.run.Wait()
		s.mu.Lock()
		s.reportExit(c, c.run.Inspect())
		if c.autoRemove && slices.Contains(s.containers, c) {
			s.destroy(c)
		}
		s.mu.Unlock()
	}()
	w.WriteHeader(http.StatusNoContent)
}

func (s *session) signalContainer(w http.ResponseWriter, r *http.Request) {
	q, err := url.ParseQuery(r.URL.RawQuery)
	sig := map[string]int{"HUP": 1, "QUIT": 3}[q.Get("signal")]
	if err != nil || len(q) != 1 || len(q["signal"]) != 1 || sig == 0 || r.ContentLength != 0 {
		failure(w, http.StatusBadRequest, "expected signal=HUP or signal=QUIT")
		return
	}
	s.mu.Lock()
	c := s.find(r.PathValue("id"))
	if c == nil {
		s.mu.Unlock()
		failure(w, http.StatusNotFound, "No such container: "+r.PathValue("id"))
		return
	}
	queued := c.run != nil && c.run.Signal(sig)
	s.mu.Unlock()
	if !queued {
		failure(w, http.StatusConflict, "container is not running or signal queue is full")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *session) restartContainer(w http.ResponseWriter, r *http.Request) {
	if r.URL.RawQuery != "" || r.ContentLength != 0 {
		failure(w, http.StatusBadRequest, "unsupported container restart options")
		return
	}
	s.mu.Lock()
	c := s.find(r.PathValue("id"))
	if c == nil {
		s.mu.Unlock()
		failure(w, http.StatusNotFound, "No such container: "+r.PathValue("id"))
		return
	}
	run, signal := c.run, c.process.StopSignal
	s.mu.Unlock()
	if run == nil {
		failure(w, http.StatusConflict, "container has not started")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	if err := run.Restart(ctx, signal); err != nil {
		failure(w, http.StatusConflict, err.Error())
		return
	}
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
	attached := c.attached
	s.mu.Unlock()
	if run == nil || run.Inspect().Status != "running" {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	if attached != nil {
		attached.conn.SetReadDeadline(time.Now())
	}
	run.Stop()
	s.mu.Lock()
	s.reportExit(c, run.Inspect())
	s.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}

func (s *session) removeContainer(w http.ResponseWriter, r *http.Request) {
	q, err := url.ParseQuery(r.URL.RawQuery)
	for key, values := range q {
		if key != "force" && key != "v" || len(values) != 1 || values[0] != "1" {
			failure(w, http.StatusBadRequest, "unsupported container removal options")
			return
		}
	}
	if err != nil {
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
	if c.anonymousVolume && q.Get("v") == "1" {
		if err := s.deleteVolume(c.state.VolumeName); err != nil {
			s.mu.Unlock()
			failure(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	s.destroy(c)
	s.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}

func (s *session) destroy(c *managed) {
	if c.run == nil && c.attached != nil {
		close(c.attached.started)
	}
	i := slices.Index(s.containers, c)
	s.containers = slices.Delete(s.containers, i, i+1)
	s.containerEvent(c, "destroy", nil)
	close(c.removed)
}
