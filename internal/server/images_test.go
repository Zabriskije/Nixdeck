package server

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/zabriskije/sysdeck/internal/images"
	"github.com/zabriskije/sysdeck/internal/systemd"
)

func post(t *testing.T, h http.Handler, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, target, strings.NewReader(body)))
	return rec
}

func TestImagesAnswerNotFoundWithoutThem(t *testing.T) {
	h := New(builtUI, &fakeUnits{}, nil, nil, nil, nil, Nix{}, nil)
	for _, rec := range []*httptest.ResponseRecorder{
		post(t, h, "/api/updates/check", ""),
		post(t, h, "/api/units/docker-caddy.service/update", ""),
		get(t, h, "/api/images/prunable"),
		post(t, h, "/api/images/prune", `{"ids":[]}`),
	} {
		if rec.Code != http.StatusNotFound {
			t.Errorf("got %d, want 404", rec.Code)
		}
	}
}

func TestImagesUpdateAndPrune(t *testing.T) {
	imgs := images.NewDemo(t.Context(), &fakeUnits{}, time.Millisecond)
	h := New(builtUI, &fakeUnits{}, nil, nil, nil, nil, Nix{}, imgs)

	if rec := post(t, h, "/api/units/docker-nothing.service/update", ""); rec.Code != http.StatusConflict {
		t.Errorf("an update with none to take: %d, want 409", rec.Code)
	}
	if rec := post(t, h, "/api/units/docker-caddy.service/update", ""); rec.Code != http.StatusAccepted {
		t.Errorf("an update: %d, want 202", rec.Code)
	}
	if rec := post(t, h, "/api/updates/check", ""); rec.Code != http.StatusAccepted {
		t.Errorf("a check: %d, want 202", rec.Code)
	}

	rec := get(t, h, "/api/images/prunable")
	var list []images.Prunable
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || len(list) == 0 {
		t.Fatalf("prunable %s, %v", rec.Body, err)
	}
	body, _ := json.Marshal(map[string][]string{"ids": {list[0].ID}})
	rec = post(t, h, "/api/images/prune", string(body))
	var freed struct{ Freed int64 }
	if err := json.Unmarshal(rec.Body.Bytes(), &freed); err != nil || freed.Freed != list[0].Size {
		t.Errorf("pruned %s, want %d freed", rec.Body, list[0].Size)
	}
	// The demo never removes postgres:15: its name comes back.
	for _, p := range list {
		if p.Name == "postgres:15" {
			body, _ := json.Marshal(map[string][]string{"ids": {p.ID}})
			rec := post(t, h, "/api/images/prune", string(body))
			if rec.Code != http.StatusBadGateway || !strings.Contains(rec.Body.String(), "could not remove `postgres:15`") {
				t.Errorf("pruned postgres:15: %d %s, want 502 naming it", rec.Code, rec.Body)
			}
		}
	}
	if rec := post(t, h, "/api/images/prune", "not json"); rec.Code != http.StatusBadRequest {
		t.Errorf("a body not JSON: %d, want 400", rec.Code)
	}
}

func TestEventsSendTheUpdates(t *testing.T) {
	imgs := images.NewDemo(t.Context(), &fakeUnits{}, time.Millisecond)
	srv := httptest.NewServer(New(builtUI, &fakeUnits{units: []systemd.Unit{sshd}, watch: make(chan systemd.Change)}, nil, nil, nil, nil, Nix{}, imgs))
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
	event, data := readEvent(t, stream)
	if event != "updates" || !strings.Contains(data, `"docker-caddy.service":{"status":"available","image":"caddy:2","version":"2.10.2"}`) {
		t.Fatalf("got %s %s, want the updates", event, data)
	}
}
