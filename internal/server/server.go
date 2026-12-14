// Package server answers the HTTP requests: the API under /api, the front end everywhere else.
package server

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"path"
	"strings"

	"github.com/zabriskije/sysdeck/internal/auth"
	"github.com/zabriskije/sysdeck/internal/journal"
	"github.com/zabriskije/sysdeck/internal/meta"
	"github.com/zabriskije/sysdeck/internal/systemd"
)

// New returns the handler for the whole app: the services from units, their numbers from stats
// (nil: not measured), their logs from logs (nil: none), their files and the rebuild from nix
// (zero: none), the front end from ui. The API asks for a sign-in through gate (nil: it asks for
// none).
func New(ui fs.FS, units systemd.Manager, stats Stats, logs journal.Reader, gate *auth.Gate, proxies Proxies, nix Nix) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", health)
	mux.HandleFunc("GET /api/session", session(gate))
	mux.HandleFunc("POST /api/login", login(gate, proxies))
	mux.HandleFunc("POST /api/logout", logout(gate))
	mux.HandleFunc("POST /api/setup", setup(gate, proxies))
	mux.HandleFunc("POST /api/password", changePassword(gate))
	mux.HandleFunc("GET /api/sessions", listSessions(gate))
	mux.HandleFunc("GET /api/sessions/timeout", getTimeout(gate))
	mux.HandleFunc("PUT /api/sessions/timeout", setTimeout(gate))
	mux.HandleFunc("DELETE /api/sessions/{id}", endSession(gate))
	mux.HandleFunc("GET /api/system", system(stats))
	mux.HandleFunc("GET /api/units", listUnits(units))
	mux.HandleFunc("GET /api/events", events(units, stats))
	mux.HandleFunc("POST /api/units/{name}/{action}", act(units))
	mux.HandleFunc("GET /api/units/{name}/logs", logsOf(units, logs))
	mux.HandleFunc("GET /api/units/{name}/logs/older", olderLogs(units, logs))
	mux.HandleFunc("GET /api/files", listFiles(nix))
	mux.HandleFunc("GET /api/units/{name}/file", readFile(nix))
	mux.HandleFunc("PUT /api/units/{name}/file", writeFile(nix))
	mux.HandleFunc("POST /api/check", checkFile(nix))
	mux.HandleFunc("POST /api/rebuild", startRebuild(nix))
	mux.HandleFunc("GET /api/rebuild", followRebuild(nix))
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
	})
	mux.Handle("/", frontEnd(ui))
	return http.NewCrossOriginProtection().Handler(guard(gate, proxies, mux))
}

func health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"name": meta.Name, "status": "ok"})
}

// frontEnd serves the files the web build made. A path that names no file gets index.html, so
// the front end's router decides what shows; assets under _app/immutable carry their hash in the
// name and are cached for good.
func frontEnd(ui fs.FS) http.Handler {
	files := http.FileServerFS(ui)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := fs.Stat(ui, "index.html"); err != nil {
			http.Error(w, "The front end is not built: run `just build`.", http.StatusServiceUnavailable)
			return
		}
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if name == "" {
			name = "index.html"
		}
		if info, err := fs.Stat(ui, name); err != nil || info.IsDir() {
			w.Header().Set("Cache-Control", "no-cache")
			http.ServeFileFS(w, r, ui, "index.html")
			return
		}
		if strings.HasPrefix(name, "_app/immutable/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		files.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
