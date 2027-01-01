package server

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/zabriskije/nixdeck/internal/journal"
	"github.com/zabriskije/nixdeck/internal/nixos"
	"github.com/zabriskije/nixdeck/internal/systemd"
)

// logLines is how many lines a log starts with, and each older page: more would slow the page,
// which draws them all.
const logLines = 300

// logsOf streams a container's log as Server-Sent Events: past (journal.Page), the last logLines
// lines, whenever they are from, even when there are none; then lines, the new ones as they come. Only the containers' services are read,
// and the targets of the groups in the folder, whose log is their containers' together.
func logsOf(units systemd.Manager, reader journal.Reader, folder nixos.Folder) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		name, read, ok := logRequest(w, r, units, reader, folder)
		if !ok {
			return
		}
		ctx := r.Context()
		past, lines, err := reader.Follow(ctx, read, time.Time{}, logLines)
		if !logRead(w, name, err) {
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		send, done := sender(w, r)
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

// olderLogs answers a page of a container's log older than the line at ?cursor=.
func olderLogs(units systemd.Manager, reader journal.Reader, folder nixos.Folder) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		name, read, ok := logRequest(w, r, units, reader, folder)
		if !ok {
			return
		}
		cursor := r.URL.Query().Get("cursor")
		if cursor == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "cursor: where to read back from"})
			return
		}
		page, err := reader.Before(r.Context(), read, cursor, logLines)
		if logRead(w, name, err) {
			writeJSON(w, http.StatusOK, page)
		}
	}
}

// logRequest checks a request for a log: there are logs here, and the name is a container's
// service or a group's target. It gives the units to read: the service, or the group's
// containers' ones. When it is not, it answers and reports false.
func logRequest(w http.ResponseWriter, r *http.Request, units systemd.Manager, reader journal.Reader, folder nixos.Folder) (string, []string, bool) {
	if reader == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "no logs here"})
		return "", nil, false
	}
	name := r.PathValue("name")
	read, err := logUnits(r.Context(), name, units, folder)
	if err != nil {
		slog.Error("list the services", "error", err)
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "systemd did not answer"})
		return "", nil, false
	}
	if read == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "no such service"})
		return "", nil, false
	}
	return name, read, true
}

// logUnits is the units whose log name is: a container's service, or the containers of a group
// the app manages, by its target. Nil when it is neither.
func logUnits(ctx context.Context, name string, units systemd.Manager, folder nixos.Folder) ([]string, error) {
	list, err := units.Units(ctx)
	if err != nil {
		return nil, err
	}
	if slices.ContainsFunc(list, func(u systemd.Unit) bool { return u.Name == name }) {
		return []string{name}, nil
	}
	group, ok := strings.CutSuffix(name, ".target")
	if !ok || folder == nil {
		return nil, nil
	}
	files, err := folder.List()
	if err != nil {
		return nil, err
	}
	for _, f := range files {
		if f.Built && f.Group == group && f.Unmanaged == nil && len(f.Units) > 0 {
			return f.Units, nil
		}
	}
	return nil, nil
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
