package dockerapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
)

// 前台服务的套接字属于单次运行，没有可供其他容器加入的网络。
func listNetworks(w http.ResponseWriter, r *http.Request) {
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || len(q) != 0 && (len(q) != 1 || len(q["filters"]) != 1) {
		failure(w, http.StatusBadRequest, "invalid network query")
		return
	}
	if len(q) != 0 {
		var filters map[string]map[string]bool
		if err := json.Unmarshal([]byte(q.Get("filters")), &filters); err != nil || filters == nil {
			failure(w, http.StatusBadRequest, "invalid network filters")
			return
		}
		for key := range filters {
			if key != "label" && key != "name" {
				failure(w, http.StatusBadRequest, "unsupported network filter "+key)
				return
			}
		}
	}
	w.Header().Set("Content-Type", "application/json")
	fmt.Fprint(w, "[]")
}

func inspectNetwork(w http.ResponseWriter, r *http.Request) {
	if r.URL.RawQuery != "" {
		failure(w, http.StatusBadRequest, "unsupported network inspect options")
		return
	}
	failure(w, http.StatusNotFound, "network "+r.PathValue("id")+" not found")
}
