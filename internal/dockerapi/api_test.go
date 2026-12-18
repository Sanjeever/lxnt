package dockerapi

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
)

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
