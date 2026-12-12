package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/zabriskije/sysdeck/internal/metrics"
	"github.com/zabriskije/sysdeck/internal/systemd"
)

// system answers what the machine is.
func system(stats metrics.Source) http.HandlerFunc {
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
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "not allowed on this machine"})
		case errors.Is(err, systemd.ErrNoUnit):
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "no such service"})
		default:
			slog.Error("act on a service", "error", err)
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": "systemd refused"})
		}
	}
}

// keepAlive is how often a quiet stream sends a comment, so no proxy between takes it for dead.
const keepAlive = 25 * time.Second

// statsEvery is how often the stream sends the numbers.
var statsEvery = 5 * time.Second

// events streams the services as Server-Sent Events:
//   - snapshot: the whole list, first and again after systemd reloads;
//   - unit: one service's new state;
//   - removed: {"name"} of a service that left the list;
//   - stats: the numbers (metrics.Sample), first and then every statsEvery, when stats is not nil.
//
// When the stream ends the browser's EventSource reconnects and starts again from a snapshot.
func events(units systemd.Manager, stats metrics.Source) http.HandlerFunc {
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
		w.WriteHeader(http.StatusOK)
		send := sender(w)

		snapshot := func() bool {
			list, err := units.Units(ctx)
			if err != nil {
				slog.Error("list the services", "error", err)
				return false
			}
			return send("snapshot", list)
		}
		// A failed reading skips one turn: the services still stream.
		sample := func() bool {
			if stats == nil {
				return true
			}
			s, err := stats.Sample(ctx)
			if err != nil {
				slog.Error("measure", "error", err)
				return true
			}
			return send("stats", s)
		}
		if !snapshot() || !sample() {
			return
		}
		tick := time.NewTicker(keepAlive)
		defer tick.Stop()
		measure := time.NewTicker(statsEvery)
		defer measure.Stop()
		if stats == nil {
			measure.Stop()
		}
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				if !send("", nil) {
					return
				}
			case <-measure.C:
				if !sample() {
					return
				}
			case c, ok := <-changes:
				if !ok {
					return
				}
				var sent bool
				switch {
				case c.Reset:
					sent = snapshot()
				case c.Removed:
					sent = send("removed", map[string]string{"name": c.Unit.Name})
				default:
					sent = send("unit", c.Unit)
				}
				if !sent {
					return
				}
			}
		}
	}
}

// sender writes one event and flushes it. An empty event is a comment, which keeps the stream
// alive and shows nothing. It reports whether the browser is still there.
func sender(w http.ResponseWriter) func(event string, data any) bool {
	flush := http.NewResponseController(w)
	return func(event string, data any) bool {
		var err error
		if event == "" {
			_, err = fmt.Fprint(w, ": keep-alive\n\n")
		} else {
			var body []byte
			body, err = json.Marshal(data)
			if err == nil {
				_, err = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, body)
			}
		}
		return err == nil && flush.Flush() == nil
	}
}
