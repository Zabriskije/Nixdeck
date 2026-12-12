package server

import (
	"bufio"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/zabriskije/sysdeck/internal/systemd"
)

// fakeUnits answers with units, or with err when set; changes sent on watch reach the stream.
type fakeUnits struct {
	units []systemd.Unit
	err   error
	watch chan systemd.Change
}

func (f *fakeUnits) Units(context.Context) ([]systemd.Unit, error) {
	return f.units, f.err
}

func (f *fakeUnits) Watch(context.Context) (<-chan systemd.Change, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.watch, nil
}

var sshd = systemd.Unit{Name: "sshd.service", LoadState: "loaded", ActiveState: "active", SubState: "running"}

func TestListUnits(t *testing.T) {
	rec := get(t, New(builtUI, &fakeUnits{units: []systemd.Unit{sshd}}), "/api/units")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"name":"sshd.service"`) {
		t.Fatalf("got %d %q", rec.Code, rec.Body.String())
	}
}

func TestListUnitsWhenSystemdFails(t *testing.T) {
	rec := get(t, New(builtUI, &fakeUnits{err: errors.New("no bus")}), "/api/units")
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("got %d", rec.Code)
	}
}

// readEvent reads one event's name and data from a stream, skipping keep-alive comments.
func readEvent(t *testing.T, r *bufio.Reader) (string, string) {
	t.Helper()
	var event, data string
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			t.Fatalf("stream ended: %v", err)
		}
		line = strings.TrimSuffix(line, "\n")
		switch {
		case line == "" && event != "":
			return event, data
		case strings.HasPrefix(line, "event: "):
			event = strings.TrimPrefix(line, "event: ")
		case strings.HasPrefix(line, "data: "):
			data = strings.TrimPrefix(line, "data: ")
		}
	}
}

func TestEvents(t *testing.T) {
	fake := &fakeUnits{units: []systemd.Unit{sshd}, watch: make(chan systemd.Change)}
	srv := httptest.NewServer(New(builtUI, fake))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/api/events", nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	if ct := res.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("Content-Type %q", ct)
	}
	stream := bufio.NewReader(res.Body)

	steps := []struct {
		change      *systemd.Change
		event, data string
	}{
		{nil, "snapshot", `[{"name":"sshd.service",`},
		{&systemd.Change{Unit: systemd.Unit{Name: "sshd.service", ActiveState: "failed"}}, "unit", `"active":"failed"`},
		{&systemd.Change{Unit: systemd.Unit{Name: "sshd.service"}, Removed: true}, "removed", `{"name":"sshd.service"}`},
		{&systemd.Change{Reset: true}, "snapshot", `[{"name":"sshd.service",`},
	}
	for _, s := range steps {
		if s.change != nil {
			fake.watch <- *s.change
		}
		event, data := readEvent(t, stream)
		if event != s.event || !strings.Contains(data, s.data) {
			t.Fatalf("got %s %s, want %s with %s", event, data, s.event, s.data)
		}
	}
}

func TestEventsWhenSystemdFails(t *testing.T) {
	rec := get(t, New(builtUI, &fakeUnits{err: errors.New("no bus")}), "/api/events")
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("got %d", rec.Code)
	}
}
