package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ItsJeDevLucas/duodb-client/client"
)

func TestFindParsesFilterSortAndLimit(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/collections/players/find" || r.Header.Get("Authorization") != "Bearer tok" {
			t.Errorf("unexpected request %s %s", r.URL.Path, r.Header.Get("Authorization"))
		}
		json.NewDecoder(r.Body).Decode(&got)
		w.Write([]byte(`{"docs":[{"_id":"a"}]}`))
	}))
	defer srv.Close()

	var out bytes.Buffer
	err := runLine(client.New(srv.URL, "tok"), `find players {"job.grade": {"$gte": 2}} sort=-job.grade limit=5`, &out)
	if err != nil {
		t.Fatal(err)
	}
	if got["sort"] != "-job.grade" || got["limit"].(float64) != 5 {
		t.Fatalf("body = %v", got)
	}
	if f := got["filter"].(map[string]any)["job.grade"].(map[string]any); f["$gte"].(float64) != 2 {
		t.Fatalf("filter = %v", got["filter"])
	}
	if !strings.Contains(out.String(), "(1 documents)") {
		t.Fatalf("output = %s", out.String())
	}
}

func TestBadInput(t *testing.T) {
	c := client.New("http://127.0.0.1:1", "")
	for _, line := range []string{"insert players {nope", "get players", "find players limit=x", "frobnicate"} {
		if err := runLine(c, line, &bytes.Buffer{}); err == nil {
			t.Errorf("%q: want error", line)
		}
	}
}
