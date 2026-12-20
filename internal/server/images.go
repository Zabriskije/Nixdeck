package server

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/zabriskije/sysdeck/internal/images"
)

// Images keeps the containers' images current and the engines clean: images.Manager, or
// images.Demo.
type Images interface {
	// Watch hands over the updates at once and then on each change, until ctx ends.
	Watch(ctx context.Context) <-chan images.Updates
	// Check starts a check for updates, unless one runs.
	Check()
	// Update starts a container's update; images.ErrNoUpdate when there is none to take.
	Update(unit string) error
	Prunable(ctx context.Context) ([]images.Prunable, error)
	// Prune removes the images named that no container needs, and says how much room they held.
	Prune(ctx context.Context, ids []string) (int64, error)
	// Schedule says when the images update by themselves; SetSchedule chooses it.
	Schedule() images.Schedule
	SetSchedule(s images.Schedule) error
}

var errNoImages = map[string]string{"error": "no images here"}

// checkUpdates starts a check: its state and what it finds follow on the event stream.
func checkUpdates(imgs Images) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if imgs == nil {
			writeJSON(w, http.StatusNotFound, errNoImages)
			return
		}
		imgs.Check()
		writeJSON(w, http.StatusAccepted, map[string]string{"status": "checking"})
	}
}

// updateImage starts a container's update: its state follows on the event stream.
func updateImage(imgs Images) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if imgs == nil {
			writeJSON(w, http.StatusNotFound, errNoImages)
			return
		}
		err := imgs.Update(r.PathValue("name"))
		switch {
		case err == nil:
			writeJSON(w, http.StatusAccepted, map[string]string{"status": "updating"})
		case errors.Is(err, images.ErrNoUpdate):
			writeJSON(w, http.StatusConflict, map[string]string{"error": "no update to take"})
		default:
			slog.Error("update an image", "error", err)
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": "the update did not start"})
		}
	}
}

func listPrunable(imgs Images) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if imgs == nil {
			writeJSON(w, http.StatusNotFound, errNoImages)
			return
		}
		list, err := imgs.Prunable(r.Context())
		if err != nil {
			slog.Error("list the images to prune", "error", err)
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": "Docker or Podman did not answer"})
			return
		}
		writeJSON(w, http.StatusOK, list)
	}
}

// prune removes the images it is given that are still prunable: those the list showed.
func prune(imgs Images) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if imgs == nil {
			writeJSON(w, http.StatusNotFound, errNoImages)
			return
		}
		var body struct {
			IDs []string `json:"ids"`
		}
		if !readJSONUpTo(w, r, &body, 64<<10) {
			return
		}
		freed, err := imgs.Prune(r.Context(), body.IDs)
		if err != nil {
			slog.Error("prune the images", "error", err)
			msg := "Docker or Podman did not answer"
			if nr, ok := errors.AsType[*images.NotRemoved](err); ok {
				msg = nr.Error()
			}
			writeJSON(w, http.StatusBadGateway, map[string]any{"error": msg, "freed": freed})
			return
		}
		writeJSON(w, http.StatusOK, map[string]int64{"freed": freed})
	}
}

func getSchedule(imgs Images) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if imgs == nil {
			writeJSON(w, http.StatusNotFound, errNoImages)
			return
		}
		writeJSON(w, http.StatusOK, imgs.Schedule())
	}
}

func setSchedule(imgs Images) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if imgs == nil {
			writeJSON(w, http.StatusNotFound, errNoImages)
			return
		}
		var s images.Schedule
		if !readJSONUpTo(w, r, &s, 1<<10) {
			return
		}
		switch err := imgs.SetSchedule(s); {
		case err == nil:
			writeJSON(w, http.StatusOK, s)
		case errors.Is(err, images.ErrSchedule):
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		default:
			slog.Error("keep the updates' schedule", "error", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "it could not be kept"})
		}
	}
}
