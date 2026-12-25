package server

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zabriskije/sysdeck/internal/images"
	"github.com/zabriskije/sysdeck/internal/settings"
	"github.com/zabriskije/sysdeck/internal/systemd"
)

func post(t *testing.T, h http.Handler, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, target, strings.NewReader(body)))
	return rec
}

func TestImagesAnswerNotFoundWithoutThem(t *testing.T) {
	h := New(builtUI, &fakeUnits{}, nil, nil, nil, nil, nil, Nix{}, nil, nil, nil)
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

// demoImages is the demo's images, on a schedule kept in st.
func demoImages(t *testing.T, st *settings.Store) *images.Auto {
	t.Helper()
	return images.NewAuto(t.Context(), images.NewDemo(t.Context(), &fakeUnits{}, time.Millisecond), st)
}

// openSettings opens the settings in dir (empty: in memory).
func openSettings(t *testing.T, dir string, units ...string) *settings.Store {
	t.Helper()
	o := settings.Options{Units: units}
	if dir != "" {
		o.File, o.Secrets = filepath.Join(dir, settings.FileName), filepath.Join(dir, "secrets")
	}
	return settings.Open(t.Context(), o)
}

func TestUpdatesSchedule(t *testing.T) {
	dir := t.TempDir()
	h := New(builtUI, &fakeUnits{}, nil, nil, nil, nil, nil, Nix{}, demoImages(t, openSettings(t, dir)), nil, nil)

	if rec := get(t, h, "/api/updates/schedule"); rec.Body.String() != `{"removeReplaced":true,"removeBuildCache":false,"update":{"on":false,"at":"05:00"},"prune":{"on":false,"at":"05:30"}}`+"\n" {
		t.Errorf("at first: %s", rec.Body)
	}
	if rec := request(h, http.MethodPut, "/api/updates/schedule", `{"removeReplaced":true,"update":{"on":true,"at":"24:00"},"prune":{"on":false,"at":"05:00"}}`); rec.Code != http.StatusBadRequest {
		t.Errorf("24:00: %d, want 400", rec.Code)
	}
	if rec := request(h, http.MethodPut, "/api/updates/schedule", `{"removeReplaced":false,"removeBuildCache":true,"update":{"on":true,"at":"03:30"},"prune":{"on":true,"at":"06:00"}}`); rec.Code != http.StatusOK {
		t.Errorf("a schedule: %d %s", rec.Code, rec.Body)
	}
	// Kept: the app started again reads it.
	h = New(builtUI, &fakeUnits{}, nil, nil, nil, nil, nil, Nix{}, demoImages(t, openSettings(t, dir)), nil, nil)
	if rec := get(t, h, "/api/updates/schedule"); rec.Body.String() != `{"removeReplaced":false,"removeBuildCache":true,"update":{"on":true,"at":"03:30"},"prune":{"on":true,"at":"06:00"}}`+"\n" {
		t.Errorf("kept: %s", rec.Body)
	}

	// With the file not valid, nothing changes, and the answer says why.
	if err := os.WriteFile(filepath.Join(dir, settings.FileName), []byte("images:\n  onn: true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	rec := request(h, http.MethodPut, "/api/updates/schedule", `{"removeReplaced":true,"update":{"on":true,"at":"03:30"},"prune":{"on":true,"at":"06:00"}}`)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "Fix line 2 of `settings.yaml` first") {
		t.Errorf("not valid: %d %s, want 409 with the line", rec.Code, rec.Body)
	}
}

func TestImagesUpdateAndPrune(t *testing.T) {
	h := New(builtUI, &fakeUnits{}, nil, nil, nil, nil, nil, Nix{}, demoImages(t, openSettings(t, "")), nil, nil)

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
			if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "Could not remove `postgres:15`: read-only file system") {
				t.Errorf("pruned postgres:15: %d %s, want 409 naming it", rec.Code, rec.Body)
			}
		}
	}
	if rec := post(t, h, "/api/images/prune", "not json"); rec.Code != http.StatusBadRequest {
		t.Errorf("a body not JSON: %d, want 400", rec.Code)
	}
}

// noneToPrune is images all in use.
type noneToPrune struct{ Images }

func (noneToPrune) Prunable(context.Context) ([]images.Prunable, error) { return nil, nil }

func TestAnEmptyListIsNeverNull(t *testing.T) {
	h := New(builtUI, &fakeUnits{}, nil, nil, nil, nil, nil, Nix{}, noneToPrune{}, nil, nil)
	if got := strings.TrimSpace(get(t, h, "/api/images/prunable").Body.String()); got != "[]" {
		t.Errorf("no images to prune: %s, want []", got)
	}

	rec := httptest.NewRecorder()
	send, done := sender(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	send("history", map[string]any{"list": []string(nil), "none": nil, "html": "<b>"})
	done()
	if want := `data: {"html":"\u003cb\u003e","list":[],"none":null}`; !strings.Contains(rec.Body.String(), want) {
		t.Errorf("sent %q, want %s", rec.Body, want)
	}
}

func TestEventsSendTheUpdates(t *testing.T) {
	imgs := demoImages(t, openSettings(t, ""))
	srv := httptest.NewServer(New(builtUI, &fakeUnits{units: []systemd.Unit{sshd}, watch: make(chan systemd.Change)}, nil, nil, nil, nil, nil, Nix{}, imgs, nil, nil))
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
