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
}

// notKept answers a change of the settings that was not kept: the file is not valid, or it could
// not be written. what names the settings in the log.
func notKept(w http.ResponseWriter, what string, err error) {
	if ie, ok := errors.AsType[*settings.InvalidError](err); ok {
		writeJSON(w, http.StatusConflict, map[string]string{"error": ie.Error()})
		return
	}
	slog.Error("keep "+what, "error", err)
	writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Check `journalctl -u sysdeck`"})
}
