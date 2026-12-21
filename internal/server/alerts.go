package server

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strings"

	"github.com/zabriskije/sysdeck/internal/alerts"
	"github.com/zabriskije/sysdeck/internal/systemd"
)

// Alerts keeps the channels alerts go to and what alerts: alerts.Alerts.
type Alerts interface {
	Channels() []alerts.View
	Add(c alerts.Channel) (alerts.View, error)
	Update(c alerts.Channel) (alerts.View, error)
	Remove(id string) error
	// Test sends a test message to draft when given, else to the channel with that ID.
	Test(ctx context.Context, id string, draft *alerts.Channel) error
	Events() alerts.Events
	SetEvents(e alerts.Events) error
	// Muted lists the containers' services whose alerts are off, never nil; WatchMuted hands it
	// over at once and then on each change, until ctx ends.
	Muted() []string
	WatchMuted(ctx context.Context) <-chan []string
	SetMuted(units []string, muted bool) error
}

// withAlerts answers 404 without alerts, else as h does.
func withAlerts(al Alerts, h func(Alerts) http.HandlerFunc) http.HandlerFunc {
	if al == nil {
		return func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "no alerts here"})
		}
	}
	return h(al)
}

// alertsState is the alerts' page: the channels, what alerts, the services a channel can be, and
// whether the machine reads a temperature, with its sensor's limit when it says one.
type alertsState struct {
	Channels  []alerts.View    `json:"channels"`
	Events    alerts.Events    `json:"events"`
	Services  []alerts.Service `json:"services"`
	Temp      bool             `json:"temp"`
	TempLimit *float64         `json:"tempLimit,omitempty"`
}

func getAlerts(stats Stats) func(Alerts) http.HandlerFunc {
	return func(al Alerts) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			channels := al.Channels()
			if channels == nil {
				channels = []alerts.View{}
			}
			state := alertsState{Channels: channels, Events: al.Events(), Services: alerts.Services}
			if stats != nil {
				ctx, cancel := context.WithCancel(r.Context())
				// The latest reading is there at once, when there is one.
				select {
				case latest := <-stats.Watch(ctx):
					state.Temp, state.TempLimit = latest.System.Temp != nil, latest.System.TempLimit
				default:
				}
				cancel()
			}
			writeJSON(w, http.StatusOK, state)
		}
	}
}

// channelError answers what keeping or testing a channel did wrong: a field to correct, the
// channel gone, or a send that failed.
func channelError(w http.ResponseWriter, err error, sent bool) {
	if fe, ok := errors.AsType[*alerts.FieldError](err); ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fe.Msg, "field": fe.Field})
		return
	}
	if errors.Is(err, alerts.ErrNoChannel) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "the channel is not there anymore"})
		return
	}
	if sent {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	slog.Error("keep the alerts' channels", "error", err)
	writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "it could not be kept"})
}

func addChannel(al Alerts) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var c alerts.Channel
		if !readJSONUpTo(w, r, &c, 16<<10) {
			return
		}
		v, err := al.Add(c)
		if err != nil {
			channelError(w, err, false)
			return
		}
		writeJSON(w, http.StatusCreated, v)
	}
}

func updateChannel(al Alerts) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var c alerts.Channel
		if !readJSONUpTo(w, r, &c, 16<<10) {
			return
		}
		c.ID = r.PathValue("id")
		v, err := al.Update(c)
		if err != nil {
			channelError(w, err, false)
			return
		}
		writeJSON(w, http.StatusOK, v)
	}
}

func removeChannel(al Alerts) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := al.Remove(r.PathValue("id")); err != nil {
			channelError(w, err, false)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// testChannel sends a test message: to the fields given, a channel's before they are kept, or
// without them to the channel with that ID.
func testChannel(al Alerts) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			ID      string            `json:"id"`
			Service string            `json:"service"`
			Fields  map[string]string `json:"fields"`
		}
		if !readJSONUpTo(w, r, &body, 16<<10) {
			return
		}
		var draft *alerts.Channel
		if body.Service != "" {
			draft = &alerts.Channel{ID: body.ID, Service: body.Service, Fields: body.Fields}
		}
		if err := al.Test(r.Context(), body.ID, draft); err != nil {
			channelError(w, err, true)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "sent"})
	}
}

func setAlertEvents(al Alerts) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var e alerts.Events
		if !readJSONUpTo(w, r, &e, 4<<10) {
			return
		}
		switch err := al.SetEvents(e); {
		case err == nil:
			writeJSON(w, http.StatusOK, e)
		case errors.Is(err, alerts.ErrEvents):
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		default:
			slog.Error("keep the alerts' events", "error", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "it could not be kept"})
		}
	}
}

// setMuted turns the alerts of containers' services off, or back on: only the services of
// containers, so a group's are named one by one.
func setMuted(units systemd.Manager) func(Alerts) http.HandlerFunc {
	return func(al Alerts) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Units []string `json:"units"`
				Muted bool     `json:"muted"`
			}
			if !readJSONUpTo(w, r, &body, 16<<10) {
				return
			}
			all, err := units.Units(r.Context())
			if err != nil {
				slog.Error("list the units", "error", err)
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "the containers could not be listed"})
				return
			}
			for _, name := range body.Units {
				if strings.HasSuffix(name, ".target") || !slices.ContainsFunc(all, func(u systemd.Unit) bool { return u.Name == name }) {
					writeJSON(w, http.StatusNotFound, map[string]string{"error": "no container " + name})
					return
				}
			}
			if err := al.SetMuted(body.Units, body.Muted); err != nil {
				slog.Error("keep the alerts' muted containers", "error", err)
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "it could not be kept"})
				return
			}
			writeJSON(w, http.StatusOK, al.Muted())
		}
	}
}
