package server

import (
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/zabriskije/nixdeck/internal/alerts"
	"github.com/zabriskije/nixdeck/internal/auth"
	"github.com/zabriskije/nixdeck/internal/images"
	"github.com/zabriskije/nixdeck/internal/meta"
	"github.com/zabriskije/nixdeck/internal/metrics"
	"github.com/zabriskije/nixdeck/internal/settings"
	"github.com/zabriskije/nixdeck/internal/systemd"
)

// Stats is where the numbers come from: metrics.Recorder.
type Stats interface {
	Info(ctx context.Context) (metrics.Info, error)
	// History is the recent points, oldest first.
	History() []metrics.Point
	// Watch hands over the latest reading and then each new one, until ctx ends.
	Watch(ctx context.Context) <-chan metrics.Reading
	// Live is Watch for an open page: the readings come more often meanwhile.
	Live(ctx context.Context) <-chan metrics.Reading
}

// system answers what the machine is.
func system(stats Stats) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if stats == nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "not measured here"})
			return
		}
		info, err := stats.Info(r.Context())
		if err != nil {
			slog.Error("read the system", "error", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not read the system"})
			return
		}
		writeJSON(w, http.StatusOK, info)
	}
}

func listUnits(units systemd.Manager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		list, err := units.Units(r.Context())
		if err != nil {
			slog.Error("list the services", "error", err)
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": "systemd did not answer"})
			return
		}
		writeJSON(w, http.StatusOK, list)
	}
}

// act starts, stops or restarts a service. It answers once systemd has the job: the new state
// follows on the event stream.
func act(units systemd.Manager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		name, action := r.PathValue("name"), systemd.Action(r.PathValue("action"))
		if !action.Valid() {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
			return
		}
		err := units.Act(r.Context(), name, action)
		switch {
		case err == nil:
			writeJSON(w, http.StatusAccepted, map[string]string{"status": "queued"})
		case errors.Is(err, systemd.ErrDenied):
			writeJSON(w, http.StatusForbidden, map[string]string{"error": meta.Name + " is not allowed to. Check the NixOS module's configuration"})
		case errors.Is(err, systemd.ErrNoUnit):
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "its service no longer exists. Reload the page"})
		default:
			slog.Error("act on a service", "error", err)
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": "systemd refused. Check its logs"})
		}
	}
}

// keepAlive is how often a quiet stream sends a comment, so no proxy between takes it for dead.
const keepAlive = 25 * time.Second

// events streams the services as Server-Sent Events:
//   - snapshot: the whole list, first and again after systemd reloads;
//   - unit: one service's new state;
//   - history: the recent points (metrics.Point), once, when stats is not nil; with ?after= (ms
//     since 1970) only those after it, as the page already carries the ones before;
//   - stats: the latest numbers (metrics.Reading), then each new reading;
//   - updates: the images' updates (images.Updates), then on each change, when imgs is not nil;
//   - muted: the containers' services whose alerts are off, then on each change, when al is not
//     nil;
//   - alertFailed: an alert a channel could not send (alerts.Failure), when al is not nil;
//   - settings: how the settings' file is (settings.State), at once and on each change, when st is
//     not nil;
//   - signIn: another browser signed in (signIn), when gate is not nil.
//
// When the stream ends the browser's EventSource reconnects and starts again from a snapshot.
func events(units systemd.Manager, stats Stats, imgs Images, al Alerts, st Settings, gate *auth.Gate) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		// Watch before listing, so a change between the two is not lost.
		changes, err := units.Watch(ctx)
		if err != nil {
			slog.Error("watch the services", "error", err)
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": "systemd did not answer"})
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		send, done := sender(w, r)
		defer done()

		snapshot := func() bool {
			list, err := units.Units(ctx)
			if err != nil {
				slog.Error("list the services", "error", err)
				return false
			}
			return send("snapshot", list)
		}
		if !snapshot() {
			return
		}
		var readings <-chan metrics.Reading
		if stats != nil {
			if !send("history", pointsAfter(stats.History(), r.URL.Query().Get("after"))) {
				return
			}
			readings = stats.Live(ctx)
		}
		var updates <-chan images.Updates
		if imgs != nil {
			updates = imgs.Watch(ctx)
		}
		var muted <-chan []string
		var failures <-chan alerts.Failure
		if al != nil {
			muted = al.WatchMuted(ctx)
			failures = al.WatchFailures(ctx)
		}
		var states <-chan settings.State
		var shown <-chan settings.Containers
		if st != nil {
			states = st.WatchState(ctx)
			shown = st.WatchContainers(ctx)
		}
		var signIns <-chan auth.Session
		if gate != nil {
			signIns = gate.WatchSignIns(ctx)
		}
		own, _ := current(r)
		tick := time.NewTicker(keepAlive)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				if !send("", nil) {
					return
				}
			case r := <-readings:
				if !send("stats", r) {
					return
				}
			case u := <-updates:
				if !send("updates", u) {
					return
				}
			case m := <-muted:
				if !send("muted", m) {
					return
				}
			case f := <-failures:
				if !send("alertFailed", f) {
					return
				}
			case s := <-states:
				if !send("settings", s) {
					return
				}
			case c := <-shown:
				if !send("containers", c) {
					return
				}
			case s := <-signIns:
				if s.ID == own.ID {
					continue
				}
				if !send("signIn", signInView{ID: s.ID, Browser: s.Browser, IP: s.IP}) {
					return
				}
			case c, ok := <-changes:
				if !ok {
					return
				}
				var sent bool
				if c.Reset {
					sent = snapshot()
				} else {
					sent = send("unit", c.Unit)
				}
				if !sent {
					return
				}
			}
		}
	}
}

// signInView is a new session as another browser's page shows it: no token.
type signInView struct {
	ID      string `json:"id"`
	Browser string `json:"browser"`
	IP      string `json:"ip"`
}

// gzipped is a writer that compresses into w, when the browser takes it: then the caller closes
// it at the end. Nil: the browser does not, and the answer goes as it is.
func gzipped(w http.ResponseWriter, r *http.Request) *gzip.Writer {
	if !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		return nil
	}
	w.Header().Set("Content-Encoding", "gzip")
	w.Header().Add("Vary", "Accept-Encoding")
	return gzip.NewWriter(w)
}

// pointsAfter is the points after the time after names, in milliseconds since 1970; all of them
// when it names none.
func pointsAfter(points []metrics.Point, after string) []metrics.Point {
	ms, err := strconv.ParseInt(after, 10, 64)
	if err != nil {
		return points
	}
	t := time.UnixMilli(ms)
	i, _ := slices.BinarySearchFunc(points, t, func(p metrics.Point, t time.Time) int {
		if p.Time.After(t) {
			return 1
		}
		return -1
	})
	return points[i:]
}

// sender starts the stream and gives what writes one event and flushes it, and what ends the
// stream. An empty event is a comment, which keeps the stream alive and shows nothing. Sending
// reports whether the browser is still there. Compressed, the first hour of numbers is a fifth.
func sender(w http.ResponseWriter, r *http.Request) (send func(event string, data any) bool, done func()) {
	flush := http.NewResponseController(w)
	out := io.Writer(w)
	flushAll := flush.Flush
	done = func() {}
	if gz := gzipped(w, r); gz != nil {
		out = gz
		flushAll = func() error {
			if err := gz.Flush(); err != nil {
				return err
			}
			return flush.Flush()
		}
		done = func() { _ = gz.Close() }
	}
	w.WriteHeader(http.StatusOK)
	send = func(event string, data any) bool {
		var err error
		if event == "" {
			_, err = fmt.Fprint(out, ": keep-alive\n\n")
		} else {
			var body []byte
			body, err = encode(data)
			if err == nil {
				_, err = fmt.Fprintf(out, "event: %s\ndata: %s\n\n", event, body)
			}
		}
		return err == nil && flushAll() == nil
	}
	return send, done
}
