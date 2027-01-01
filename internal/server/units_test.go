package server

import (
	"bufio"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/zabriskije/nixdeck/internal/metrics"
	"github.com/zabriskije/nixdeck/internal/systemd"
)

// fakeUnits answers with units, or with err when set; changes sent on watch reach the stream.
// Act records what it was asked and answers actErr.
type fakeUnits struct {
	units  []systemd.Unit
	err    error
	watch  chan systemd.Change
	acted  []string
	actErr error
}

func (f *fakeUnits) Act(_ context.Context, name string, a systemd.Action) error {
	f.acted = append(f.acted, string(a)+" "+name)
	return f.actErr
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
	rec := get(t, New(builtUI, &fakeUnits{units: []systemd.Unit{sshd}}, nil, nil, nil, nil, nil, Nix{}, nil, nil, nil), "/api/units")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"name":"sshd.service"`) {
		t.Fatalf("got %d %q", rec.Code, rec.Body.String())
	}
}

func TestListUnitsWhenSystemdFails(t *testing.T) {
	rec := get(t, New(builtUI, &fakeUnits{err: errors.New("no bus")}, nil, nil, nil, nil, nil, Nix{}, nil, nil, nil), "/api/units")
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
	srv := httptest.NewServer(New(builtUI, fake, nil, nil, nil, nil, nil, Nix{}, nil, nil, nil))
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
	rec := get(t, New(builtUI, &fakeUnits{err: errors.New("no bus")}, nil, nil, nil, nil, nil, Nix{}, nil, nil, nil), "/api/events")
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("got %d", rec.Code)
	}
}

// fakeStats answers with info and history, and hands over readings.
type fakeStats struct {
	info     metrics.Info
	history  []metrics.Point
	readings chan metrics.Reading
}

func (f *fakeStats) Info(context.Context) (metrics.Info, error)   { return f.info, nil }
func (f *fakeStats) History() []metrics.Point                     { return f.history }
func (f *fakeStats) Watch(context.Context) <-chan metrics.Reading { return f.readings }
func (f *fakeStats) Live(context.Context) <-chan metrics.Reading  { return f.readings }

func TestSystem(t *testing.T) {
	rec := get(t, New(builtUI, &fakeUnits{}, &fakeStats{info: metrics.Info{Hostname: "box"}}, nil, nil, nil, nil, Nix{}, nil, nil, nil), "/api/system")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"hostname":"box"`) {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
}

func TestSystemNotMeasured(t *testing.T) {
	rec := get(t, New(builtUI, &fakeUnits{}, nil, nil, nil, nil, nil, Nix{}, nil, nil, nil), "/api/system")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("got %d", rec.Code)
	}
}

func TestEventsSendTheNumbers(t *testing.T) {
	stats := &fakeStats{
		history:  []metrics.Point{{System: metrics.Usage{CPU: 7}}},
		readings: make(chan metrics.Reading, 2),
	}
	for range 2 {
		stats.readings <- metrics.Reading{Sample: metrics.Sample{Units: map[string]metrics.Usage{"sshd.service": {CPU: 1.5}}}}
	}
	srv := httptest.NewServer(New(builtUI, &fakeUnits{units: []systemd.Unit{sshd}, watch: make(chan systemd.Change)}, stats, nil, nil, nil, nil, Nix{}, nil, nil, nil))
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

	for _, want := range []string{"snapshot", "history", "stats", "stats"} {
		event, data := readEvent(t, stream)
		if event != want {
			t.Fatalf("got %s, want %s", event, want)
		}
		if event == "history" && !strings.Contains(data, `"cpu":7`) {
			t.Fatalf("history %s", data)
		}
		if event == "stats" && !strings.Contains(data, `"sshd.service":{"cpu":1.5`) {
			t.Fatalf("stats %s", data)
		}
	}
}

func TestEventsHistoryAfter(t *testing.T) {
	start := time.UnixMilli(1_000_000)
	var points []metrics.Point
	for i := range 4 {
		points = append(points, metrics.Point{Time: start.Add(time.Duration(i) * 5 * time.Second), System: metrics.Usage{CPU: float64(i)}})
	}
	for _, c := range []struct {
		after string
		want  int
	}{
		{"", 4},
		{"nope", 4},
		{"0", 4},
		{"1005000", 2}, // the second point: the page has it
		{"1007000", 2},
		{"1015000", 0},
	} {
		if got := pointsAfter(points, c.after); len(got) != c.want || (c.want > 0 && !got[0].Time.Equal(points[4-c.want].Time)) {
			t.Errorf("after %q: got %d points, want the last %d", c.after, len(got), c.want)
		}
	}
}

func TestAct(t *testing.T) {
	for _, c := range []struct {
		name   string
		path   string
		err    error
		status int
		acted  bool
	}{
		{"queued", "/api/units/sshd.service/restart", nil, http.StatusAccepted, true},
		{"denied", "/api/units/sshd.service/stop", fmt.Errorf("stop: %w", systemd.ErrDenied), http.StatusForbidden, true},
		{"no unit", "/api/units/nope.service/start", fmt.Errorf("start: %w", systemd.ErrNoUnit), http.StatusNotFound, true},
		{"systemd fails", "/api/units/sshd.service/start", errors.New("boom"), http.StatusBadGateway, true},
		{"unknown action", "/api/units/sshd.service/mask", nil, http.StatusNotFound, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			units := &fakeUnits{actErr: c.err}
			rec := httptest.NewRecorder()
			New(fstest.MapFS{}, units, nil, nil, nil, nil, nil, Nix{}, nil, nil, nil).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, c.path, nil))
			if rec.Code != c.status || rec.Header().Get("Content-Type") != "application/json" {
				t.Fatalf("got %d %q: %s", rec.Code, rec.Header().Get("Content-Type"), rec.Body)
			}
			if (len(units.acted) == 1) != c.acted {
				t.Fatalf("acted: %v", units.acted)
			}
		})
	}
}

func TestActOnlyByPost(t *testing.T) {
	units := &fakeUnits{}
	rec := httptest.NewRecorder()
	New(fstest.MapFS{}, units, nil, nil, nil, nil, nil, Nix{}, nil, nil, nil).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/units/sshd.service/stop", nil))
	if len(units.acted) != 0 || rec.Code == http.StatusAccepted {
		t.Fatalf("got %d, acted %v", rec.Code, units.acted)
	}
}

func TestEventsCompressed(t *testing.T) {
	stats := &fakeStats{history: []metrics.Point{{System: metrics.Usage{CPU: 7}}}, readings: make(chan metrics.Reading)}
	srv := httptest.NewServer(New(builtUI, &fakeUnits{units: []systemd.Unit{sshd}, watch: make(chan systemd.Change)}, stats, nil, nil, nil, nil, Nix{}, nil, nil, nil))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/api/events", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.Header.Get("Content-Encoding") != "gzip" {
		t.Fatalf("Content-Encoding %q", res.Header.Get("Content-Encoding"))
	}
	gz, err := gzip.NewReader(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	stream := bufio.NewReader(gz)
	for _, want := range []string{"snapshot", "history"} {
		if event, _ := readEvent(t, stream); event != want {
			t.Fatalf("got %s, want %s", event, want)
		}
	}
}
