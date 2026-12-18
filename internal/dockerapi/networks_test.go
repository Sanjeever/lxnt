package dockerapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestSessionNetwork(t *testing.T) {
	session, err := Session("", "", PullOptions{})
	if err != nil {
		t.Fatal(err)
	}
	request := func(h http.Handler, method, path, body string, code int) string {
		t.Helper()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(method, "/v1.47/networks"+path, strings.NewReader(body)))
		if w.Code != code {
			t.Fatalf("%s %s: got %d %s, want %d", method, path, w.Code, w.Body, code)
		}
		return strings.TrimSpace(w.Body.String())
	}
	for _, body := range []string{
		`{"Name":"../host"}`, `{"Name":"demo","Driver":"bridge"}`, `{"Name":"demo","EnableIPv6":true}`,
		`{"Name":"demo","IPAM":{"Config":[{}]}}`, `{"Name":"demo","unknown":false}`,
		`{"Name":"demo"}{}`, `{"Name":"demo","Labels":{"key":"` + strings.Repeat("x", 32<<10) + `"}}`,
	} {
		request(session, "POST", "/create", body, 400)
	}
	const spec = `{"Name":"demo_default","Labels":{"project":"one","type":"default"}}`
	create := func() string {
		t.Helper()
		data := request(session, "POST", "/create", spec, 201)
		var result struct{ ID string }
		if err := json.Unmarshal([]byte(data), &result); err != nil || len(result.ID) != 64 {
			t.Fatalf("network identity: %s %v", data, err)
		}
		return result.ID
	}
	id := create()
	request(session, "POST", "/create", spec, 409)
	other, err := Session("", "", PullOptions{})
	if err != nil {
		t.Fatal(err)
	}
	request(other, "GET", "/"+id, "", 404)
	request(session, "DELETE", "/unknown", "", 404)
	for _, key := range []string{"demo_default", id} {
		data := request(session, "GET", "/"+key, "", 200)
		var net network
		if err := json.Unmarshal([]byte(data), &net); err != nil || net.ID != id || net.Name != "demo_default" ||
			net.Labels["project"] != "one" || net.Scope != "local" || net.Driver != "lxnt" || net.Created.IsZero() {
			t.Fatalf("network inspect: %s %v", data, err)
		}
	}
	for filters, want := range map[string]bool{
		`{"name":{"^demo":true},"label":{"project=one":true,"type":true}}`: true,
		`{"name":["^demo"],"label":["project=one","type"]}`:                true,
		`{"label":["project=two"]}`:                                        false,
		`{"name":{"foo":true,"default":true}}`:                             true,
		`{"name":{"^default":true}}`:                                       false,
		`{"label":{"project=two":true}}`:                                   false,
	} {
		data := request(session, "GET", "?filters="+url.QueryEscape(filters), "", 200)
		if strings.Contains(data, id) != want {
			t.Fatalf("filters %s: %s", filters, data)
		}
	}
	request(session, "DELETE", "/"+id, "", 204)
	next := create()
	if id == next {
		t.Fatal("reused network ID")
	}
	request(session, "DELETE", "/"+id, "", 404)
	request(session, "DELETE", "/demo_default", "", 204)
	request(session, "GET", "/"+next, "", 404)
}
