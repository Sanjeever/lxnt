package dockerapi

import (
	"archive/zip"
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Sanjeever/lxnt/internal/oci"
)

func TestAttachedInputAndRemoval(t *testing.T) {
	z, err := zip.OpenReader("../../test/reference/elf.zip")
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	elf, err := fs.ReadFile(z, "input")
	if err != nil {
		t.Fatal(err)
	}
	p := &oci.Process{ELF: elf, Argv: []string{"/input"}, ImageID: "second"}
	s := &session{images: []localImage{{"other", &oci.Process{ImageID: "first"}}, {"local", p}}}
	server := httptest.NewServer(routes(container{}, s))
	defer server.Close()
	client := server.Client()
	client.Timeout = 5 * time.Second
	post := func(path, body string, want int) *http.Response {
		t.Helper()
		res, err := client.Post(server.URL+"/v1.47/containers/"+path, "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { res.Body.Close() })
		if res.StatusCode != want {
			data, _ := io.ReadAll(res.Body)
			t.Fatalf("%s: %s %s", path, res.Status, data)
		}
		return res
	}
	res := post("create", `{"Image":"local","OpenStdin":true,"AttachStdin":true,"StdinOnce":true,
		"AttachStdout":true,"AttachStderr":true,"Volumes":{},"HostConfig":{"NetworkMode":"default",
		"AutoRemove":true,"MemorySwappiness":-1,"PidsLimit":0,"Devices":[],"Dns":[],"RestartPolicy":{"Name":"no"}}}`, 201)
	var created struct{ ID string }
	if err := json.NewDecoder(res.Body).Decode(&created); err != nil || created.ID == "" {
		t.Fatalf("create: %+v %v", created, err)
	}
	id := created.ID
	post(id+"/start", "", 409)
	conn, err := net.DialTimeout("tcp", server.Listener.Addr().String(), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(5 * time.Second))
	fmt.Fprintf(conn, "POST /v1.47/containers/%s/attach?stdin=1&stdout=1&stderr=1&stream=1 HTTP/1.1\r\nHost: localhost\r\nConnection: Upgrade\r\nUpgrade: tcp\r\n\r\n", id)
	reader := bufio.NewReader(conn)
	resp, err := http.ReadResponse(reader, nil)
	if err != nil || resp.StatusCode != 101 {
		t.Fatalf("upgrade: %v %v", resp, err)
	}
	defer resp.Body.Close()
	wait := post(id+"/wait?condition=removed", "", 200)
	post(id+"/start", "", 204)
	if _, err := io.WriteString(conn, "LXNTtest"); err != nil {
		t.Fatal(err)
	}
	if err := conn.(*net.TCPConn).CloseWrite(); err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(reader)
	if err != nil || string(data) != "\x01\x00\x00\x00\x00\x00\x00\x08LXNTtest" {
		t.Fatalf("stdout: %q %v", data, err)
	}
	status, err := io.ReadAll(wait.Body)
	if err != nil || strings.TrimSpace(string(status)) != `{"StatusCode":0}` {
		t.Fatalf("wait: %s %v", status, err)
	}
	post(id+"/start", "", 404)
}
