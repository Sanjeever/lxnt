package dockerapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/Sanjeever/lxnt/internal/linux"
	"github.com/Sanjeever/lxnt/internal/oci"
)

func TestPullImageSearch(t *testing.T) {
	pin := "sha256:" + strings.Repeat("a", 64)
	ref, err := oci.ParseHubImage("demo@" + pin)
	if err != nil {
		t.Fatal(err)
	}
	for _, allowed := range []bool{false, true} {
		s := &session{imageSearch: allowed, allowed: map[oci.HubImage]imagePull{
			ref: func(context.Context) (*oci.Process, error) {
				return &oci.Process{Files: []linux.File{{Name: "dir", Directory: true}, {Name: "dir/item"}}}, nil
			},
		}}
		w := httptest.NewRecorder()
		routes(container{}, s).ServeHTTP(w, httptest.NewRequest("POST", "/images/create?fromImage=demo&tag="+pin, nil))
		if w.Code != 200 || len(s.images) != 1 {
			t.Fatalf("pull: %d %s", w.Code, w.Body)
		}
		files := s.images[0].process.Files
		if files[0].RootSearch != allowed || files[1].RootSearch {
			t.Fatalf("image search %t: %+v", allowed, files)
		}
	}
}

func TestPullImage(t *testing.T) {
	pin := "sha256:" + strings.Repeat("a", 64)
	ref, err := oci.ParseHubImage("demo@" + pin)
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	s := &session{allowed: map[oci.HubImage]imagePull{
		ref: func(context.Context) (*oci.Process, error) {
			calls++
			if calls == 1 {
				return nil, errors.New("layer 0: digest mismatch")
			}
			return &oci.Process{ImageID: "config"}, nil
		},
	}}
	h := routes(container{}, s)
	request := func(method, path string, code int, want string) {
		t.Helper()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(method, "/v1.47/images/"+path, nil))
		if w.Code != code || !strings.Contains(w.Body.String(), want) {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body)
		}
	}
	path := "create?fromImage=demo&tag=" + url.QueryEscape(pin)
	request("GET", "json", 200, "[]")
	request("POST", path+"&tag=latest", 400, "expected")
	request("POST", "create?fromImage=demo&tag=latest", 400, "expected")
	request("POST", strings.Replace(path, "demo", "other", 1), 403, "not authorized")
	request("POST", path, 502, "digest mismatch")
	request("GET", "json", 200, "[]")
	request("GET", ref.String()+"/json", 404, "No such image")
	request("POST", path, 200, "Downloaded: "+ref.String())
	request("POST", path, 200, "Already present")
	request("GET", "json", 200, ref.String())
	for _, key := range []string{"config", ref.String(), "demo@" + pin} {
		request("GET", key+"/json", 200, `"Id":"config"`)
	}
	if calls != 2 || len(s.images) != 1 {
		t.Fatalf("pulls %d, images %d", calls, len(s.images))
	}
	for _, args := range [][]string{nil, {ref.String()}} {
		api, err := Session("", "", PullOptions{Allowed: args})
		if err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		api.ServeHTTP(w, httptest.NewRequest("POST", "/images/create?fromImage=other&tag="+pin, nil))
		if len(args) == 0 && w.Code != 404 || len(args) != 0 && w.Code != 403 {
			t.Fatalf("permissions %v: %d %s", args, w.Code, w.Body)
		}
	}
}

func TestListImages(t *testing.T) {
	p := &oci.Process{ImageID: "config", Created: time.Unix(123, 0), LayerBytes: 456}
	h := routes(container{}, &session{images: []localImage{{"local@digest", p}}})
	for _, tc := range []struct {
		query         string
		status, count int
	}{
		{"", 200, 1},
		{"all=1&filters=" + url.QueryEscape(`{"dangling":{"false":true}}`), 200, 1},
		{"only_ids=0&all=0&filters=" + url.QueryEscape(`{"dangling":["false"]}`), 200, 1},
		{"only_ids=0&filters=" + url.QueryEscape(`{"dangling":["true"]}`), 200, 0},
		{"only_ids=1", 400, 0},
		{"filters=" + url.QueryEscape(`{"dangling":{"true":true}}`), 200, 0},
		{"filters=" + url.QueryEscape(`{"dangling":{"false":false}}`), 400, 0},
		{"filters=" + url.QueryEscape(`{"dangling":{"true":true,"false":true}}`), 400, 0},
		{"filters=" + url.QueryEscape(`{"reference":{"other":true}}`), 400, 0},
		{"filters=null", 400, 0}, {"all=bad", 400, 0}, {"all=0&all=1", 400, 0},
		{"shared-size=1", 400, 0}, {"filters=%zz", 400, 0},
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/v1.47/images/json?"+tc.query, nil))
		if w.Code != tc.status {
			t.Fatalf("%s: %d %s", tc.query, w.Code, w.Body)
		}
		if tc.status == 200 {
			var images []struct {
				ID            string
				Created, Size int64
				RepoDigests   []string
			}
			if err := json.Unmarshal(w.Body.Bytes(), &images); err != nil || images == nil || len(images) != tc.count {
				t.Fatalf("%s: %s %v", tc.query, w.Body, err)
			}
			for _, img := range images {
				if img.ID != p.ImageID || img.Created != 123 || img.Size != 456 ||
					len(img.RepoDigests) != 1 || img.RepoDigests[0] != "local@digest" {
					t.Fatalf("image: %+v", img)
				}
			}
		}
	}
}

func TestTagPulledImage(t *testing.T) {
	pin := "sha256:" + strings.Repeat("a", 64)
	ref, err := oci.ParseHubImage("demo@" + pin)
	if err != nil {
		t.Fatal(err)
	}
	s := &session{allowed: map[oci.HubImage]imagePull{ref: nil}, images: []localImage{{ref.String(), &oci.Process{ImageID: "config"}}}}
	h := routes(container{}, s)
	request := func(method, path, body string, status int) string {
		t.Helper()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(method, "/v1.47/"+path, strings.NewReader(body)))
		if w.Code != status {
			t.Fatalf("%s %s = %d %s, want %d", method, path, w.Code, w.Body, status)
		}
		return w.Body.String()
	}
	path := "images/" + ref.String() + "/tag?"
	const query = "repo=demo&tag=latest"
	request("GET", "images/demo/json", "", 404)
	request("POST", "images/missing@"+pin+"/tag?repo=missing&tag=latest", "", 404)
	for _, q := range []string{"repo=other&tag=latest", "repo=demo&tag=next", query + "&tag=latest", query + "&extra=1"} {
		request("POST", path+q, "", 400)
	}
	request("POST", path+query, "unexpected", 400)
	request("GET", "images/demo:latest/json", "", 404)
	for _, tag := range []string{"", "1.", ".1", "1..0", "1:latest", strings.Repeat("1", 129)} {
		request("POST", path+"repo=demo&tag="+tag, "", 400)
	}
	request("POST", path+"repo=demo&tag=8.0", "", 201)
	request("GET", "images/demo/json", "", 404)
	request("GET", "images/demo:latest/json", "", 404)
	request("GET", "images/demo:8.0:latest/json", "", 404)
	request("POST", "containers/create?name=versioned", `{"Image":"demo:8.0","HostConfig":{"NetworkMode":"default"}}`, 201)
	for range 2 {
		request("POST", path+query, "", 201)
	}
	for _, key := range []string{"demo", "demo:latest", "docker.io/library/demo:latest", "demo:8.0", "docker.io/library/demo:8.0", ref.String(), "config"} {
		got := request("GET", "images/"+key+"/json", "", 200)
		if !strings.Contains(got, `"Id":"config"`) || !strings.Contains(got, ref.String()) || !strings.Contains(got, `"RepoTags":["demo:8.0","demo:latest"]`) {
			t.Fatalf("inspect %s: %s", key, got)
		}
	}
	if got := request("GET", "images/json", "", 200); strings.Count(got, "demo:latest") != 1 || strings.Count(got, "demo:8.0") != 1 || strings.Count(got, ref.String()) != 1 {
		t.Fatalf("list: %s", got)
	}
	request("POST", "containers/create?name=tagged", `{"Image":"demo","HostConfig":{"NetworkMode":"default"}}`, 201)
	if got := request("GET", "containers/tagged/json", "", 200); !strings.Contains(got, `"Image":"config"`) {
		t.Fatalf("wrong container image: %s", got)
	}
	request("POST", path+"repo=demo&tag=9.2.1", "", 409)
	next, err := oci.ParseHubImage("demo@sha256:" + strings.Repeat("b", 64))
	if err != nil {
		t.Fatal(err)
	}
	s.allowed[next] = nil
	s.images = append(s.images, localImage{next.String(), &oci.Process{ImageID: "next"}})
	request("POST", "images/"+next.String()+"/tag?repo=demo&tag=8.0", "", 201)
	if got := request("GET", "images/demo:8.0/json", "", 200); !strings.Contains(got, `"Id":"next"`) {
		t.Fatalf("retagged version: %s", got)
	}
	if got := request("GET", "images/demo/json", "", 200); !strings.Contains(got, `"RepoTags":["demo:latest"]`) {
		t.Fatalf("retagged latest: %s", got)
	}
	if got := request("GET", "containers/versioned/json", "", 200); !strings.Contains(got, `"Image":"config"`) {
		t.Fatalf("existing container changed image: %s", got)
	}
}
