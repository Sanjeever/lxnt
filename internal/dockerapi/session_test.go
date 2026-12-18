package dockerapi

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Sanjeever/lxnt/internal/oci"
)

func TestSessionContainers(t *testing.T) {
	s := &session{image: &localImage{"local", &oci.Process{ImageID: "config"}}}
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
	} {
		request("POST", create+"one", strings.Replace(spec, `"NetworkMode":"demo"`, `"NetworkMode":"demo",`+option, 1), 400)
	}
	for _, option := range []string{`"Cmd":["/app"]`, `"Env":["X=y"]`, `"Entrypoint":[]`, `"User":"root"`, `"Tty":true`} {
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
