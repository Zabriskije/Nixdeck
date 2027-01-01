package server

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/zabriskije/nixdeck/internal/compose"
	"github.com/zabriskije/nixdeck/internal/journal"
	"github.com/zabriskije/nixdeck/internal/meta"
	"github.com/zabriskije/nixdeck/internal/nixos"
	"github.com/zabriskije/nixdeck/internal/systemd"
)

// Nix is the editing of the containers' files, their check and the rebuild; zero when the app
// has no folder.
type Nix struct {
	Files   nixos.Files
	Folder  nixos.Folder
	Check   nixos.Checker
	Rebuild nixos.Rebuilder
	// Compose is what a Compose file converted takes beside its text and name: where its data go,
	// and the containers' engine.
	Compose compose.Options
}

func (n Nix) on() bool {
	return n.Files != nil && n.Folder != nil && n.Check != nil && n.Rebuild != nil
}

// maxFile is the largest file the app takes to check.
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

// convertCompose answers a Compose file's text as a Nix file, {"content": "..."}, or why it
// cannot be, 422 {"error": "..."}. The Nix file's name names the project when the text does not.
func convertCompose(n Nix) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if nixOff(w, n) {
			return
		}
		var body struct {
			Content *string `json:"content"`
			Name    string  `json:"name"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxFile)).Decode(&body); err != nil || body.Content == nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "content: the Compose file's text, up to 1 MiB; name: the Nix file's"})
			return
		}
		o := n.Compose
		o.Name = strings.TrimSuffix(body.Name, ".nix")
		out, err := compose.Convert(r.Context(), *body.Content, o)
		if err != nil {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"content": out})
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

// listFolder answers where the folder is, its files, what each declares and its state, and the
// last rebuild.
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
		// The last rebuild comes along, so a page shows it with the files rather than after.
		last, err := n.Rebuild.Last(r.Context())
		if err != nil {
			slog.Error("read the rebuild", "error", err)
			last = systemd.Run{State: systemd.Idle}
		}
		writeJSON(w, http.StatusOK, map[string]any{"folder": n.Folder.Path(), "files": files, "rebuild": toRun(last)})
	}
}

// readFolderFile answers a file of the folder, by its name.
func readFolderFile(n Nix) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if nixOff(w, n) {
			return
		}
		name := r.PathValue("file")
		content, err := n.Folder.Read(name)
		switch {
		case err == nil:
			writeJSON(w, http.StatusOK, map[string]string{"content": content})
		case errors.Is(err, nixos.ErrNotManaged):
			writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error(), "file": name})
		default:
			slog.Error("read a file of the folder", "file", name, "error", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Check `journalctl -u nixdeck`"})
		}
	}
}

// maxChanges is the most the app takes to write before a rebuild, files and states together.
const maxChanges = 16 << 20

// startRebuild writes the changes in the body, if any ({"files": {name: text}, "states":
// {name: state}, "delete": [name]}), all or none, then starts a rebuild.
func startRebuild(n Nix) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if nixOff(w, n) {
			return
		}
		var changes nixos.Changes
		err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxChanges)).Decode(&changes)
		if err != nil && !errors.Is(err, io.EOF) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "files and states: by file name, up to 16 MiB"})
			return
		}
		last, err := n.Rebuild.Last(r.Context())
		if err == nil && last.State == systemd.Running {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "another rebuild is running. Wait for it to finish"})
			return
		}
		if !applied(w, n.Folder.Apply(r.Context(), changes)) {
			return
		}
		started, err := n.Rebuild.Start(r.Context())
		switch {
		case err == nil:
			slog.Info("rebuild started", "files", len(changes.Files), "states", len(changes.States), "created", len(changes.Create), "deleted", len(changes.Delete))
			writeJSON(w, http.StatusOK, toRun(started))
		case errors.Is(err, nixos.ErrRunning):
			writeJSON(w, http.StatusConflict, map[string]string{"error": "another rebuild is running. Wait for it to finish"})
		case errors.Is(err, systemd.ErrDenied):
			writeJSON(w, http.StatusForbidden, map[string]string{"error": meta.Name + " is not allowed to. Check the NixOS module's configuration"})
		default:
			slog.Error("start the rebuild", "error", err)
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": "systemd did not start it. Check `journalctl -u nixdeck-rebuild`"})
		}
	}
}

// applied answers a refused or failed write of the changes, and reports whether it succeeded.
func applied(w http.ResponseWriter, err error) bool {
	var outside *nixos.NotInFolderError
	var unmanaged *nixos.UnmanagedError
	var dependents *nixos.DependentsError
	var ownStart *nixos.OwnStartError
	var badName *nixos.BadNameError
	var exists *nixos.ExistsError
	switch {
	case err == nil:
		return true
	case errors.Is(err, nixos.ErrUnknownState):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "state: autostart, manual or disabled"})
	case errors.As(err, &badName):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error(), "file": badName.File})
	case errors.As(err, &exists):
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error(), "file": exists.File})
	case errors.As(err, &outside):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error(), "file": outside.File})
	case errors.As(err, &unmanaged):
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error(), "file": unmanaged.File, "unmanaged": unmanaged.Reason})
	case errors.As(err, &ownStart):
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error(), "file": ownStart.File})
	case errors.As(err, &dependents):
		writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error(), "file": dependents.File, "dependents": dependents.Names})
	default:
		slog.Error("write the changes", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not save the changes, so the rebuild did not start. Check `journalctl -u nixdeck`"})
	}
	return false
}

// rebuildCheck is how often a running rebuild's state is read.
const rebuildCheck = time.Second

// rebuildLines is how much of a rebuild's output is shown: at most its last lines.
const rebuildLines = 1000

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
		past, lines, err := n.Rebuild.Follow(ctx, last.Started, rebuildLines)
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
