package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/zabriskije/sysdeck/internal/alerts"
)

type failingSender struct{ err error }

func (f failingSender) Send(context.Context, string, alerts.Message) error { return f.err }

func TestAlerts(t *testing.T) {
	al, err := alerts.New("", []alerts.Declared{{Name: "Nix", URL: "ntfy://ntfy.sh/n"}}, failingSender{errors.New("refused")})
	if err != nil {
		t.Fatal(err)
	}
	h := New(builtUI, &fakeUnits{}, nil, nil, nil, nil, Nix{}, nil, al)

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
	h := New(builtUI, &fakeUnits{}, nil, nil, nil, nil, Nix{}, nil, nil)
	if rec := get(t, h, "/api/alerts"); rec.Code != http.StatusNotFound {
		t.Errorf("GET /api/alerts = %d", rec.Code)
	}
}
