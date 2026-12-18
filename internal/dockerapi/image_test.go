package dockerapi

import (
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/Sanjeever/lxnt/internal/oci"
)

func TestListImages(t *testing.T) {
	p := &oci.Process{ImageID: "config", Created: time.Unix(123, 0), LayerBytes: 456}
	h := routes(container{}, &session{image: &localImage{"local@digest", p}})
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
