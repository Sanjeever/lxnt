package dockerapi

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Sanjeever/lxnt/internal/service"
)

func TestLiveLogFrames(t *testing.T) {
	ready := make(chan struct{})
	exited := make(chan struct{})
	subscribe := func(newOnly bool) service.LogFollower {
		if !newOnly {
			t.Error("expected a subscription without replay")
		}
		return func(ctx context.Context, out, errout io.Writer) error {
			select {
			case <-ready:
			case <-ctx.Done():
				return ctx.Err()
			}
			if _, err := io.WriteString(out, "a\x00"); err != nil {
				return err
			}
			if _, err := io.WriteString(errout, "\xff"); err != nil {
				return err
			}
			<-ctx.Done()
			return ctx.Err()
		}
	}
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer close(exited)
		writeLogs(w, r, nil, subscribe)
	}))
	server.Config.WriteTimeout = 100 * time.Millisecond
	server.Start()
	defer server.Close()
	client := server.Client()
	client.Timeout = 5 * time.Second
	res, err := client.Get(server.URL + "/logs?stdout=1&stderr=1&follow=1&tail=0")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != 200 || res.Header.Get("Content-Type") != "application/vnd.docker.multiplexed-stream" {
		t.Fatalf("log stream: %s %v", res.Status, res.Header)
	}
	time.Sleep(200 * time.Millisecond)
	close(ready)
	const want = "\x01\x00\x00\x00\x00\x00\x00\x02a\x00\x02\x00\x00\x00\x00\x00\x00\x01\xff"
	got := make([]byte, len(want))
	if _, err := io.ReadFull(res.Body, got); err != nil || string(got) != want {
		t.Fatalf("frames %x: %v", got, err)
	}
	res.Body.Close()
	select {
	case <-exited:
	case <-time.After(2 * time.Second):
		t.Fatal("log handler still active after disconnect")
	}
}
