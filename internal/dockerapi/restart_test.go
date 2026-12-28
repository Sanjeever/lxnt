package dockerapi

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Sanjeever/lxnt/internal/oci"
)

func TestAlwaysRestart(t *testing.T) {
	z, err := zip.OpenReader("../../test/reference/elf.zip")
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	elf, err := fs.ReadFile(z, "oci")
	if err != nil {
		t.Fatal(err)
	}
	// 第一次创建 state 并退出 28，下一次看到已有文件时退出 1。
	p := &oci.Process{ELF: elf, Argv: []string{"/oci", "state"}, ImageID: "config"}
	p.Env = []string{"X=OK"}
	ref, err := oci.ParseHubImage("demo@sha256:" + strings.Repeat("a", 64))
	if err != nil {
		t.Fatal(err)
	}
	s := &session{allowed: map[oci.HubImage]imagePull{ref: nil}, images: []localImage{{ref.String(), p}}}
	h := routes(container{}, s)
	request := func(method, path, body string, want int) string {
		t.Helper()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(method, "/containers/"+path, strings.NewReader(body)))
		if w.Code != want {
			t.Fatalf("%s %s = %d %s", method, path, w.Code, w.Body)
		}
		return w.Body.String()
	}
	const body = `{"Image":"config","HostConfig":{"NetworkMode":"default","RestartPolicy":{"Name":"always"}}}`
	request("POST", "create?name=bad", strings.Replace(body, `"NetworkMode"`, `"AutoRemove":true,"NetworkMode"`, 1), 400)
	request("POST", "create?name=demo", body, 201)
	request("POST", "absent/restart", "", 404)
	request("POST", "demo/restart?t=2", "", 400)
	request("POST", "demo/restart", "{}", 400)
	request("POST", "demo/restart", "", 409)
	server := httptest.NewServer(h)
	defer server.Close()
	client := server.Client()
	client.Timeout = 5 * time.Second
	next, err := client.Post(server.URL+"/containers/demo/wait?condition=next-exit", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer next.Body.Close()
	request("POST", "demo/start", "", 204)
	run := s.containers[0].run
	defer run.Stop()
	request("POST", "demo/restart", "", 409)
	deadline := time.Now().Add(3 * time.Second)
	for {
		got := request("GET", "demo/json", "", 200)
		var inspect struct {
			RestartCount int
			State        struct {
				Restarting bool
				ExitCode   int
			}
			HostConfig struct{ RestartPolicy struct{ Name string } }
		}
		if err := json.Unmarshal([]byte(got), &inspect); err != nil {
			t.Fatal(err)
		}
		if inspect.State.Restarting && inspect.State.ExitCode == 1 {
			if inspect.HostConfig.RestartPolicy.Name != "always" || inspect.RestartCount < 1 {
				t.Fatal(got)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("second exit: %s", got)
		}
		time.Sleep(5 * time.Millisecond)
	}
	var first struct{ StatusCode int }
	if err := json.NewDecoder(next.Body).Decode(&first); err != nil || next.StatusCode != http.StatusOK || first.StatusCode != 28 {
		t.Fatalf("first exit changed after restart: %+v %v", first, err)
	}
	request("POST", "demo/stop", "", 204)
	if got := run.Inspect(); got.Status != "stopped" {
		t.Fatalf("stop during backoff: %+v", got)
	}
	var out bytes.Buffer
	if err := run.Logs(&out, io.Discard); err != nil || out.String() != "OK" {
		t.Fatalf("lost logs or writable state: %q %v", out.String(), err)
	}
	request("DELETE", "demo", "", 204)
}
