package dockerapi

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Sanjeever/lxnt/internal/oci"
)

func TestImageDeclaredVolume(t *testing.T) {
	root := t.TempDir()
	s := &session{volumeRoot: root, allowed: map[oci.HubImage]imagePull{{}: nil},
		images: []localImage{{"local", &oci.Process{VolumeDir: "var/lib/sample"}}}}
	h := routes(container{}, s)
	request := func(method, path, body string, status int) string {
		t.Helper()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(method, "/v1.47/"+path, strings.NewReader(body)))
		if w.Code != status {
			t.Fatalf("%s %s = %d %s", method, path, w.Code, w.Body)
		}
		return w.Body.String()
	}
	const body = `{"Image":"local","HostConfig":{"NetworkMode":"default"}}`
	request("POST", "containers/create?name=db", body, 201)
	var view struct {
		Mounts []struct{ Name, Destination, Type string }
	}
	raw := request("GET", "containers/db/json", "", 200)
	if err := json.Unmarshal([]byte(raw), &view); err != nil || len(view.Mounts) != 1 ||
		view.Mounts[0].Name == "" || view.Mounts[0].Destination != "/var/lib/sample" || view.Mounts[0].Type != "volume" {
		t.Fatalf("mounts %s: %v", raw, err)
	}
	name := view.Mounts[0].Name
	if _, err := os.Stat(filepath.Join(root, name)); err != nil {
		t.Fatal(err)
	}
	request("POST", "containers/create?name=other", body, 409)
	request("DELETE", "volumes/"+name, "", 409)
	if list := request("GET", "volumes", "", 200); !strings.Contains(list, name) || strings.Contains(list, root) {
		t.Fatal(list)
	}
	request("DELETE", "containers/db?v=1", "", 204)
	if _, err := os.Stat(filepath.Join(root, name)); !os.IsNotExist(err) {
		t.Fatalf("anonymous volume remains: %v", err)
	}
	if list := request("GET", "volumes", "", 200); !strings.Contains(list, `"Volumes":[]`) {
		t.Fatal(list)
	}
	request("POST", "containers/create?name=keep", body, 201)
	raw = request("GET", "containers/keep/json", "", 200)
	if err := json.Unmarshal([]byte(raw), &view); err != nil || len(view.Mounts) != 1 || view.Mounts[0].Name == name {
		t.Fatalf("expected a fresh volume: %s %v", raw, err)
	}
	request("DELETE", "containers/keep", "", 204)
	request("DELETE", "volumes/"+view.Mounts[0].Name, "", 204)
}

func TestComposeVolumes(t *testing.T) {
	root := t.TempDir()
	s := &session{volumeRoot: root, volumeCount: 2, allowed: map[oci.HubImage]imagePull{{}: nil},
		images: []localImage{{"local", &oci.Process{VolumeDir: "data"}}}}
	h := routes(container{}, s)
	request := func(method, path, body string, status int) string {
		t.Helper()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(method, "/v1.47/"+path, strings.NewReader(body)))
		if w.Code != status {
			t.Fatalf("%s %s: %d %s, want %d", method, path, w.Code, w.Body, status)
		}
		return w.Body.String()
	}
	request("GET", "volumes/project_db", "", 404)
	for _, name := range []string{"project_db", "project_files"} {
		body := `{"Name":"` + name + `","Labels":{"com.docker.compose.project":"project"}}`
		first := request("POST", "volumes/create", body, 201)
		if got := request("GET", "volumes/"+name, "", 200); got != first || !strings.Contains(got, `"com.docker.compose.project":"project"`) {
			t.Fatal(got)
		}
		request("POST", "volumes/create", body, 201)
		spec := `{"Image":"local","HostConfig":{"NetworkMode":"default","Mounts":[{"Type":"volume","Source":"` + name + `","Target":"/data"}]}}`
		for _, invalid := range []string{
			strings.Replace(spec, name, "other", 1),
			strings.Replace(spec, "/data", "/etc", 1),
			strings.Replace(spec, `"Type":"volume"`, `"Type":"bind"`, 1),
			strings.Replace(spec, `"Type":"volume"`, `"Type":"volume","ReadOnly":true`, 1),
		} {
			request("POST", "containers/create?name=bad", invalid, 400)
		}
		request("POST", "containers/create?name="+name, spec, 201)
		request("POST", "containers/create?name=busy", spec, 409)
		request("DELETE", "volumes/"+name+"?force=1", "", 409)
		got := request("GET", "containers/"+name+"/json", "", 200)
		if !strings.Contains(got, `"Name":"`+name+`"`) || !strings.Contains(got, `"Destination":"/data"`) {
			t.Fatal(got)
		}
	}
	request("POST", "volumes/create", `{"Name":"third"}`, 409)
	request("POST", "volumes/create", "{}", 409)
	dirs, err := os.ReadDir(root)
	if err != nil || len(dirs) != 2 {
		t.Fatalf("volume directories: %v %v", dirs, err)
	}
	for _, dir := range dirs {
		if !strings.HasPrefix(dir.Name(), "lxnt-volume-") {
			t.Fatalf("client selected the host directory %q", dir.Name())
		}
		if strings.Contains(request("GET", "volumes", "", 200), dir.Name()) {
			t.Fatal("volume listing exposed the private directory")
		}
	}
	for _, name := range []string{"project_db", "project_files"} {
		request("DELETE", "containers/"+name+"?v=1", "", 204)
		request("GET", "volumes/"+name, "", 200)
		spec := `{"Image":"local","HostConfig":{"NetworkMode":"default","Binds":["` + name + `:/data:rw"]}}`
		request("POST", "containers/create?name=replacement", spec, 201)
		request("DELETE", "containers/replacement", "", 204)
		request("DELETE", "volumes/"+name+"?force=1", "", 204)
		request("GET", "volumes/"+name, "", 404)
	}
	if dirs, err := os.ReadDir(root); err != nil || len(dirs) != 0 {
		t.Fatalf("volume cleanup: %v %v", dirs, err)
	}
}

func TestSessionVolume(t *testing.T) {
	root := t.TempDir()
	s := &session{volumeRoot: root, allowed: map[oci.HubImage]imagePull{{}: nil},
		images: []localImage{{"local", &oci.Process{VolumeDir: "data"}}}}
	h := routes(container{}, s)
	request := func(method, path, body string, status int) string {
		t.Helper()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(method, "/v1.47/"+path, strings.NewReader(body)))
		if w.Code != status {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body)
		}
		return w.Body.String()
	}
	for _, body := range []string{`{"Name":"../other"}`, `{"Driver":"other"}`, `{"DriverOpts":{"device":"host"}}`} {
		request("POST", "volumes/create", body, 400)
	}
	var volume struct{ Name string }
	data := request("POST", "volumes/create", `{"Driver":"local"}`, 201)
	if err := json.Unmarshal([]byte(data), &volume); err != nil || volume.Name == "" {
		t.Fatalf("volume: %s %v", data, err)
	}
	dir := filepath.Join(root, volume.Name)
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		t.Fatalf("volume directory: %v", err)
	}
	request("POST", "volumes/create", "{}", 409)
	request("DELETE", "volumes/unknown", "", 404)
	spec := `{"Image":"local","ExposedPorts":{"6379/tcp":{}},"HostConfig":{"NetworkMode":"default",
		"PortBindings":{"6379/tcp":[{"HostIp":"127.0.0.1","HostPort":"16379"}]},"Binds":["` + volume.Name + `:/data"]}}`
	const create = "containers/create?name="
	for _, bad := range []string{
		strings.Replace(spec, volume.Name, "/tmp", 1), strings.Replace(spec, "/data", "/etc", 1),
		strings.Replace(spec, "127.0.0.1", "0.0.0.0", 1), strings.Replace(spec, "16379", "65536", 1),
	} {
		request("POST", create+"save", bad, 400)
	}
	for _, name := range []string{"save", "recover", "explicit"} {
		request("POST", create+name, spec, 201)
		request("POST", create+"other", spec, 409)
		request("DELETE", "volumes/"+volume.Name, "", 409)
		view := request("GET", "containers/"+name+"/json", "", 200)
		if !strings.Contains(view, `"Destination":"/data"`) || strings.Contains(view, root) {
			t.Fatal(view)
		}
		path := "containers/" + name
		if name == "explicit" {
			path += "?v=1"
		}
		request("DELETE", path, "", 204)
	}
	request("DELETE", "volumes/"+volume.Name, "", 204)
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("volume removal: %v", err)
	}
}
