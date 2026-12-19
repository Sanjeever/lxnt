package dockerapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"

	"github.com/Sanjeever/lxnt/internal/service"
)

func outcome(s service.State) (string, *uint8) {
	switch s.Status {
	case "stopped":
		code := uint8(137)
		return "exited", &code
	case "failed":
		code := uint8(125)
		return "exited", &code
	case "interrupted":
		return "dead", nil
	}
	return s.Status, s.ExitCode
}

func (c container) list(w http.ResponseWriter, r *http.Request) {
	s, err := service.Inspect(c.path)
	if err != nil || s.ID != c.id {
		failure(w, http.StatusNotFound, "selected container unavailable")
		return
	}
	writeList(w, r, []containerView{{name: c.name, state: s}})
}

func writeList(w http.ResponseWriter, r *http.Request, containers []containerView) {
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		failure(w, http.StatusBadRequest, "invalid container query")
		return
	}
	all, labels, err := listOptions(query)
	if err != nil {
		failure(w, http.StatusBadRequest, err.Error())
		return
	}
	result := []map[string]any{}
	for _, c := range containers {
		if !all && c.state.Status != "running" || !matches(c.state.Labels, labels) {
			continue
		}
		item, err := c.summary()
		if err != nil {
			failure(w, http.StatusInternalServerError, err.Error())
			return
		}
		result = append(result, item)
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}

func (c containerView) summary() (map[string]any, error) {
	s := c.state
	status, code := outcome(s)
	description := status
	if code != nil {
		description = fmt.Sprintf("Exited (%d)", *code)
	}
	if s.Restarting {
		status, description = "restarting", "Restarting"
	}
	ports := []map[string]any{}
	if status == "running" && s.Address != "" {
		addr, err := netip.ParseAddrPort(s.Address)
		if err != nil {
			return nil, fmt.Errorf("invalid published address")
		}
		ports = append(ports, map[string]any{
			"IP": addr.Addr().String(), "PrivatePort": s.GuestPort, "PublicPort": addr.Port(), "Type": "tcp",
		})
	}
	item := map[string]any{
		"Id": s.ID, "Names": []string{"/" + c.name}, "Image": s.Digest, "ImageID": s.ImageID,
		"Command": strings.Join(s.Command, " "), "Created": s.Created.Unix(), "Labels": s.Labels,
		"State": status, "Status": description, "Ports": ports,
		"NetworkSettings": map[string]any{"Networks": c.networks},
	}
	addMounts(item, s)
	return item, nil
}

func listOptions(query url.Values) (bool, map[string]bool, error) {
	var all bool
	var filters map[string]map[string]bool
	for key, values := range query {
		if len(values) != 1 {
			return false, nil, fmt.Errorf("duplicate list option %q", key)
		}
		switch key {
		case "limit":
			if values[0] != "-1" {
				return false, nil, fmt.Errorf("unsupported list limit %q", values[0])
			}
		case "size", "trunc_cmd":
			if values[0] != "0" {
				return false, nil, fmt.Errorf("unsupported list option %q", key)
			}
		case "all":
			var err error
			if all, err = strconv.ParseBool(values[0]); err != nil {
				return false, nil, err
			}
		case "filters":
			var ok bool
			filters, ok = decodeFilters(values[0])
			if !ok {
				return false, nil, fmt.Errorf("invalid container filters")
			}
			for name := range filters {
				if name != "label" {
					return false, nil, fmt.Errorf("unsupported container filter %q", name)
				}
			}
		default:
			return false, nil, fmt.Errorf("unsupported list option %q", key)
		}
	}
	return all, filters["label"], nil
}

func matches(labels map[string]string, required map[string]bool) bool {
	for filter := range required {
		key, value, exact := strings.Cut(filter, "=")
		if got, ok := labels[key]; !ok || exact && value != got {
			return false
		}
	}
	return true
}
