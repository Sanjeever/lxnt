// Package dockerapi 提供按需启动的 Docker Engine API 子集。
package dockerapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"runtime"
	"runtime/debug"
)

const Version = "1.47"

func Handler() http.Handler {
	mux := http.NewServeMux()
	for _, prefix := range []string{"", "/v" + Version} {
		mux.HandleFunc("GET "+prefix+"/_ping", ping)
		mux.HandleFunc("GET "+prefix+"/version", version)
	}
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		json.NewEncoder(w).Encode(map[string]string{"message": "unsupported LXNT API request: " + r.Method + " " + r.URL.Path})
	})
	return mux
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
