// Package server answers the HTTP requests: the API under /api, the front end everywhere else.
package server

import (
	"bytes"
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"io/fs"
	"log/slog"
	"net/http"
	"path"
	"strings"

	"github.com/zabriskije/nixdeck/internal/auth"
	"github.com/zabriskije/nixdeck/internal/images"
	"github.com/zabriskije/nixdeck/internal/journal"
	"github.com/zabriskije/nixdeck/internal/meta"
	"github.com/zabriskije/nixdeck/internal/metrics"
	"github.com/zabriskije/nixdeck/internal/settings"
	"github.com/zabriskije/nixdeck/internal/systemd"
)

// New returns the handler for the whole app: the services from units, their numbers from stats
// (nil: not measured), their logs from logs (nil: none), their files and the rebuild from nix
// (zero: none), the alerts from al (nil: none), how the settings'
// file is from st (nil: there is none), the front end from ui. The API asks for
// a sign-in through gate, or through the proxy in front with proxy (both nil: it asks for none).
func New(ui fs.FS, units systemd.Manager, stats Stats, logs journal.Reader, gate *auth.Gate, proxies Proxies, proxy *ProxyAuth, nix Nix, imgs Images, al Alerts, st Settings) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", health)
	mux.HandleFunc("GET /api/session", session(gate, proxy))
	mux.HandleFunc("POST /api/login", login(gate, proxies))
	mux.HandleFunc("POST /api/logout", logout(gate))
	mux.HandleFunc("POST /api/setup", setup(gate, proxies))
	mux.HandleFunc("POST /api/password", changePassword(gate))
	mux.HandleFunc("GET /api/sessions", listSessions(gate))
	mux.HandleFunc("GET /api/sessions/timeout", getTimeout(gate))
	mux.HandleFunc("PUT /api/sessions/timeout", setTimeout(gate, st))
	mux.HandleFunc("DELETE /api/sessions/{id}", endSession(gate))
	mux.HandleFunc("GET /api/system", system(stats))
	mux.HandleFunc("GET /api/units", listUnits(units))
	mux.HandleFunc("GET /api/events", events(units, stats, imgs, al, st, gate))
	mux.HandleFunc("POST /api/units/{name}/{action}", act(units))
	mux.HandleFunc("POST /api/units/{name}/update", updateImage(imgs))
	mux.HandleFunc("POST /api/updates/check", checkUpdates(imgs))
	mux.HandleFunc("GET /api/updates/schedule", getSchedule(imgs))
	mux.HandleFunc("PUT /api/updates/schedule", setSchedule(imgs))
	mux.HandleFunc("GET /api/images/prunable", listPrunable(imgs))
	mux.HandleFunc("POST /api/images/prune", prune(imgs))
	mux.HandleFunc("GET /api/alerts", withAlerts(al, getAlerts(stats)))
	mux.HandleFunc("PUT /api/alerts/events", withAlerts(al, setAlertEvents))
	mux.HandleFunc("PUT /api/alerts/muted", withAlerts(al, setMuted(units)))
	mux.HandleFunc("POST /api/alerts/channels", withAlerts(al, addChannel))
	mux.HandleFunc("PUT /api/alerts/channels/{id}", withAlerts(al, updateChannel))
	mux.HandleFunc("DELETE /api/alerts/channels/{id}", withAlerts(al, removeChannel))
	mux.HandleFunc("POST /api/alerts/test", withAlerts(al, testChannel))
	mux.HandleFunc("PUT /api/containers", setContainers(st))
	mux.HandleFunc("PUT /api/units/{name}/link", setLink(st))
	mux.HandleFunc("DELETE /api/units/{name}/link", setLink(st))
	mux.HandleFunc("GET /api/units/{name}/logs", logsOf(units, logs, nix.Folder))
	mux.HandleFunc("GET /api/units/{name}/logs/older", olderLogs(units, logs, nix.Folder))
	mux.HandleFunc("GET /api/files", listFiles(nix))
	mux.HandleFunc("GET /api/folder", listFolder(nix))
	mux.HandleFunc("GET /api/folder/{file}", readFolderFile(nix))
	mux.HandleFunc("POST /api/check", checkFile(nix))
	mux.HandleFunc("POST /api/convert", convertCompose(nix))
	mux.HandleFunc("POST /api/rebuild", startRebuild(nix))
	mux.HandleFunc("GET /api/rebuild", followRebuild(nix))
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
	})
	mux.Handle("/", frontEnd(ui, gate, proxy, units, stats, imgs, al, st))
	return http.NewCrossOriginProtection().Handler(guard(gate, proxy, proxies, mux))
}

func health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"name": meta.Name, "status": "ok"})
}

// frontEnd serves the files the web build made. A path that names no file gets index.html, so
// the front end's router decides what shows; assets under _app/immutable carry their hash in the
// name and are cached for good.
func frontEnd(ui fs.FS, gate *auth.Gate, proxy *ProxyAuth, units systemd.Manager, stats Stats, imgs Images, al Alerts, st Settings) http.Handler {
	files := http.FileServerFS(ui)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		page, err := fs.ReadFile(ui, "index.html")
		if err != nil {
			http.Error(w, "The front end is not built: run `just build`.", http.StatusServiceUnavailable)
			return
		}
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if info, err := fs.Stat(ui, name); name == "" || name == "index.html" || err != nil || info.IsDir() {
			servePage(w, r, page, gate, proxy, units, stats, imgs, al, st)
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

// initial is what the page carries, so the front end draws it without first asking: the session
// and, once signed in, what /api/system and the event stream would send first. What could not be
// read is left out, and the front end asks for it.
type initial struct {
	Session sessionState     `json:"session"`
	Units   []systemd.Unit   `json:"units,omitempty"`
	System  *metrics.Info    `json:"system,omitempty"`
	History []metrics.Point  `json:"history,omitempty"`
	Stats   *metrics.Reading `json:"stats,omitempty"`
	Updates *images.Updates  `json:"updates,omitempty"`
	// Muted is there, maybe empty, when the app has alerts.
	Muted      *[]string            `json:"muted,omitempty"`
	Settings   *settings.State      `json:"settings,omitempty"`
	Containers *settings.Containers `json:"containers,omitempty"`
}

// servePage sends index.html with initial in it. It holds this browser's data, so no cache keeps it.
func servePage(w http.ResponseWriter, r *http.Request, page []byte, gate *auth.Gate, proxy *ProxyAuth, units systemd.Manager, stats Stats, imgs Images, al Alerts, st Settings) {
	data := initial{Session: stateOf(gate, proxy, r)}
	if data.Session.SignedIn {
		ctx := r.Context()
		if list, err := units.Units(ctx); err == nil {
			data.Units = list
		}
		if stats != nil {
			if info, err := stats.Info(ctx); err == nil {
				data.System = &info
			}
			data.History = stats.History()
			watch, stop := context.WithCancel(ctx)
			select {
			case reading := <-stats.Watch(watch):
				data.Stats = &reading
			default:
			}
			stop()
		}
		if imgs != nil {
			watch, stop := context.WithCancel(ctx)
			u := <-imgs.Watch(watch)
			data.Updates = &u
			stop()
		}
		if al != nil {
			m := al.Muted()
			data.Muted = &m
		}
		if st != nil {
			state := st.State()
			data.Settings = &state
			c := st.Containers()
			data.Containers = &c
		}
	}
	// encode escapes <, > and &, so the JSON cannot close the script element.
	body, err := encode(data)
	if err != nil {
		slog.Error("write the page's data", "error", err)
		body = []byte("null")
	}
	script := append([]byte(`<script type="application/json" id="initial">`), body...)
	script = append(script, "</script></head>"...)
	page = bytes.Replace(page, []byte("</head>"), script, 1)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == http.MethodHead {
		return
	}
	// The last hour of numbers is most of it, and a fifth of that compressed.
	if gz := gzipped(w, r); gz != nil {
		_, _ = gz.Write(page)
		_ = gz.Close()
		return
	}
	_, _ = w.Write(page)
}

// encode is how all that goes to the browser is written: as json.Marshal does, but an empty list
// is always [], never null, which the front end would not expect.
func encode(v any) ([]byte, error) {
	return jsonv2.Marshal(v, json.DefaultOptionsV1(), jsonv2.FormatNilSliceAsNull(false))
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	out, err := encode(body)
	if err != nil {
		slog.Error("write an answer", "error", err)
		status, out = http.StatusInternalServerError, []byte(`{"error":"the answer could not be written"}`)
	}
	w.WriteHeader(status)
	_, _ = w.Write(append(out, '\n'))
}
