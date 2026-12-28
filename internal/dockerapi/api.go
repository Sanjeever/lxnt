// Package dockerapi 提供按需启动的 Docker Engine API 子集。
package dockerapi

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"path/filepath"
	"runtime"
	"runtime/debug"

	"github.com/Sanjeever/lxnt/internal/service"
)

const Version = "1.47"

func Handler(dir string) (http.Handler, error) {
	var selected container
	if dir != "" {
		path, err := filepath.Abs(dir)
		if err != nil {
			return nil, err
		}
		s, err := service.Inspect(path)
		if err != nil {
			return nil, err
		}
		if s.ID == "" || s.ImageID == "" {
			return nil, fmt.Errorf("service lacks container or image identity")
		}
		selected = container{path, filepath.Base(path), s.ID}
	}
	return routes(selected, nil), nil
}

func routes(selected container, s *session) http.Handler {
	mux := http.NewServeMux()
	for _, prefix := range []string{"", "/v" + Version} {
		mux.HandleFunc("GET "+prefix+"/_ping", ping)
		mux.HandleFunc("GET "+prefix+"/version", version)
		mux.HandleFunc("GET "+prefix+"/info", func(w http.ResponseWriter, r *http.Request) {
			info(w, r, selected, s)
		})
		mux.HandleFunc("GET "+prefix+"/images/json", s.listImages)
		if s != nil && len(s.allowed) != 0 {
			mux.HandleFunc("POST "+prefix+"/images/create", s.pullImage)
			mux.HandleFunc("POST "+prefix+"/images/{path...}", s.tagImage)
			if s.volumeRoot != "" {
				mux.HandleFunc("GET "+prefix+"/volumes", s.listVolumes)
				mux.HandleFunc("GET "+prefix+"/volumes/{id}", s.inspectVolume)
				mux.HandleFunc("POST "+prefix+"/volumes/create", s.createVolume)
				mux.HandleFunc("DELETE "+prefix+"/volumes/{id}", s.removeVolume)
			}
		}
		if s != nil && (len(s.images) != 0 || len(s.allowed) != 0) {
			mux.HandleFunc("GET "+prefix+"/images/{path...}", s.inspectImage)
			mux.HandleFunc("POST "+prefix+"/containers/create", s.createContainer)
			mux.HandleFunc("POST "+prefix+"/containers/{id}/attach", s.attachContainer)
			mux.HandleFunc("GET "+prefix+"/containers/{id}/json", s.inspectContainer)
			mux.HandleFunc("GET "+prefix+"/containers/{id}/logs", s.containerLogs)
			mux.HandleFunc("POST "+prefix+"/containers/{id}/start", s.startContainer)
			mux.HandleFunc("POST "+prefix+"/containers/{id}/restart", s.restartContainer)
			mux.HandleFunc("POST "+prefix+"/containers/{id}/stop", s.stopContainer)
			mux.HandleFunc("POST "+prefix+"/containers/{id}/kill", s.signalContainer)
			mux.HandleFunc("POST "+prefix+"/containers/{id}/wait", s.waitContainer)
			mux.HandleFunc("DELETE "+prefix+"/containers/{id}", s.removeContainer)
		}
		mux.HandleFunc("GET "+prefix+"/networks", s.listNetworks)
		mux.HandleFunc("GET "+prefix+"/networks/{id}", s.inspectNetwork)
		if s != nil {
			mux.HandleFunc("GET "+prefix+"/events", s.events)
			mux.HandleFunc("POST "+prefix+"/networks/create", s.createNetwork)
			mux.HandleFunc("DELETE "+prefix+"/networks/{id}", s.removeNetwork)
			mux.HandleFunc("GET "+prefix+"/containers/json", s.listContainers)
		}
		if selected.id != "" {
			mux.HandleFunc("GET "+prefix+"/containers/json", selected.list)
			mux.HandleFunc("GET "+prefix+"/containers/{id}/json", selected.inspect)
			mux.HandleFunc("GET "+prefix+"/containers/{id}/logs", selected.logs)
		}
	}
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		failure(w, http.StatusNotFound, "unsupported LXNT API request: "+r.Method+" "+r.URL.Path)
	})
	return mux
}

func failure(w http.ResponseWriter, code int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"message": message})
}

type container struct {
	path, name, id string
}

// 请求中的标识符只用于比较。目录由启动 API 的用户指定，复用目录后不再暴露新实例。
func (c container) lookup(w http.ResponseWriter, r *http.Request) (service.State, bool) {
	id := r.PathValue("id")
	if id != c.name && id != c.id {
		failure(w, http.StatusNotFound, "No such container: "+id)
		return service.State{}, false
	}
	s, err := service.Inspect(c.path)
	if err != nil || s.ID != c.id {
		failure(w, http.StatusNotFound, "selected container unavailable")
		return service.State{}, false
	}
	return s, true
}

func (c container) inspect(w http.ResponseWriter, r *http.Request) {
	s, ok := c.lookup(w, r)
	if !ok {
		return
	}
	containerView{name: c.name, state: s}.writeInspect(w, r)
}

func (v containerView) writeInspect(w http.ResponseWriter, r *http.Request) {
	s := v.state
	if r.URL.RawQuery != "" {
		failure(w, http.StatusBadRequest, "unsupported inspect options")
		return
	}
	status, code := outcome(s)
	state := map[string]any{"Running": status == "running", "Status": status, "Dead": status == "dead", "Error": s.Error}
	if code != nil {
		state["ExitCode"] = *code
	}
	if !s.StartedAt.IsZero() {
		state["StartedAt"] = s.StartedAt
	}
	ports := make(map[string]any)
	if s.Status == "running" && s.Address != "" {
		host, port, err := net.SplitHostPort(s.Address)
		if err != nil {
			failure(w, http.StatusInternalServerError, "invalid published address")
			return
		}
		ports[fmt.Sprintf("%d/tcp", s.GuestPort)] = []map[string]string{{"HostIp": host, "HostPort": port}}
	}
	host := map[string]any{}
	if s.ShmSize != 0 {
		host["ShmSize"] = s.ShmSize
	}
	response := map[string]any{
		"Id": s.ID, "Name": "/" + v.name, "Created": s.Created, "Image": s.ImageID, "State": state,
		"HostConfig":      host,
		"Config":          map[string]any{"Image": s.Digest, "Tty": false, "Labels": s.Labels, "Env": v.env},
		"NetworkSettings": map[string]any{"Ports": ports, "Networks": v.networks},
	}
	if s.RestartAlways {
		state["Restarting"] = s.Restarting
		if s.Restarting {
			state["Status"] = "restarting"
		}
		response["RestartCount"] = s.RestartCount
		host["RestartPolicy"] = map[string]string{"Name": "always"}
	}
	addMounts(response, s)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

type mount struct {
	Name                            string `json:",omitempty"` // 管道会话中的卷名
	Type, Source, Destination, Mode string
	RW                              bool
}

// 只报告来宾可见的目标。旧记录缺少目标时省略整个字段，避免误报部分挂载。
func addMounts(response map[string]any, s service.State) {
	if s.MountKinds == nil {
		return
	}
	mounts := []mount{}
	for _, kind := range s.MountKinds {
		switch kind {
		case "bind":
			if len(s.BindTargets) == 0 {
				return
			}
			for _, target := range s.BindTargets {
				mounts = append(mounts, mount{Type: kind, Destination: target, Mode: "ro"})
			}
		case "volume":
			mounts = append(mounts, mount{Type: kind, Name: s.VolumeName, Destination: "/" + s.VolumeDir, Mode: "rw", RW: true})
		default:
			return
		}
	}
	response["Mounts"] = mounts
}

func ping(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("API-Version", Version)
	w.Header().Set("OSType", "linux")
	w.Header().Set("Content-Type", "text/plain")
	if r.Method != http.MethodHead {
		fmt.Fprint(w, "OK")
	}
}

func buildInfo() (string, string) {
	build := "devel"
	var revision string
	if info, ok := debug.ReadBuildInfo(); ok {
		if info.Main.Version != "" && info.Main.Version != "(devel)" {
			build = info.Main.Version
		}
		for _, setting := range info.Settings {
			if setting.Key == "vcs.revision" {
				revision = setting.Value
			}
		}
	}
	return build, revision
}

func version(w http.ResponseWriter, r *http.Request) {
	build, revision := buildInfo()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"Platform":   map[string]string{"Name": "LXNT"},
		"Components": []map[string]string{{"Name": "LXNT", "Version": build}},
		"Version":    build, "GitCommit": revision, "GoVersion": runtime.Version(),
		"ApiVersion": Version, "MinAPIVersion": Version, "Os": "linux", "Arch": "amd64",
	})
}

func info(w http.ResponseWriter, r *http.Request, selected container, s *session) {
	if r.URL.RawQuery != "" {
		failure(w, http.StatusBadRequest, "unsupported info options")
		return
	}
	var total, running, stopped, images int
	count := func(state service.State) {
		total++
		status, _ := outcome(state)
		switch status {
		case "running":
			running++
		case "exited":
			stopped++
		}
	}
	if s != nil {
		s.mu.Lock()
		images = len(s.images)
		for _, c := range s.containers {
			count(c.snapshot())
		}
		s.mu.Unlock()
	} else if selected.id != "" {
		state, err := service.Inspect(selected.path)
		if err != nil || state.ID != selected.id {
			failure(w, http.StatusNotFound, "selected container unavailable")
			return
		}
		count(state)
	}
	build, _ := buildInfo()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"OperatingSystem": "LXNT", "OSType": "linux", "Architecture": "x86_64",
		"ServerVersion": build, "Containers": total, "ContainersRunning": running,
		"ContainersStopped": stopped, "Images": images,
	})
}
