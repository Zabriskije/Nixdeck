package server

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/zabriskije/sysdeck/internal/settings"
	"github.com/zabriskije/sysdeck/internal/systemd"
)

// Settings says how the settings' file is: settings.Store.
type Settings interface {
	State() settings.State
	// WatchState hands over State at once and then on each change, until ctx ends.
	WatchState(ctx context.Context) <-chan settings.State
	// SetSessionTimeout keeps one of auth.Timeouts, else auth.ErrTimeout.
	SetSessionTimeout(name string) error
	// Containers is what shows after the containers' names; WatchContainers hands it over at once
	// and then on each change, until ctx ends.
	Containers() settings.Containers
	WatchContainers(ctx context.Context) <-chan settings.Containers
	// SetContainers leaves the links as they are; SetLink keeps one, or with nil removes it.
	SetContainers(c settings.Containers) error
	SetLink(unit string, l *settings.Link) error
}

var errNoSettings = map[string]string{"error": "no settings here"}

// setContainers chooses what shows after the containers' names.
func setContainers(st Settings) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if st == nil {
			writeJSON(w, http.StatusNotFound, errNoSettings)
			return
		}
		var body struct {
			ShowPorts bool `json:"showPorts"`
			NewTab    bool `json:"newTab"`
		}
		if !readJSONUpTo(w, r, &body, 1<<10) {
			return
		}
		if err := st.SetContainers(settings.Containers{ShowPorts: body.ShowPorts, NewTab: body.NewTab}); err != nil {
			notKept(w, "what shows after the containers' names", err)
			return
		}
		writeJSON(w, http.StatusOK, st.Containers())
	}
}

// setLink keeps a container's link or a group's, or removes it, and answers with all that is kept.
func setLink(st Settings) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if st == nil {
			writeJSON(w, http.StatusNotFound, errNoSettings)
			return
		}
		var link *settings.Link
		if r.Method != http.MethodDelete {
			link = &settings.Link{}
			if !readJSONUpTo(w, r, link, 16<<10) {
				return
			}
		}
		unit := r.PathValue("name")
		err := st.SetLink(unit, link)
		if errors.Is(err, settings.ErrGone) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "`" + systemd.DisplayName(unit) + "` no longer exists"})
			return
		}
		if le, ok := errors.AsType[*settings.LinkError](err); ok {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": le.Msg, "field": le.Field})
			return
		}
		if err != nil {
			notKept(w, "the containers' links", err)
			return
		}
		writeJSON(w, http.StatusOK, st.Containers())
	}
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
