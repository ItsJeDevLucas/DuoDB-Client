// Command duodb-gui is the DuoDB desktop client (duodb-gui.exe on Windows).
//
// It serves its interface from an embedded web page on a private
// 127.0.0.1 port and shows it in a native window (WebView2 on Windows).
// Requests to the DuoDB server are forwarded through /server/, with the
// auth token added, so the page never talks to the network directly.
package main

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/ItsJeDevLucas/duodb-client/client"
)

var version = "0.1.0-dev"

//go:embed ui
var uiFiles embed.FS

// Settings are remembered between runs in the user's config folder.
type Settings struct {
	Host  string `json:"host"`
	Token string `json:"token"`
	// Prefs holds the interface's own preferences (theme, saved queries,
	// history). The Go side stores it but does not look inside.
	Prefs json.RawMessage `json:"prefs,omitempty"`
	// Profiles are saved server connections.
	Profiles []Profile `json:"profiles,omitempty"`
}

// Profile is a saved server connection.
type Profile struct {
	Name  string `json:"name"`
	Host  string `json:"host"`
	Token string `json:"token,omitempty"`
}

type app struct {
	mu       sync.RWMutex
	settings Settings
	addr     string // our own 127.0.0.1:port
}

func settingsPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "DuoDB", "gui.json")
}

func loadSettings() Settings {
	s := Settings{Host: "http://127.0.0.1:8090"}
	if p := settingsPath(); p != "" {
		if b, err := os.ReadFile(p); err == nil {
			_ = json.Unmarshal(b, &s)
		}
	}
	return s
}

func saveSettings(s Settings) error {
	p := settingsPath()
	if p == "" {
		return errors.New("no config folder")
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(s, "", "  ")
	// Write to a temporary file first so a crash never leaves half a file.
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

func main() {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		fatal(fmt.Errorf("cannot start the interface: %w", err))
	}
	a := &app{settings: loadSettings(), addr: ln.Addr().String()}
	go http.Serve(ln, a.handler())
	openWindow("DuoDB "+version, "http://"+a.addr+"/")
}

func (a *app) handler() http.Handler {
	ui, _ := fs.Sub(uiFiles, "ui")
	mux := http.NewServeMux()
	mux.Handle("/", http.FileServer(http.FS(ui)))
	mux.HandleFunc("GET /api/settings", a.getSettings)
	mux.HandleFunc("POST /api/connect", a.connect)
	mux.HandleFunc("GET /api/prefs", a.getPrefs)
	mux.HandleFunc("GET /api/profiles", a.listProfiles)
	mux.HandleFunc("POST /api/profiles", a.saveProfile)
	mux.HandleFunc("DELETE /api/profiles/{name}", a.deleteProfile)
	mux.HandleFunc("PUT /api/prefs", a.putPrefs)
	mux.Handle("/server/", a.proxy())
	return a.guard(mux)
}

// guard only answers requests addressed to our own host name, which blocks
// DNS-rebinding, and requires a custom header on API calls, which a web page
// on another origin cannot send without a CORS preflight we never approve.
func (a *app) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != a.addr {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if (strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/server/")) && r.Header.Get("X-DuoDB-GUI") != "1" {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (a *app) getSettings(w http.ResponseWriter, r *http.Request) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	writeJSON(w, 200, map[string]any{"mode": "desktop", "host": a.settings.Host, "hasToken": a.settings.Token != "", "version": version, "path": settingsPath()})
}

func (a *app) getPrefs(w http.ResponseWriter, r *http.Request) {
	a.mu.RLock()
	p := a.settings.Prefs
	a.mu.RUnlock()
	if len(p) == 0 {
		p = json.RawMessage("{}")
	}
	w.Header().Set("Content-Type", "application/json")
	w.Write(p)
}

func (a *app) putPrefs(w http.ResponseWriter, r *http.Request) {
	b, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil || !json.Valid(b) {
		writeJSON(w, 400, map[string]string{"error": "prefs must be JSON"})
		return
	}
	a.mu.Lock()
	a.settings.Prefs = b
	s := a.settings
	a.mu.Unlock()
	_ = saveSettings(s)
	w.WriteHeader(http.StatusNoContent)
}

func normHost(h string) (string, error) {
	host := strings.TrimRight(strings.TrimSpace(h), "/")
	if !strings.Contains(host, "://") {
		host = "http://" + host
	}
	u, err := url.Parse(host)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", errors.New("server address must look like http://127.0.0.1:8090")
	}
	return host, nil
}

func (a *app) listProfiles(w http.ResponseWriter, r *http.Request) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	out := []map[string]any{}
	for _, p := range a.settings.Profiles {
		out = append(out, map[string]any{"name": p.Name, "host": p.Host, "hasToken": p.Token != "",
			"active": p.Host == a.settings.Host && p.Token == a.settings.Token})
	}
	writeJSON(w, 200, map[string]any{"profiles": out})
}

// saveProfile stores a named connection. Without a token it saves the
// current connection's token when the host matches.
func (a *app) saveProfile(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name  string  `json:"name"`
		Host  string  `json:"host"`
		Token *string `json:"token"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || strings.TrimSpace(in.Name) == "" {
		writeJSON(w, 400, map[string]string{"error": "a profile needs a name"})
		return
	}
	host, err := normHost(in.Host)
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	a.mu.Lock()
	p := Profile{Name: strings.TrimSpace(in.Name), Host: host}
	if in.Token != nil {
		p.Token = *in.Token
	} else if host == a.settings.Host {
		p.Token = a.settings.Token
	}
	replaced := false
	for i := range a.settings.Profiles {
		if a.settings.Profiles[i].Name == p.Name {
			a.settings.Profiles[i], replaced = p, true
		}
	}
	if !replaced {
		a.settings.Profiles = append(a.settings.Profiles, p)
	}
	s := a.settings
	a.mu.Unlock()
	_ = saveSettings(s)
	w.WriteHeader(http.StatusNoContent)
}

func (a *app) deleteProfile(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	a.mu.Lock()
	kept := a.settings.Profiles[:0]
	for _, p := range a.settings.Profiles {
		if p.Name != name {
			kept = append(kept, p)
		}
	}
	a.settings.Profiles = kept
	s := a.settings
	a.mu.Unlock()
	_ = saveSettings(s)
	w.WriteHeader(http.StatusNoContent)
}

// connect checks the server and remembers the settings if it answers.
// An omitted token keeps the saved one.
func (a *app) connect(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Host    string  `json:"host"`
		Token   *string `json:"token"`
		Profile string  `json:"profile"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeJSON(w, 400, map[string]string{"error": "bad request"})
		return
	}
	a.mu.RLock()
	s := a.settings
	if in.Profile != "" {
		found := false
		for _, p := range s.Profiles {
			if p.Name == in.Profile {
				in.Host, in.Token, found = p.Host, &p.Token, true
			}
		}
		if !found {
			a.mu.RUnlock()
			writeJSON(w, 404, map[string]string{"error": "no saved connection called " + in.Profile})
			return
		}
	}
	a.mu.RUnlock()
	host, err := normHost(in.Host)
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	s.Host = host
	if in.Token != nil {
		s.Token = *in.Token
	}
	c := client.New(s.Host, s.Token)
	c.HTTP.Timeout = 5 * time.Second
	ver, err := c.Health()
	if err == nil {
		// Health needs no token, so also check one that does.
		_, err = c.Collections()
	}
	if err != nil {
		writeJSON(w, 502, map[string]string{"error": friendly(err)})
		return
	}
	a.mu.Lock()
	a.settings.Host, a.settings.Token = s.Host, s.Token
	s = a.settings
	a.mu.Unlock()
	_ = saveSettings(s)
	writeJSON(w, 200, map[string]string{"version": ver, "host": s.Host})
}

func friendly(err error) string {
	var se *client.Error
	if errors.As(err, &se) && se.Status == http.StatusUnauthorized {
		return "the server rejected the token (check server.http.auth_token in duodb.toml)"
	}
	var ne net.Error
	if errors.As(err, &ne) || strings.Contains(err.Error(), "connection refused") {
		return "cannot reach the server. Is duodb-server.exe running, and is the address right?"
	}
	return err.Error()
}

func (a *app) proxy() http.Handler {
	return &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			a.mu.RLock()
			s := a.settings
			a.mu.RUnlock()
			target, _ := url.Parse(s.Host)
			pr.SetURL(target)
			pr.Out.URL.Path = strings.TrimPrefix(pr.In.URL.Path, "/server")
			pr.Out.URL.RawPath = ""
			if raw := pr.In.URL.RawPath; raw != "" {
				pr.Out.URL.RawPath = strings.TrimPrefix(raw, "/server")
			}
			pr.Out.Header.Del("X-DuoDB-GUI")
			pr.Out.Header.Del("Cookie")
			if s.Token != "" {
				pr.Out.Header.Set("Authorization", "Bearer "+s.Token)
			}
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			writeJSON(w, 502, map[string]string{"error": friendly(err)})
		},
	}
}
