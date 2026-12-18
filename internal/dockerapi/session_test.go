package dockerapi

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Sanjeever/lxnt/internal/oci"
)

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
		if port, host, ok := req.publishedPort(false); ok != tc.ok || ok && (port != 16379 || host != 0) {
			t.Fatalf("port request %s: %d %v", data, port, ok)
		}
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
