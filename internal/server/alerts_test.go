package server

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/zabriskije/sysdeck/internal/alerts"
	"github.com/zabriskije/sysdeck/internal/systemd"
)

type failingSender struct{ err error }

func (f failingSender) Send(context.Context, string, alerts.Message) error { return f.err }

func TestAlerts(t *testing.T) {
	st := openSettings(t, "", "caddy.service", "web.service", sshd.Name)
	al := alerts.New(st, []alerts.Declared{{Name: "Nix", URL: "ntfy://ntfy.sh/n"}}, failingSender{errors.New("refused")})
	h := New(builtUI, &fakeUnits{}, nil, nil, nil, nil, nil, Nix{}, nil, al, st)

	rec := post(t, h, "/api/alerts/channels", `{"name":"Phone","service":"telegram","fields":{"token":"123:abc"}}`)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), `"field":"chats"`) {
		t.Errorf("a field missing: %d %s", rec.Code, rec.Body.String())
	}
	rec = post(t, h, "/api/alerts/channels", `{"name":"Phone","service":"telegram","fields":{"token":"123:abc","chats":"42"}}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("add: %d %s", rec.Code, rec.Body.String())
	}
	var v alerts.View
	_ = json.Unmarshal(rec.Body.Bytes(), &v)

	rec = get(t, h, "/api/alerts")
	var state alertsState
	_ = json.Unmarshal(rec.Body.Bytes(), &state)
	if len(state.Channels) != 2 || len(state.Services) == 0 || !state.Events.Failed || strings.Contains(rec.Body.String(), "123:abc") {
		t.Errorf("GET /api/alerts = %s", rec.Body.String())
	}

	rec = post(t, h, "/api/alerts/test", `{"id":"`+v.ID+`"}`)
	if rec.Code != http.StatusBadGateway || !strings.Contains(rec.Body.String(), "refused") {
		t.Errorf("test: %d %s", rec.Code, rec.Body.String())
	}

	rec = send(t, h, http.MethodPut, "/api/alerts/events", `{"failed":true,"cpu":{"above":0,"minutes":5},"memory":{"above":90,"minutes":5},"disk":{"above":90}}`)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("events out of range: %d %s", rec.Code, rec.Body.String())
	}

	if rec := send(t, h, http.MethodDelete, "/api/alerts/channels/nix:Nix", ""); rec.Code != http.StatusNotFound {
		t.Errorf("delete a declared one: %d", rec.Code)
	}
	if rec := send(t, h, http.MethodDelete, "/api/alerts/channels/"+v.ID, ""); rec.Code != http.StatusNoContent {
		t.Errorf("delete: %d", rec.Code)
	}
}

func TestAlertsAnswerNotFoundWithoutThem(t *testing.T) {
	h := New(builtUI, &fakeUnits{}, nil, nil, nil, nil, nil, Nix{}, nil, nil, nil)
	if rec := get(t, h, "/api/alerts"); rec.Code != http.StatusNotFound {
		t.Errorf("GET /api/alerts = %d", rec.Code)
	}
}

func TestMutedContainers(t *testing.T) {
	st := openSettings(t, "", "caddy.service", "web.service", sshd.Name)
	al := alerts.New(st, nil, failingSender{})
	units := &fakeUnits{units: []systemd.Unit{{Name: "caddy.service"}, {Name: "web.service"}, {Name: "app.target"}}}
	h := New(builtUI, units, nil, nil, nil, nil, nil, Nix{}, nil, al, st)

	rec := send(t, h, http.MethodPut, "/api/alerts/muted", `{"units":["web.service","caddy.service"],"muted":true}`)
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `["caddy.service","web.service"]` {
		t.Errorf("mute: %d %s", rec.Code, rec.Body.String())
	}
	rec = send(t, h, http.MethodPut, "/api/alerts/muted", `{"units":["web.service"],"muted":false}`)
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `["caddy.service"]` {
		t.Errorf("unmute: %d %s", rec.Code, rec.Body.String())
	}
	for _, name := range []string{"app.target", "gone.service"} {
		if rec := send(t, h, http.MethodPut, "/api/alerts/muted", `{"units":["`+name+`"],"muted":true}`); rec.Code != http.StatusNotFound {
			t.Errorf("mute %s: %d", name, rec.Code)
		}
	}
}

func TestEventsSendTheMuted(t *testing.T) {
	st := openSettings(t, "", "caddy.service", "web.service", sshd.Name)
	al := alerts.New(st, nil, failingSender{})
	units := &fakeUnits{units: []systemd.Unit{sshd}, watch: make(chan systemd.Change)}
	h := New(builtUI, units, nil, nil, nil, nil, nil, Nix{}, nil, al, st)
	srv := httptest.NewServer(h)
	defer srv.Close()

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/api/events", nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	stream := bufio.NewReader(res.Body)
	if event, _ := readEvent(t, stream); event != "snapshot" {
		t.Fatalf("got %s, want snapshot", event)
	}
	// The first of each come in no order.
	first := map[string]string{}
	for range 2 {
		event, data := readEvent(t, stream)
		first[event] = data
	}
	if first["muted"] != "[]" || first["settings"] != `{"version":0}` {
		t.Fatalf("got %v, want none muted and the settings' state", first)
	}
	if rec := send(t, h, http.MethodPut, "/api/alerts/muted", `{"units":["`+sshd.Name+`"],"muted":true}`); rec.Code != http.StatusOK {
		t.Fatalf("mute: %d %s", rec.Code, rec.Body.String())
	}
	if event, data := readEvent(t, stream); event != "muted" || data != `["`+sshd.Name+`"]` {
		t.Fatalf("got %s %s, want the muted", event, data)
	}
}

func TestEventsSendAFailedAlert(t *testing.T) {
	al := alerts.New(openSettings(t, ""), []alerts.Declared{{Name: "Nix", URL: "ntfy://ntfy.sh/n"}}, failingSender{errors.New("refused")})
	units := &fakeUnits{units: []systemd.Unit{sshd}, watch: make(chan systemd.Change)}
	srv := httptest.NewServer(New(builtUI, units, nil, nil, nil, nil, nil, Nix{}, nil, al, nil))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/api/events", nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	stream := bufio.NewReader(res.Body)
	for _, want := range []string{"snapshot", "muted"} {
		if event, _ := readEvent(t, stream); event != want {
			t.Fatalf("got %s, want %s", event, want)
		}
	}
	// A test's failure is its asker's; an alert's goes to every page.
	_ = al.Test(ctx, "nix:Nix", nil)
	al.Send(ctx, alerts.Message{Text: "x failed."})
	if event, data := readEvent(t, stream); event != "alertFailed" || data != `{"id":"nix:Nix","name":"Nix","error":"refused"}` {
		t.Fatalf("got %s %s, want the failed alert", event, data)
	}
}
