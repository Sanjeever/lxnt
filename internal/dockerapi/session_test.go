package dockerapi

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Sanjeever/lxnt/internal/linux"
	"github.com/Sanjeever/lxnt/internal/oci"
)

func TestReadOnlyBindAuthorization(t *testing.T) {
	source := filepath.Join(t.TempDir(), "public.html")
	const target = "/www/index.html"
	img := &oci.Process{Files: []linux.File{{Name: "www", Directory: true}, {Name: "www/index.html"}}}
	s := &session{images: []localImage{{"local", img}}, bindFile: source, bindTarget: target}
	h := routes(container{}, s)
	for _, tc := range []struct {
		src, dst string
		ro       bool
		status   int
	}{
		{source, target, false, 400},
		{source + ".other", target, true, 400},
		{source, "/etc/passwd", true, 400},
		{source, target, true, 201},
	} {
		body := fmt.Sprintf(`{"Image":"local","HostConfig":{"NetworkMode":"default","Mounts":[{"Type":"bind","Source":%q,"Target":%q,"ReadOnly":%t}]}}`, tc.src, tc.dst, tc.ro)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("POST", "/containers/create?name=web", strings.NewReader(body)))
		if w.Code != tc.status {
			t.Fatalf("%+v: %d %s", tc, w.Code, w.Body)
		}
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/containers/web/json", nil))
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"Destination":"/www/index.html","Mode":"ro","RW":false`) || strings.Contains(w.Body.String(), "public.html") {
		t.Fatalf("inspect: %d %s", w.Code, w.Body)
	}
}

func TestSessionPort(t *testing.T) {
	for _, tc := range []struct {
		key, ip, host string
		ok            bool
	}{
		{"16379/tcp", "127.0.0.1", "", true},
		{"16379/tcp", "127.0.0.1", "0", true},
		{"16379/tcp", "127.0.0.1", "6379", false},
		{"16379/tcp", "0.0.0.0", "", false},
		{"16379/tcp", "", "", false},
		{"16379/udp", "127.0.0.1", "", false},
		{"65536/tcp", "127.0.0.1", "", false},
		{"0/tcp", "127.0.0.1", "", false},
	} {
		data := fmt.Sprintf(`{"ExposedPorts":{%q:{}},"HostConfig":{"PortBindings":{%q:[{"HostIp":%q,"HostPort":%q}]}}}`, tc.key, tc.key, tc.ip, tc.host)
		var req createRequest
		if err := json.Unmarshal([]byte(data), &req); err != nil {
			t.Fatal(err)
		}
		if port, host, ok := req.publishedPort(false, false); ok != tc.ok || ok && (port != 16379 || host != 0) {
			t.Fatalf("port request %s: %d %v", data, port, ok)
		}
	}
}

func TestPrivateLoopbackAuthorization(t *testing.T) {
	ref, err := oci.ParseHubImage("web@sha256:" + strings.Repeat("d", 64))
	if err != nil {
		t.Fatal(err)
	}
	forward := LoopbackForward{Image: ref.String(), Host: 18080, Guest: 80}
	if _, err := Session("", "", PullOptions{Allowed: []string{strings.Replace(ref.String(), "web@", "other@", 1)}, Forward: forward}); err == nil {
		t.Fatal("forwarded an unauthorized manifest")
	}
	s := &session{allowed: map[oci.HubImage]imagePull{ref: nil}, images: []localImage{
		{ref.String(), &oci.Process{ImageID: "web"}}, {"other", &oci.Process{ImageID: "other"}},
	}, current: &network{Name: "net", private: new(linux.Network)}}
	h := routes(container{}, s)
	create := func(id, hostIP, host, guest string, want int) {
		t.Helper()
		body := fmt.Sprintf(`{"Image":%q,"ExposedPorts":{"%s/tcp":{}},"HostConfig":{"NetworkMode":"net",
			"PortBindings":{"%s/tcp":[{"HostIp":%q,"HostPort":%q}]}}}`, id, guest, guest, hostIP, host)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("POST", "/containers/create", strings.NewReader(body)))
		if w.Code != want {
			t.Fatalf("%s = %d %s", body, w.Code, w.Body)
		}
	}
	create("web", "", "18080", "80", 400)
	create("web", "127.0.0.1", "18080", "80", 400)
	s.forward = forward
	create("other", "127.0.0.1", "18080", "80", 400)
	create("web", "0.0.0.0", "18080", "80", 400)
	create("web", "::", "18080", "80", 400)
	create("web", "", "18081", "80", 400)
	create("web", "", "18080", "81", 400)
	create("web", "", "18080", "80", 201)
}

func TestContainerSharedMemory(t *testing.T) {
	ref, err := oci.ParseHubImage("demo@sha256:" + strings.Repeat("c", 64))
	if err != nil {
		t.Fatal(err)
	}
	p := &oci.Process{ImageID: "config"}
	s := &session{images: []localImage{{ref.String(), p}}}
	create := func(size int, want int) {
		t.Helper()
		body := fmt.Sprintf(`{"Image":"config","HostConfig":{"NetworkMode":"default","ShmSize":%d,"RestartPolicy":{"Name":"always"}}}`, size)
		w := httptest.NewRecorder()
		routes(container{}, s).ServeHTTP(w, httptest.NewRequest("POST", "/containers/create?name=db", strings.NewReader(body)))
		if w.Code != want {
			t.Fatalf("size %d: %d %s", size, w.Code, w.Body)
		}
	}
	create(4096, 400)
	s.allowed = map[oci.HubImage]imagePull{ref: nil}
	for _, size := range []int{-4096, 1, 4097, 128<<20 + 4096} {
		create(size, 400)
	}
	create(128<<20, 201)
	w := httptest.NewRecorder()
	routes(container{}, s).ServeHTTP(w, httptest.NewRequest("GET", "/containers/db/json", nil))
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"ShmSize":134217728`) || !strings.Contains(w.Body.String(), `"Name":"always"`) {
		t.Fatalf("inspect: %s", w.Body)
	}
}

func TestContainerEnvironment(t *testing.T) {
	req := createRequest{Env: []string{"BASE=changed"}}
	if _, err := req.environment([]string{"BASE=image"}, map[string]bool{"BASE": true}); err == nil {
		t.Fatal("overrode an image variable")
	}
	if _, err := req.environment(nil, nil); err == nil {
		t.Fatal("accepted an assignment without authorization")
	}
	img := &oci.Process{ImageID: "config"}
	img.Env = []string{"BASE=image"}
	s := &session{images: []localImage{{"local", img}}, allowEnv: map[string]bool{"VALUE": true}}
	h := routes(container{}, s)
	create := func(name, env string, want int) {
		t.Helper()
		body := fmt.Sprintf(`{"Image":"local","Env":%s,"HostConfig":{"NetworkMode":"default"}}`, env)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("POST", "/containers/create?name="+name, strings.NewReader(body)))
		if w.Code != want {
			t.Fatalf("create %s = %d %s, want %d", name, w.Code, w.Body, want)
		}
	}
	for _, env := range []string{`["OTHER=x"]`, `["VALUE"]`, `["VALUE=x","VALUE=y"]`, `["VALUE=x\u0000"]`} {
		create("bad", env, 400)
	}
	create("one", `["VALUE=x=y"]`, 201)
	create("two", "null", 201)
	for name, want := range map[string]string{"one": `"Env":["BASE=image","VALUE=x=y"]`, "two": `"Env":["BASE=image"]`} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/containers/"+name+"/json", nil))
		if w.Code != 200 || !strings.Contains(w.Body.String(), want) {
			t.Fatalf("inspect %s: %d %s", name, w.Code, w.Body)
		}
	}
	if len(img.Env) != 1 || img.Env[0] != "BASE=image" {
		t.Fatal("modified image environment")
	}
}

func TestMultipleContainerEnvironmentAssignments(t *testing.T) {
	ref := "demo@sha256:" + strings.Repeat("d", 64)
	for _, names := range [][]string{{"DB", "DB"}, {"DB", ""}, {"DB", "USER=name"}, {"9VALUE"}} {
		if _, err := Session("", "", PullOptions{Allowed: []string{ref}, AllowEnv: names}); err == nil {
			t.Fatalf("accepted invalid authorization %q", names)
		}
	}
	names := []string{"HOST", "USER", "PASSWORD", "DB"}
	if _, err := Session("", "", PullOptions{Allowed: []string{ref}, AllowEnv: names}); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PASSWORD", "host-only")
	img := &oci.Process{ImageID: "config"}
	img.Env = []string{"BASE=image"}
	s := &session{images: []localImage{{"local", img}}, allowEnv: map[string]bool{
		"HOST": true, "USER": true, "PASSWORD": true, "DB": true, "BASE": true,
	}}
	h := routes(container{}, s)
	for _, env := range []string{
		`["HOST=db","USER=guest","HOST=elsewhere"]`, `["HOST=db","USER"]`, `["HOST=db","USER=bad\u0000"]`,
		`["HOST=db","BASE=changed"]`, `["HOST=db","OTHER=x"]`, `["HOST=db","user=guest"]`,
	} {
		w := httptest.NewRecorder()
		body := fmt.Sprintf(`{"Image":"local","Env":%s,"HostConfig":{"NetworkMode":"default"}}`, env)
		h.ServeHTTP(w, httptest.NewRequest("POST", "/containers/create?name=app", strings.NewReader(body)))
		if w.Code != 400 {
			t.Fatalf("accepted %s: %d %s", env, w.Code, w.Body)
		}
	}
	const env = `"USER=guest","HOST=db","DB=example","PASSWORD="`
	w := httptest.NewRecorder()
	body := `{"Image":"local","Env":[` + env + `],"HostConfig":{"NetworkMode":"default"}}`
	h.ServeHTTP(w, httptest.NewRequest("POST", "/containers/create?name=app", strings.NewReader(body)))
	if w.Code != 201 {
		t.Fatalf("create: %d %s", w.Code, w.Body)
	}
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/containers/app/json", nil))
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"Env":["BASE=image",`+env+`]`) {
		t.Fatalf("inspect: %d %s", w.Code, w.Body)
	}
}

func TestSessionContainers(t *testing.T) {
	s := &session{images: []localImage{{"local", &oci.Process{ImageID: "config"}}}}
	h := routes(container{}, s)
	request := func(method, path, body string, code int) string {
		t.Helper()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(method, "/v1.47/"+path, strings.NewReader(body)))
		if w.Code != code {
			t.Fatalf("%s %s: got %d %s, want %d", method, path, w.Code, w.Body, code)
		}
		return w.Body.String()
	}
	const create = "containers/create?name="
	const spec = `{"Image":"local","HostConfig":{"NetworkMode":"demo"},"NetworkingConfig":{"EndpointsConfig":{"demo":{"Aliases":["cache"]}}}}`
	request("POST", create+"one", spec, 404)
	request("POST", "networks/create", `{"Name":"demo"}`, 201)
	for _, option := range []string{
		`"Privileged":true`, `"Binds":["C:/tmp:/data"]`, `"PortBindings":{"80/tcp":[]}`,
		`"Memory":4096`, `"NetworkMode":"other"`, `"Unknown":true`,
		`"Devices":[{}]`, `"DnsSearch":["example.org"]`, `"PidsLimit":4`, `"MemorySwappiness":0`,
		`"Dns":["127.0.0.1"]`, `"CapAdd":["ALL"]`, `"DeviceRequests":[{}]`, `"Ulimits":[{}]`,
		`"RestartPolicy":{"Name":"always"}`, `"LogConfig":{"Config":{"a":"b"}}`,
	} {
		request("POST", create+"one", strings.Replace(spec, `"NetworkMode":"demo"`, `"NetworkMode":"demo",`+option, 1), 400)
	}
	for _, option := range []string{`"Cmd":["/app"]`, `"Env":["X=y"]`, `"Entrypoint":[]`, `"User":"root"`, `"Tty":true`,
		`"Volumes":{"/data":{}}`, `"OpenStdin":true`} {
		request("POST", create+"one", "{"+option+","+spec[1:], 400)
	}
	request("POST", create+"../one", spec, 400)
	request("POST", create+"one", strings.Replace(spec, "local", "other", 1), 404)
	var result struct{ ID string }
	if err := json.Unmarshal([]byte(request("POST", create+"one", spec, 201)), &result); err != nil || len(result.ID) != 64 {
		t.Fatalf("identity: %+v %v", result, err)
	}
	request("POST", create+"one", spec, 409)
	request("POST", create+"two", spec, 201)
	request("POST", "containers/one/kill?signal=HUP", "", 409)
	request("POST", "containers/other/kill?signal=QUIT", "", 404)
	for _, query := range []string{"", "?signal=KILL", "?signal=HUP&signal=QUIT", "?signal=QUIT&extra=1"} {
		request("POST", "containers/one/kill"+query, "", 400)
	}
	request("POST", create+"three", spec, 409)
	request("DELETE", "networks/demo", "", 409)
	request("POST", "containers/one/stop", "", 304)
	request("GET", "containers/"+result.ID+"/json", "", 200)
	request("DELETE", "containers/"+result.ID, "", 204)
	request("POST", create+"one", spec, 201)
	request("DELETE", "containers/"+result.ID, "", 404)
	request("DELETE", "containers/one", "", 204)
	request("DELETE", "containers/two", "", 204)
	request("DELETE", "networks/demo", "", 204)
}
