package server

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/zabriskije/sysdeck/internal/settings"
)

// Settings says how the settings' file is: settings.Store.
type Settings interface {
	State() settings.State
	// WatchState hands over State at once and then on each change, until ctx ends.
	WatchState(ctx context.Context) <-chan settings.State
	// SetSessionTimeout keeps one of auth.Timeouts, else auth.ErrTimeout.
	SetSessionTimeout(name string) error
}

// notKept answers a change of the settings that was not kept: the NixOS configuration sets them, the
// file is not valid, or it could not be written. what names the settings in the log.
func notKept(w http.ResponseWriter, what string, err error) {
	if ie, ok := errors.AsType[*settings.InvalidError](err); ok {
		writeJSON(w, http.StatusConflict, map[string]string{"error": ie.Error()})
		return
	}
	if errors.Is(err, settings.ErrManaged) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	slog.Error("keep "+what, "error", err)
	writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Check `journalctl -u sysdeck`"})
}
