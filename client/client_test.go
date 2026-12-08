package client

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestKVGetTreatsNotFoundAsMissing(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	defer server.Close()

	value, ok, err := New(server.URL, "").KVGet("bucket", "missing")
	if err != nil {
		t.Fatal(err)
	}
	if ok || value != "" {
		t.Fatalf("got value=%q ok=%v", value, ok)
	}
}

func TestKVSetRejectsInvalidTTL(t *testing.T) {
	c := New("http://127.0.0.1:1", "")
	for _, ttl := range []time.Duration{-time.Second, 1500 * time.Millisecond} {
		if err := c.KVSet("bucket", "key", "value", ttl); err == nil {
			t.Errorf("KVSet(%v): expected an error", ttl)
		}
	}
}

func TestServerErrorCanBeUnwrapped(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"bad request"}`))
	}))
	defer server.Close()

	_, err := New(server.URL, "").Health()
	var apiErr *Error
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected *Error, got %T: %v", err, err)
	}
	if apiErr.Status != http.StatusBadRequest || apiErr.Message != "bad request" {
		t.Fatalf("unexpected error: %#v", apiErr)
	}
}
