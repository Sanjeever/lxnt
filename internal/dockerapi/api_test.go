package dockerapi

import (
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/Sanjeever/lxnt/internal/service"
)

func TestInspectMounts(t *testing.T) {
	for _, tc := range []struct {
		kinds []string
		want  string
	}{{nil, ""}, {[]string{}, "[]"}, {[]string{"bind"}, ""}, {[]string{"volume", "bind"}, ""}, {[]string{"unknown"}, ""}} {
		w := httptest.NewRecorder()
		view := containerView{name: "demo", state: service.State{MountKinds: tc.kinds}}
		view.writeInspect(w, httptest.NewRequest("GET", "/containers/demo/json", nil))
		var record struct{ Mounts json.RawMessage }
		if err := json.Unmarshal(w.Body.Bytes(), &record); err != nil || string(record.Mounts) != tc.want {
			t.Fatalf("mounts %#v: %s, %v", tc.kinds, w.Body, err)
		}
	}
}

func TestMountedContainer(t *testing.T) {
	s := service.State{MountKinds: []string{"bind", "volume"}, BindTargets: []string{"/a", "/b"}}
	item, err := (containerView{state: s}).summary()
	if err != nil {
		t.Fatal(err)
	}
	want := []mount{
		{Type: "bind", Destination: "/a", Mode: "ro"},
		{Type: "bind", Destination: "/b", Mode: "ro"},
		{Type: "volume", Destination: "/", Mode: "rw", RW: true},
	}
	if got, ok := item["Mounts"].([]mount); !ok || !slices.Equal(got, want) {
		t.Fatalf("mounts: %+v", item["Mounts"])
	}
}

func TestNetworkDiscovery(t *testing.T) {
	h, err := Handler("")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		method, path string
		status       int
	}{
		{"GET", "/networks", 200},
		{"GET", "/v1.47/networks?filters=" + url.QueryEscape(`{"label":{"com.docker.compose.project=demo":true}}`), 200},
		{"GET", "/networks?filters=" + url.QueryEscape(`{"name":{"demo_default":true}}`), 200},
		{"GET", "/networks?filters=null", 400},
		{"GET", "/networks?filters=%xx", 400},
		{"GET", "/networks?filters={}&filters={}", 400},
		{"GET", "/networks?filters=" + url.QueryEscape(`{"driver":{"bridge":true}}`), 400},
		{"GET", "/networks?all=1", 400},
		{"GET", "/v1.47/networks/demo_default", 404},
		{"GET", "/networks/demo_default?verbose=1", 400},
		{"POST", "/v1.47/networks/create", 404},
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
		if w.Code != tc.status || w.Header().Get("Content-Type") != "application/json" ||
			tc.status == 200 && strings.TrimSpace(w.Body.String()) != "[]" || !json.Valid(w.Body.Bytes()) {
			t.Errorf("%s %s: %d %s", tc.method, tc.path, w.Code, w.Body)
		}
	}
}

func TestLogSelection(t *testing.T) {
	for raw, want := range map[string]bool{
		"stdout=1": true, "stdout=0&stderr=1": true, "stdout=1&stderr=1&tail=all": true,
		"stderr=1&stdout=1&timestamps=0&follow=0&tail=all": true,
		"stderr=1&timestamps=0&timestamps=0":               false, "stdout=1&follow=2": false,
		"": false, "stdout=0": false, "stderr=1&follow=1": true, "stdout=1&tail=2": false,
		"stdout=1&follow=1&follow=0": false,
		"stdout=1&stdout=0":          false, "stderr=1&timestamps=1": false, "stdout=2": false,
	} {
		q, err := url.ParseQuery(raw)
		if err != nil || supportedLogs(q) != want {
			t.Errorf("log query %q: want %v, %v", raw, want, err)
		}
	}
}

func TestSDKListDefaults(t *testing.T) {
	for _, raw := range []string{"limit=-1&all=1&size=0&trunc_cmd=0", "limit=-1&all=0&size=0&trunc_cmd=0"} {
		q, err := url.ParseQuery(raw)
		if err != nil {
			t.Fatal(err)
		}
		all, labels, err := listOptions(q)
		if err != nil || all != (q.Get("all") == "1") || len(labels) != 0 {
			t.Fatalf("list %q: %v %v %v", raw, all, labels, err)
		}
	}
	for _, raw := range []string{"limit=1", "size=1", "trunc_cmd=1", "limit=-1&limit=1"} {
		q, err := url.ParseQuery(raw)
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := listOptions(q); err == nil {
			t.Fatalf("accepted %q", raw)
		}
	}
}

func TestListLabels(t *testing.T) {
	for _, raw := range []string{`{"label":{"project=one":true,"hash":true}}`, `{"label":["project=one","hash"]}`} {
		all, labels, err := listOptions(url.Values{"all": {"1"}, "filters": {raw}})
		if err != nil || !all || !matches(map[string]string{"project": "one", "hash": "value"}, labels) ||
			matches(map[string]string{"project": "one"}, labels) || matches(map[string]string{"project": "two", "hash": "value"}, labels) {
			t.Fatalf("label filters: %v %v %v", all, labels, err)
		}
	}
	for _, raw := range []string{`{"label":null}`, `{"label":[1]}`, `{"label":{"x":false}}`, `{"name":["demo"]}`} {
		if _, _, err := listOptions(url.Values{"filters": {raw}}); err == nil {
			t.Fatalf("invalid filter accepted: %s", raw)
		}
	}
}

func TestNegotiation(t *testing.T) {
	h, err := Handler("")
	if err != nil {
		t.Fatal(err)
	}
	for _, method := range []string{"HEAD", "GET"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(method, "/_ping", nil))
		if w.Code != 200 || w.Header().Get("API-Version") != "1.47" || w.Header().Get("OSType") != "linux" ||
			method == "HEAD" && w.Body.Len() != 0 || method == "GET" && w.Body.String() != "OK" {
			t.Fatalf("%s ping: %+v", method, w)
		}
	}
	for _, path := range []string{"/version", "/v1.47/version"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		var v struct {
			Platform                                     struct{ Name string }
			ApiVersion, MinAPIVersion, Os, Arch, Version string
		}
		if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil || w.Code != 200 || v.Platform.Name != "LXNT" ||
			v.ApiVersion != "1.47" || v.MinAPIVersion != v.ApiVersion || v.Os != "linux" || v.Arch != "amd64" || v.Version == "" {
			t.Fatalf("%s: %+v %v", path, v, err)
		}
	}
	for _, req := range [][2]string{{"POST", "/_ping"}, {"GET", "/v1.48/version"}, {"GET", "/v1.47/containers/json"}} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(req[0], req[1], nil))
		var response struct{ Message string }
		if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil || w.Code != 404 || response.Message == "" {
			t.Fatalf("%v: %d %q", req, w.Code, w.Body)
		}
	}
}
