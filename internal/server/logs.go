package server

import (
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/zabriskije/sysdeck/internal/journal"
	"github.com/zabriskije/sysdeck/internal/systemd"
)

// How many lines a log starts with, and each older page; how far back it may reach.
const (
	logLines = 1000
	logReach = 7 * 24 * time.Hour
)

// logsOf streams a container's log as Server-Sent Events: past (journal.Page), the lines since
// the time asked (?since=, a duration, 1h when not given; at most the last logLines), even when
// there are none; then lines, the new ones as they come. Only the containers' services are read.
func logsOf(units systemd.Manager, reader journal.Reader) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		name, since, ok := logRequest(w, r, units, reader)
		if !ok {
			return
		}
		ctx := r.Context()
		past, lines, err := reader.Follow(ctx, name, since, logLines)
		if !logRead(w, name, err) {
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		send, done := sender(w, strings.Contains(r.Header.Get("Accept-Encoding"), "gzip"))
		defer done()
		if !send("past", past) {
			return
		}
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
			case batch, ok := <-lines:
				if !ok {
					return
				}
				// Lines that came together go together.
				for more := true; more && len(batch) < logLines; {
					select {
					case next, open := <-lines:
						batch = append(batch, next...)
						more = open
					default:
						more = false
					}
				}
				if !send("lines", batch) {
					return
				}
			}
		}
	}
}

// olderLogs answers a page of a container's log older than the line at ?cursor=, back to ?since=
// as the stream takes it.
func olderLogs(units systemd.Manager, reader journal.Reader) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		name, since, ok := logRequest(w, r, units, reader)
		if !ok {
			return
		}
		cursor := r.URL.Query().Get("cursor")
		if cursor == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "cursor: where to read back from"})
			return
		}
		page, err := reader.Before(r.Context(), name, cursor, since, logLines)
		if logRead(w, name, err) {
			writeJSON(w, http.StatusOK, page)
		}
	}
}

// logRequest checks a request for a log: there are logs here, the name is a container's service,
// and since is a duration in reach. When it is not, it answers and reports false.
func logRequest(w http.ResponseWriter, r *http.Request, units systemd.Manager, reader journal.Reader) (string, time.Time, bool) {
	if reader == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "no logs here"})
		return "", time.Time{}, false
	}
	name := r.PathValue("name")
	list, err := units.Units(r.Context())
	if err != nil {
		slog.Error("list the services", "error", err)
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "systemd did not answer"})
		return "", time.Time{}, false
	}
	if !slices.ContainsFunc(list, func(u systemd.Unit) bool { return u.Name == name }) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "no such service"})
		return "", time.Time{}, false
	}
	back := time.Hour
	if s := r.URL.Query().Get("since"); s != "" {
		back, err = time.ParseDuration(s)
		if err != nil || back <= 0 || back > logReach {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "since: a duration up to 168h"})
			return "", time.Time{}, false
		}
	}
	return name, time.Now().Add(-back), true
}

// logRead answers a failed read of the journal, and reports whether it succeeded.
func logRead(w http.ResponseWriter, name string, err error) bool {
	switch {
	case err == nil:
		return true
	case errors.Is(err, systemd.ErrNoUnit):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "no such service"})
	default:
		slog.Error("read the journal", "unit", name, "error", err)
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "could not read the journal"})
	}
	return false
}
