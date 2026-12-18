package dockerapi

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/Sanjeever/lxnt/internal/oci"
)

func TestEventQueries(t *testing.T) {
	for _, q := range []string{
		"other=x", "since=1&since=2", "since=5&until=4", "until=bad", "since=0.",
		"since=-1", "since=1.1234567890", "since=9223372037", "filters=null",
		"filters=%zz", `filters={"other":{"a":true}}`, `filters={"type":{"container":false}}`,
		`filters={"type":[null]}`, `filters={"label":null}`, `filters={"other":["x"]}`,
		`filters={"type":["container"],"event":{"die":true}}`,
	} {
		w := httptest.NewRecorder()
		new(session).events(w, httptest.NewRequest("GET", "/events?"+q, nil))
		if w.Code != 400 {
			t.Errorf("%s: %d", q, w.Code)
		}
	}
	w := httptest.NewRecorder()
	routes(container{}, nil).ServeHTTP(w, httptest.NewRequest("GET", "/events", nil))
	if w.Code != 404 {
		t.Fatal("read-only endpoint accepted event subscription")
	}
}

func TestNetworkEvents(t *testing.T) {
	s := new(session)
	h := routes(container{}, s)
	exited := make(chan struct{})
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1.47/events" {
			defer close(exited)
		}
		h.ServeHTTP(w, r)
	}))
	server.Config.WriteTimeout = 50 * time.Millisecond
	server.Start()
	defer server.Close()
	client := server.Client()
	client.Timeout = 5 * time.Second
	open := func(path string) *http.Response {
		t.Helper()
		res, err := client.Get(server.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		if res.StatusCode != 200 || res.Header.Get("Content-Type") != "application/json" {
			res.Body.Close()
			t.Fatalf("event stream: %s %v", res.Status, res.Header)
		}
		return res
	}
	change := func(method, path string, code int) {
		t.Helper()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(`{"Name":"demo"}`)))
		if w.Code != code {
			t.Fatalf("%s: %d %s", method, w.Code, w.Body)
		}
	}
	change("POST", "/networks/create", 201)
	id := s.snapshot().ID
	live := open("/v1.47/events")
	defer live.Body.Close()
	time.Sleep(100 * time.Millisecond)
	change("POST", "/networks/create", 409)
	change("DELETE", "/networks/demo", 204)
	var got event
	if err := json.NewDecoder(live.Body).Decode(&got); err != nil || got.Action != "destroy" ||
		got.Type != "network" || got.Actor.ID != id || got.Actor.Attributes["name"] != "demo" ||
		got.Actor.Attributes["type"] != "lxnt" || got.Scope != "local" || got.TimeNano/1e9 != got.Time {
		t.Fatalf("live event: %+v %v", got, err)
	}
	live.Body.Close()
	select {
	case <-exited:
	case <-time.After(2 * time.Second):
		t.Fatal("client disconnect left subscription active")
	}
	until := fmt.Sprintf("%d.%09d", got.Time, got.TimeNano%1e9)
	for _, filters := range []string{
		`{"type":{"network":true,"container":true},"event":{"create":true},"label":{"name=demo":true,"type":true}}`,
		`{"type":["network","container"],"event":["create"],"label":["name=demo","type"]}`,
	} {
		past := open("/events?since=0&until=" + until + "&filters=" + url.QueryEscape(filters))
		defer past.Body.Close()
		dec := json.NewDecoder(past.Body)
		if err := dec.Decode(&got); err != nil || got.Action != "create" || got.Actor.ID != id {
			t.Fatalf("replay: %+v %v", got, err)
		}
		if err := dec.Decode(&got); err != io.EOF {
			t.Fatalf("extra event: %+v %v", got, err)
		}
	}
}

func TestContainerExitEvents(t *testing.T) {
	s := &session{images: []localImage{{"local", &oci.Process{ELF: []byte("broken")}}}}
	h := routes(container{}, s)
	request := func(method, path, body string, code int) {
		t.Helper()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
		if w.Code != code {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body)
		}
	}
	request("POST", "/networks/create", `{"Name":"demo"}`, 201)
	server := httptest.NewServer(h)
	defer server.Close()
	client := server.Client()
	client.Timeout = 5 * time.Second
	res, err := client.Get(server.URL + "/events?filters=" + url.QueryEscape(`{"type":{"container":true}}`))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	dec := json.NewDecoder(res.Body)
	const spec = `{"Image":"local","Labels":{"service":"one","name":"label"},"HostConfig":{"NetworkMode":"demo"},"NetworkingConfig":{"EndpointsConfig":{"demo":{}}}}`
	for i := range 2 {
		request("POST", "/containers/create?name=test", spec, 201)
		c := s.containers[0]
		check := func(action, code string) {
			t.Helper()
			var e event
			if err := dec.Decode(&e); err != nil {
				t.Fatal(err)
			}
			a := e.Actor.Attributes
			if e.Type != "container" || e.Action != action || e.Status != action || e.Actor.ID != c.state.ID ||
				e.ID != c.state.ID || e.From != "local" || a["image"] != "local" || a["service"] != "one" ||
				a["name"] != "test" || a["exitCode"] != code || c.state.Labels["name"] != "label" {
				t.Fatalf("want %s %s, got %+v", action, code, e)
			}
		}
		request("POST", "/containers/test/start", "", 204)
		check("create", "")
		check("start", "")
		if i == 0 {
			check("die", "125")
		} else {
			c.run.Wait()
		}
		request("POST", "/containers/test/stop", "", 304)
		request("DELETE", "/containers/test", "", 204)
		if i == 1 {
			check("die", "125")
		}
		check("destroy", "")
	}
}

type slowReader struct {
	*httptest.ResponseRecorder
	blocked, resume chan struct{}
}

func (w slowReader) SetWriteDeadline(time.Time) error { return nil }

func (w slowReader) Write(p []byte) (int, error) {
	close(w.blocked)
	<-w.resume
	return w.ResponseRecorder.Write(p)
}

func TestEventReaderOverrun(t *testing.T) {
	s := new(session)
	s.history.publish(event{Type: "network", Action: "create"})
	w := slowReader{httptest.NewRecorder(), make(chan struct{}), make(chan struct{})}
	done := make(chan any, 1)
	go func() {
		defer func() { done <- recover() }()
		s.events(w, httptest.NewRequest("GET", "/events?since=0", nil))
	}()
	select {
	case <-w.blocked:
	case <-time.After(time.Second):
		t.Fatal("reader never started")
	}
	if !s.mu.TryLock() {
		close(w.resume)
		t.Fatal("slow reader blocked the session")
	}
	for range len(s.history.entries) + 1 {
		s.history.publish(event{Type: "network", Action: "destroy"})
	}
	s.mu.Unlock()
	close(w.resume)
	select {
	case err := <-done:
		if err != http.ErrAbortHandler {
			t.Fatalf("overrun: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("stalled reader was not disconnected")
	}
}
