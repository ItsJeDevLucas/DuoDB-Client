package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGuardAndProxy(t *testing.T) {
	var gotAuth, gotPath string
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth, gotPath = r.Header.Get("Authorization"), r.URL.EscapedPath()
		w.Write([]byte(`{"collections":[]}`))
	}))
	defer backend.Close()

	a := &app{settings: Settings{Host: backend.URL, Token: "tok"}, addr: "127.0.0.1:5555"}
	h := a.handler() // must not panic on conflicting routes

	req := func(path string, header bool, host string) int {
		r := httptest.NewRequest("GET", path, nil)
		r.Host = host
		if header {
			r.Header.Set("X-DuoDB-GUI", "1")
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec.Code
	}
	if c := req("/", false, a.addr); c != 200 {
		t.Fatalf("index: %d", c)
	}
	if c := req("/server/v1/collections", false, a.addr); c != 403 {
		t.Fatalf("missing header should be 403, got %d", c)
	}
	if c := req("/server/v1/collections", true, "evil.example:5555"); c != 403 {
		t.Fatalf("foreign host should be 403, got %d", c)
	}
	if c := req("/server/v1/collections/a%2Fb/docs", true, a.addr); c != 200 {
		t.Fatalf("proxy: %d", c)
	}
	if gotAuth != "Bearer tok" || !strings.HasPrefix(gotPath, "/v1/collections/a%2Fb") {
		t.Fatalf("proxied auth=%q path=%q", gotAuth, gotPath)
	}
}
