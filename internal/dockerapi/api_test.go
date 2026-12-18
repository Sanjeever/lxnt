package dockerapi

import (
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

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
		"": false, "stdout=0": false, "stderr=1&follow=1": false, "stdout=1&tail=2": false,
		"stdout=1&stdout=0": false, "stderr=1&timestamps=1": false, "stdout=2": false,
	} {
		q, err := url.ParseQuery(raw)
		if err != nil || supportedLogs(q) != want {
			t.Errorf("log query %q: want %v, %v", raw, want, err)
		}
	}
}

func TestListLabels(t *testing.T) {
	all, labels, err := listOptions(url.Values{"all": {"1"}, "filters": {`{"label":{"project=one":true,"hash":true}}`}})
	if err != nil || !all || !matches(map[string]string{"project": "one", "hash": "value"}, labels) ||
		matches(map[string]string{"project": "one"}, labels) || matches(map[string]string{"project": "two", "hash": "value"}, labels) {
		t.Fatalf("label filters: %v %v %v", all, labels, err)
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
