package server

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/zabriskije/sysdeck/internal/journal"
	"github.com/zabriskije/sysdeck/internal/nixos"
	"github.com/zabriskije/sysdeck/internal/systemd"
)

// Nix is the editing of the containers' files, their check and the rebuild; zero when the app
// has no folder.
type Nix struct {
	Files   nixos.Files
	Folder  nixos.Folder
	Check   nixos.Checker
	Rebuild nixos.Rebuilder
}

func (n Nix) on() bool {
	return n.Files != nil && n.Folder != nil && n.Check != nil && n.Rebuild != nil
}

// maxFile is the largest file the app takes to write.
const maxFile = 1 << 20

// run is a rebuild as the API gives it: its state and when it started, in milliseconds since
// 1970 (0: never).
type run struct {
	State   systemd.RunState `json:"state"`
	Started int64            `json:"started"`
}

func toRun(r systemd.Run) run {
	out := run{State: r.State}
	if !r.Started.IsZero() {
		out.Started = r.Started.UnixMilli()
	}
	return out
}

// nixOff answers when the app has no folder, and reports whether it did.
func nixOff(w http.ResponseWriter, n Nix) bool {
	if n.on() {
		return false
	}
	writeJSON(w, http.StatusNotFound, map[string]string{"error": "no containers' folder"})
	return true
}

// listFiles answers which containers' files the app may edit, by service.
func listFiles(n Nix) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if nixOff(w, n) {
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"files": n.Files.Paths()})
	}
}

func readFile(n Nix) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if nixOff(w, n) {
			return
		}
		name := r.PathValue("name")
		content, err := n.Files.Read(name)
		if !fileDone(w, name, err) {
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"path": n.Files.Paths()[name], "content": content})
	}
}

func writeFile(n Nix) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if nixOff(w, n) {
			return
		}
		content, ok := fileText(w, r)
		if !ok {
			return
		}
		name := r.PathValue("name")
		if fileDone(w, name, n.Files.Write(name, content)) {
			w.WriteHeader(http.StatusNoContent)
		}
	}
}

// checkFile answers what is wrong in a file's text, if anything: {"problem": null} when nothing.
func checkFile(n Nix) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if nixOff(w, n) {
			return
		}
		content, ok := fileText(w, r)
		if !ok {
			return
		}
		problem, err := n.Check.Check(r.Context(), content)
		if err != nil {
			slog.Error("check a file", "error", err)
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": "could not check the file"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"problem": problem})
	}
}

// fileText reads a file's text from the body, {"content": "..."}, or answers that it is missing.
func fileText(w http.ResponseWriter, r *http.Request) (string, bool) {
	var body struct {
		Content *string `json:"content"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxFile)).Decode(&body); err != nil || body.Content == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "content: the file's text, up to 1 MiB"})
		return "", false
	}
	return *body.Content, true
}

// fileDone answers a failed read or write of a file, and reports whether it succeeded.
func fileDone(w http.ResponseWriter, name string, err error) bool {
	switch {
	case err == nil:
		return true
	case errors.Is(err, nixos.ErrNotManaged):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not in the containers' folder"})
	default:
		slog.Error("the container's file", "unit", name, "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not read or write the file"})
	}
	return false
}

// listFolder answers the folder's files, what each declares and its state.
func listFolder(n Nix) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if nixOff(w, n) {
			return
		}
		files, err := n.Folder.List()
		if err != nil {
			slog.Error("read the containers' folder", "error", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not read the folder"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"files": files})
	}
}

// setState writes a file's state, {"state": "autostart" | "manual" | "disabled"}, for the next
// rebuild.
func setState(n Nix) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if nixOff(w, n) {
			return
		}
		var body struct {
			State nixos.State `json:"state"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "state: autostart, manual or disabled"})
			return
		}
		name := r.PathValue("file")
		err := n.Folder.SetState(r.Context(), name, body.State)
		var unmanaged *nixos.UnmanagedError
		var dependents *nixos.DependentsError
		switch {
		case err == nil:
			slog.Info("state set", "file", name, "state", body.State)
			w.WriteHeader(http.StatusNoContent)
		case errors.Is(err, nixos.ErrUnknownState):
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "state: autostart, manual or disabled"})
		case errors.Is(err, nixos.ErrNotManaged):
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "not in the containers' folder"})
		case errors.Is(err, nixos.ErrNotBuilt):
			writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		case errors.As(err, &unmanaged):
			writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error(), "unmanaged": unmanaged.Reason})
		case errors.As(err, &dependents):
			writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error(), "dependents": dependents.Names})
		default:
			slog.Error("set a file's state", "file", name, "error", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not write the state"})
		}
	}
}

func startRebuild(n Nix) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if nixOff(w, n) {
			return
		}
		started, err := n.Rebuild.Start(r.Context())
		switch {
		case err == nil:
			slog.Info("rebuild started")
			writeJSON(w, http.StatusOK, toRun(started))
		case errors.Is(err, nixos.ErrRunning):
			writeJSON(w, http.StatusConflict, map[string]string{"error": "a rebuild is already running"})
		case errors.Is(err, systemd.ErrDenied):
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "not allowed to rebuild"})
		default:
			slog.Error("start the rebuild", "error", err)
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": "systemd did not start the rebuild"})
		}
	}
}

// rebuildCheck is how often a running rebuild's state is read.
const rebuildCheck = time.Second

// followRebuild streams the last rebuild as Server-Sent Events: run, its state; past, its output
// so far, and lines, the new output as it comes, unless it never ran; run again when it ends,
// and then the stream ends too.
func followRebuild(n Nix) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if nixOff(w, n) {
			return
		}
		ctx := r.Context()
		last, err := n.Rebuild.Last(ctx)
		if err != nil {
			slog.Error("read the rebuild", "error", err)
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": "systemd did not answer"})
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		send, done := sender(w, r)
		defer done()
		if !send("run", toRun(last)) || last.State == systemd.Idle {
			return
		}
		past, lines, err := n.Rebuild.Follow(ctx, last.Started, logLines)
		if err != nil {
			slog.Error("read the rebuild's output", "error", err)
			return
		}
		if !send("past", past) {
			return
		}
		check := time.NewTicker(rebuildCheck)
		defer check.Stop()
		for last.State == systemd.Running {
			select {
			case <-ctx.Done():
				return
			case batch, ok := <-lines:
				if !ok {
					return
				}
				if !send("lines", batch) {
					return
				}
			case <-check.C:
				now, err := n.Rebuild.Last(ctx)
				if err != nil {
					slog.Error("read the rebuild", "error", err)
					return
				}
				if now.State != systemd.Running {
					// What the journal has not handed over yet.
					drain(lines, send, rebuildCheck)
					last = now
				}
			}
		}
		send("run", toRun(last))
	}
}

// drain sends what comes on lines within wait.
func drain(lines <-chan []journal.Entry, send func(string, any) bool, wait time.Duration) {
	stop := time.After(wait)
	for {
		select {
		case batch, ok := <-lines:
			if !ok || !send("lines", batch) {
				return
			}
		case <-stop:
			return
		}
	}
}
