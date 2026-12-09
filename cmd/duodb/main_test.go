package main

import (
	"bytes"
	"encoding/json"
	"fmt"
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

func TestSQLCommand(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		if r.URL.Path != "/v1/sql" || body["query"] != "SELECT id, name FROM users" {
			t.Errorf("unexpected request %s %v", r.URL.Path, body)
		}
		w.Write([]byte(`{"results":[{"columns":[{"name":"id","type":"BIGINT"},{"name":"name","type":"VARCHAR"}],"rows":[[76561198012345678,"Ann"],[2,null]]}]}`))
	}))
	defer srv.Close()
	var out bytes.Buffer
	if err := runLine(client.New(srv.URL, ""), "sql SELECT id, name FROM users", &out); err != nil {
		t.Fatal(err)
	}
	want := "id                 name\n-----------------  ----\n76561198012345678  Ann\n2                  NULL\n(2 rows)\n"
	if out.String() != want {
		t.Fatalf("got\n%s", out.String())
	}
}

func TestIndexCommands(t *testing.T) {
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		got = append(got, r.Method+" "+r.URL.Path+" "+fmt.Sprint(body))
		if r.Method == "GET" {
			w.Write([]byte(`{"indexes":[{"name":"citizenid","fields":["citizenid"],"unique":true},{"name":"key:owner","fields":["owner"],"source":"sql"}]}`))
		}
	}))
	defer srv.Close()
	c := client.New(srv.URL, "")
	var out bytes.Buffer
	for _, line := range []string{"index add players citizenid unique", "index add players job.name,job.grade name=job", "index ls players", "index drop players job"} {
		if err := runLine(c, line, &out); err != nil {
			t.Fatalf("%s: %v", line, err)
		}
	}
	want := []string{
		"POST /v1/collections/players/indexes map[fields:[citizenid] name: unique:true]",
		"POST /v1/collections/players/indexes map[fields:[job.name job.grade] name:job]",
		"GET /v1/collections/players/indexes map[]",
		"DELETE /v1/collections/players/indexes/job map[]",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("requests:\n%s", strings.Join(got, "\n"))
	}
	if !strings.Contains(out.String(), "key:owner                sql key  owner") {
		t.Fatalf("output:\n%s", out.String())
	}
}
