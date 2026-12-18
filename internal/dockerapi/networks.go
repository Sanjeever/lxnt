package dockerapi

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"time"

	"github.com/Sanjeever/lxnt/internal/linux"
)

type network struct {
	private             *linux.Network // 拉取会话专用的来宾网络
	ID                  string         `json:"Id"`
	Name, Driver, Scope string
	Created             time.Time
	Labels              map[string]string
}

func (n *session) snapshot() *network {
	if n == nil {
		return nil
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.current
}

func (n *session) listNetworks(w http.ResponseWriter, r *http.Request) {
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || len(q) != 0 && (len(q) != 1 || len(q["filters"]) != 1) {
		failure(w, http.StatusBadRequest, "invalid network query")
		return
	}
	var filters map[string]map[string]bool
	if len(q) != 0 {
		var ok bool
		filters, ok = decodeFilters(q.Get("filters"))
		if !ok {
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
	net := n.snapshot()
	found := len(filters["name"]) == 0
	for pattern := range filters["name"] {
		re, err := regexp.Compile(pattern)
		if err != nil {
			failure(w, http.StatusBadRequest, "invalid network name filter")
			return
		}
		if net != nil && re.MatchString(net.Name) {
			found = true
		}
	}
	result := []*network{}
	if net != nil && found && matches(net.Labels, filters["label"]) {
		result = append(result, net)
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}

func (net *network) matches(id string) bool {
	return net != nil && (net.ID == id || net.Name == id)
}

func (n *session) inspectNetwork(w http.ResponseWriter, r *http.Request) {
	if r.URL.RawQuery != "" {
		failure(w, http.StatusBadRequest, "unsupported network inspect options")
		return
	}
	net := n.snapshot()
	id := r.PathValue("id")
	if !net.matches(id) {
		failure(w, http.StatusNotFound, "network "+id+" not found")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(net)
}

var networkName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,127}$`)

func (n *session) createNetwork(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name, Driver, Scope                                   string
		Labels, Options                                       map[string]string
		Internal, Attachable, Ingress, EnableIPv6, ConfigOnly bool
		IPAM                                                  struct {
			Driver  string
			Config  []json.RawMessage
			Options map[string]string
		}
		ConfigFrom struct{ Network string }
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		failure(w, http.StatusBadRequest, "invalid network request: "+err.Error())
		return
	}
	if dec.Decode(new(any)) != io.EOF || r.URL.RawQuery != "" || !networkName.MatchString(req.Name) ||
		req.Driver != "" && req.Driver != "lxnt" || req.Scope != "" && req.Scope != "local" ||
		req.Internal || req.Attachable || req.Ingress || req.EnableIPv6 || req.ConfigOnly ||
		req.ConfigFrom.Network != "" || len(req.Options) != 0 || req.IPAM.Driver != "" ||
		len(req.IPAM.Config) != 0 || len(req.IPAM.Options) != 0 {
		failure(w, http.StatusBadRequest, "unsupported network name or options")
		return
	}
	var id [32]byte
	if _, err := rand.Read(id[:]); err != nil {
		failure(w, http.StatusInternalServerError, err.Error())
		return
	}
	net := &network{ID: hex.EncodeToString(id[:]), Name: req.Name, Driver: "lxnt", Scope: "local",
		Created: time.Now().UTC(), Labels: req.Labels}
	if len(n.allowed) != 0 {
		net.private = new(linux.Network)
	}
	n.mu.Lock()
	if n.current != nil {
		n.mu.Unlock()
		failure(w, http.StatusConflict, "session network already exists")
		return
	}
	n.current = net
	n.networkEvent("create")
	n.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]string{"Id": net.ID})
}

func (n *session) removeNetwork(w http.ResponseWriter, r *http.Request) {
	if r.URL.RawQuery != "" {
		failure(w, http.StatusBadRequest, "unsupported network removal options")
		return
	}
	id := r.PathValue("id")
	n.mu.Lock()
	if !n.current.matches(id) {
		n.mu.Unlock()
		failure(w, http.StatusNotFound, "network "+id+" not found")
		return
	}
	for _, c := range n.containers {
		if c.network == n.current {
			n.mu.Unlock()
			failure(w, http.StatusConflict, "network is in use")
			return
		}
	}
	n.networkEvent("destroy")
	n.current = nil
	n.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}
