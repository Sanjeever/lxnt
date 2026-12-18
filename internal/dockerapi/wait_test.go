package dockerapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Sanjeever/lxnt/internal/oci"
)

func TestContainerWait(t *testing.T) {
	s := &session{images: []localImage{{"local", &oci.Process{ELF: []byte("bad")}}}}
	h := routes(container{}, s)
	cancelled := make(chan struct{})
	removalDone := make(chan struct{})
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Test-Cancel") != "" {
			defer close(cancelled)
		} else if r.URL.Query().Get("condition") == "removed" {
			defer close(removalDone)
		}
		h.ServeHTTP(w, r)
	}))
	server.Config.WriteTimeout = 100 * time.Millisecond
	server.Start()
	defer server.Close()
	client := server.Client()
	client.Timeout = 5 * time.Second
	request := func(method, path, body string, code int) {
		t.Helper()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
		if w.Code != code {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body)
		}
	}
	const path = "/v1.47/containers/test/wait"
	request("POST", path, "", 404)
	request("POST", "/networks/create", `{"Name":"demo"}`, 201)
	create := func() {
		t.Helper()
		request("POST", "/containers/create?name=test",
			`{"Image":"local","HostConfig":{"NetworkMode":"demo"},"NetworkingConfig":{"EndpointsConfig":{"demo":{}}}}`, 201)
	}
	create()
	for _, q := range []string{"?condition=invalid", "?other=1", "?condition=removed&condition=removed"} {
		request("POST", path+q, "", 400)
	}
	request("POST", path, "body", 400)
	wait := func(query string, cancel bool) *http.Response {
		t.Helper()
		req, err := http.NewRequest("POST", server.URL+path+query, nil)
		if err != nil {
			t.Fatal(err)
		}
		if cancel {
			req.Header.Set("X-Test-Cancel", "1")
		}
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if res.StatusCode != 200 || res.Header.Get("Content-Type") != "application/json" {
			res.Body.Close()
			t.Fatalf("wait response: %s %v", res.Status, res.Header)
		}
		return res
	}
	check := func(res *http.Response, want int) {
		t.Helper()
		defer res.Body.Close()
		var result struct {
			StatusCode *int
			Error      *struct{ Message string }
		}
		if err := json.NewDecoder(res.Body).Decode(&result); err != nil || result.StatusCode == nil || *result.StatusCode != want {
			t.Fatalf("wait for %d: %+v %v", want, result, err)
		}
		if want == 125 && (result.Error == nil || result.Error.Message == "") || want == 0 && result.Error != nil {
			t.Fatalf("wait for %d: error %+v", want, result.Error)
		}
	}
	check(wait("", false), 0)
	wait("?condition=removed", true).Body.Close()
	select {
	case <-cancelled:
	case <-time.After(time.Second):
		t.Fatal("wait survived client disconnect")
	}
	next := wait("?condition=next-exit", false)
	removed := wait("?condition=removed", false)
	time.Sleep(150 * time.Millisecond)
	request("POST", "/containers/test/start", "", 204)
	check(next, 125)
	check(wait("?condition=not-running", false), 125)
	next = wait("?condition=next-exit", false)
	select {
	case <-removalDone:
		t.Fatal("removal wait completed on exit")
	default:
	}
	request("DELETE", "/containers/test", "", 204)
	create()
	check(removed, 125)
	check(next, 125)
	next = wait("?condition=next-exit", false)
	request("DELETE", "/containers/test", "", 204)
	check(next, 0)
}
