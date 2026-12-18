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
		if s != nil && s.image != nil {
			mux.HandleFunc("GET "+prefix+"/images/{path...}", s.image.inspect)
			mux.HandleFunc("POST "+prefix+"/containers/create", s.createContainer)
			mux.HandleFunc("GET "+prefix+"/containers/{id}/json", s.inspectContainer)
			mux.HandleFunc("GET "+prefix+"/containers/{id}/logs", s.containerLogs)
			mux.HandleFunc("POST "+prefix+"/containers/{id}/start", s.startContainer)
			mux.HandleFunc("POST "+prefix+"/containers/{id}/stop", s.stopContainer)
			mux.HandleFunc("DELETE "+prefix+"/containers/{id}", s.removeContainer)
		}
		mux.HandleFunc("GET "+prefix+"/networks", s.listNetworks)
		mux.HandleFunc("GET "+prefix+"/networks/{id}", s.inspectNetwork)
		if s != nil {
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
	writeInspect(w, r, c.name, s, nil)
}

func writeInspect(w http.ResponseWriter, r *http.Request, name string, s service.State, networks map[string]any) {
	if r.URL.RawQuery != "" {
		failure(w, http.StatusBadRequest, "unsupported inspect options")
		return
	}
	status, code := outcome(s)
	state := map[string]any{"Running": status == "running", "Status": status, "Dead": status == "dead", "Error": s.Error}
	if code != nil {
		state["ExitCode"] = *code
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
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"Id": s.ID, "Name": "/" + name, "Created": s.Created, "Image": s.ImageID, "State": state,
		"HostConfig":      map[string]any{},
		"Config":          map[string]any{"Image": s.Digest, "Tty": false, "Labels": s.Labels},
		"NetworkSettings": map[string]any{"Ports": ports, "Networks": networks},
	})
}

func ping(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("API-Version", Version)
	w.Header().Set("OSType", "linux")
	w.Header().Set("Content-Type", "text/plain")
	if r.Method != http.MethodHead {
		fmt.Fprint(w, "OK")
	}
}

func version(w http.ResponseWriter, r *http.Request) {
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
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"Platform":   map[string]string{"Name": "LXNT"},
		"Components": []map[string]string{{"Name": "LXNT", "Version": build}},
		"Version":    build, "GitCommit": revision, "GoVersion": runtime.Version(),
		"ApiVersion": Version, "MinAPIVersion": Version, "Os": "linux", "Arch": "amd64",
	})
}
