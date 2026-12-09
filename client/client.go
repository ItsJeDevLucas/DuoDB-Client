// Package client is a Go client for the DuoDB server's HTTP API.
package client

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Document is a JSON object.
type Document = map[string]any

// Client talks to one DuoDB server.
type Client struct {
	BaseURL string // e.g. http://127.0.0.1:8090
	Token   string // optional auth token
	HTTP    *http.Client
}

// New returns a client for baseURL.
func New(baseURL, token string) *Client {
	return &Client{
		BaseURL: strings.TrimRight(baseURL, "/"),
		Token:   token,
		HTTP:    &http.Client{Timeout: 30 * time.Second},
	}
}

// Error is an error returned by the server.
type Error struct {
	Status  int
	Message string
}

func (e *Error) Error() string { return fmt.Sprintf("server: %s (HTTP %d)", e.Message, e.Status) }

func seg(s string) string { return url.PathEscape(s) }

func (c *Client) do(method, path string, body, out any) error {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, c.BaseURL+path, rd)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		var e struct {
			Error string `json:"error"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&e)
		if e.Error == "" {
			e.Error = resp.Status
		}
		return &Error{Status: resp.StatusCode, Message: e.Error}
	}
	if out == nil || resp.StatusCode == http.StatusNoContent {
		return nil
	}
	dec := json.NewDecoder(resp.Body)
	dec.UseNumber()
	return dec.Decode(out)
}

// Health returns the server's version.
func (c *Client) Health() (string, error) {
	var out struct {
		Version string `json:"version"`
	}
	err := c.do("GET", "/v1/health", nil, &out)
	return out.Version, err
}

// Collections lists collection names.
func (c *Client) Collections() ([]string, error) {
	var out struct {
		Collections []string `json:"collections"`
	}
	err := c.do("GET", "/v1/collections", nil, &out)
	return out.Collections, err
}

// Insert adds a document and returns its _id.
func (c *Client) Insert(coll string, doc Document) (string, error) {
	var out struct {
		ID string `json:"_id"`
	}
	err := c.do("POST", "/v1/collections/"+seg(coll)+"/docs", doc, &out)
	return out.ID, err
}

// Get reads a document by _id.
func (c *Client) Get(coll, id string) (Document, error) {
	var out Document
	err := c.do("GET", "/v1/collections/"+seg(coll)+"/docs/"+seg(id), nil, &out)
	return out, err
}

// Replace overwrites a document.
func (c *Client) Replace(coll, id string, doc Document) error {
	return c.do("PUT", "/v1/collections/"+seg(coll)+"/docs/"+seg(id), doc, nil)
}

// Patch merges fields into a document.
func (c *Client) Patch(coll, id string, fields Document) error {
	return c.do("PATCH", "/v1/collections/"+seg(coll)+"/docs/"+seg(id), fields, nil)
}

// Delete removes a document.
func (c *Client) Delete(coll, id string) error {
	return c.do("DELETE", "/v1/collections/"+seg(coll)+"/docs/"+seg(id), nil, nil)
}

// FindOptions orders and limits Find.
type FindOptions struct {
	Sort  string
	Limit int
}

// Find returns documents matching filter.
func (c *Client) Find(coll string, filter Document, opts FindOptions) ([]Document, error) {
	var out struct {
		Docs []Document `json:"docs"`
	}
	body := map[string]any{"filter": filter, "sort": opts.Sort, "limit": opts.Limit}
	err := c.do("POST", "/v1/collections/"+seg(coll)+"/find", body, &out)
	return out.Docs, err
}

// Index is a secondary index on document fields.
type Index struct {
	Name   string   `json:"name"`
	Fields []string `json:"fields"`
	Unique bool     `json:"unique,omitempty"`
	Source string   `json:"source,omitempty"` // "sql" for indexes of SQL table keys
}

// Indexes lists the indexes of a collection. It needs server v0.4.0 or newer.
func (c *Client) Indexes(coll string) ([]Index, error) {
	var out struct {
		Indexes []Index `json:"indexes"`
	}
	err := c.do("GET", "/v1/collections/"+seg(coll)+"/indexes", nil, &out)
	return out.Indexes, err
}

// CreateIndex adds an index on fields (dotted paths for nested fields). With
// an empty name the fields joined by _ are used.
func (c *Client) CreateIndex(coll, name string, fields []string, unique bool) error {
	return c.do("POST", "/v1/collections/"+seg(coll)+"/indexes", Index{Name: name, Fields: fields, Unique: unique}, nil)
}

// DropIndex removes an index made with CreateIndex.
func (c *Client) DropIndex(coll, name string) error {
	return c.do("DELETE", "/v1/collections/"+seg(coll)+"/indexes/"+seg(name), nil, nil)
}

// KVGet reads a key. ok is false if the key does not exist.
func (c *Client) KVGet(bucket, key string) (value string, ok bool, err error) {
	var out struct {
		Value string `json:"value"`
	}
	err = c.do("GET", "/v1/kv/"+seg(bucket)+"/"+seg(key), nil, &out)
	if e, isErr := err.(*Error); isErr && e.Status == http.StatusNotFound {
		return "", false, nil
	}
	return out.Value, err == nil, err
}

// KVSet stores a key. ttl of 0 means it never expires.
func (c *Client) KVSet(bucket, key, value string, ttl time.Duration) error {
	return c.do("PUT", "/v1/kv/"+seg(bucket)+"/"+seg(key), map[string]any{"value": value, "ttl_seconds": int64(ttl / time.Second)}, nil)
}

// KVDelete removes a key.
func (c *Client) KVDelete(bucket, key string) error {
	return c.do("DELETE", "/v1/kv/"+seg(bucket)+"/"+seg(key), nil, nil)
}

// KVList lists keys in bucket starting with prefix.
func (c *Client) KVList(bucket, prefix string) ([]string, error) {
	var out struct {
		Keys []string `json:"keys"`
	}
	err := c.do("GET", "/v1/kv/"+seg(bucket)+"?prefix="+url.QueryEscape(prefix), nil, &out)
	return out.Keys, err
}

// SQLColumn is one column of a SQL result.
type SQLColumn struct {
	Name  string `json:"name"`
	Type  string `json:"type"`
	Table string `json:"table,omitempty"`
}

// SQLResult is the result of one SQL statement. Columns and Rows are set for
// statements that return rows. Numbers in Rows are json.Number, so large
// integers stay exact; binary data that is not text starts with "base64:".
type SQLResult struct {
	Columns  []SQLColumn `json:"columns"`
	Rows     [][]any     `json:"rows"`
	Affected uint64      `json:"affected"`
	InsertID uint64      `json:"insert_id"`
	Info     string      `json:"info"`
}

// SQL runs one or more SQL statements (separated by ;) with ? placeholders
// filled from args, and returns one result per statement. It needs DuoDB
// server v0.3.1 or newer.
func (c *Client) SQL(query string, args ...any) ([]SQLResult, error) {
	if args == nil {
		args = []any{}
	}
	var out struct {
		Results []SQLResult `json:"results"`
	}
	err := c.do("POST", "/v1/sql", map[string]any{"query": query, "args": args}, &out)
	var e *Error
	if errors.As(err, &e) && e.Status == http.StatusNotFound {
		return nil, fmt.Errorf("this server has no SQL yet; update duodb-server to v0.3.1 or newer")
	}
	return out.Results, err
}
