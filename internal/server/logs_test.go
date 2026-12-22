package server

import (
	"bufio"
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zabriskije/sysdeck/internal/journal"
	"github.com/zabriskije/sysdeck/internal/nixos"
	"github.com/zabriskije/sysdeck/internal/systemd"
)

type fakeLogs struct {
	units  []string
	cursor string
	since  time.Time
	last   int
	past   journal.Page
	lines  chan []journal.Entry
}

func (f *fakeLogs) Follow(_ context.Context, units []string, since time.Time, last int) (journal.Page, <-chan []journal.Entry, error) {
	f.units, f.since, f.last = units, since, last
	return f.past, f.lines, nil
}

func (f *fakeLogs) Before(_ context.Context, units []string, cursor string, since time.Time, n int) (journal.Page, error) {
	f.units, f.cursor, f.since, f.last = units, cursor, since, n
	return f.past, nil
}

func TestLogsRefused(t *testing.T) {
	units := &fakeUnits{units: []systemd.Unit{sshd}}
	for _, c := range []struct {
		name, path string
		logs       journal.Reader
		want       int
	}{
		{"no reader", "/api/units/sshd.service/logs", nil, http.StatusNotFound},
		{"not a container", "/api/units/other.service/logs", &fakeLogs{}, http.StatusNotFound},
		{"bad since", "/api/units/sshd.service/logs?since=forever", &fakeLogs{}, http.StatusBadRequest},
		{"too far", "/api/units/sshd.service/logs?since=200h", &fakeLogs{}, http.StatusBadRequest},
		{"older without a cursor", "/api/units/sshd.service/logs/older", &fakeLogs{}, http.StatusBadRequest},
		{"older, not a container", "/api/units/other.service/logs/older?cursor=x", &fakeLogs{}, http.StatusNotFound},
	} {
		rec := get(t, New(builtUI, units, nil, c.logs, nil, nil, nil, Nix{}, nil, nil, nil), c.path)
		if rec.Code != c.want {
			t.Errorf("%s: got %d, want %d", c.name, rec.Code, c.want)
		}
	}
}

func TestLogsStream(t *testing.T) {
	logs := &fakeLogs{past: journal.Page{Lines: []journal.Entry{}, More: true}, lines: make(chan []journal.Entry, 4)}
	srv := httptest.NewServer(New(builtUI, &fakeUnits{units: []systemd.Unit{sshd}}, nil, logs, nil, nil, nil, Nix{}, nil, nil, nil))
	defer srv.Close()

	client := http.Client{Timeout: 5 * time.Second}
	res, err := client.Get(srv.URL + "/api/units/sshd.service/logs?since=15m")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	read := bufio.NewScanner(res.Body)
	next := func() string {
		for read.Scan() {
			if d, ok := strings.CutPrefix(read.Text(), "data: "); ok {
				return d
			}
		}
		t.Fatal("the stream ended")
		return ""
	}
	if got, want := next(), `{"lines":[],"more":true}`; got != want {
		t.Errorf("past: got %s, want %s", got, want)
	}
	logs.lines <- []journal.Entry{{Time: time.UnixMilli(1797145209072), Message: "one", Cursor: "c1"}}
	if got, want := next(), `[{"t":1797145209072,"msg":"one","c":"c1"}]`; got != want {
		t.Errorf("new: got %s, want %s", got, want)
	}
	if ago := time.Since(logs.since); !slices.Equal(logs.units, []string{"sshd.service"}) || logs.last != logLines || ago < 15*time.Minute || ago > 16*time.Minute {
		t.Errorf("followed %v since %v ago, last %d", logs.units, ago, logs.last)
	}
}

func TestLogsOlder(t *testing.T) {
	logs := &fakeLogs{past: journal.Page{Lines: []journal.Entry{{Time: time.UnixMilli(1), Message: "old", Cursor: "c0"}}}}
	rec := get(t, New(builtUI, &fakeUnits{units: []systemd.Unit{sshd}}, nil, logs, nil, nil, nil, Nix{}, nil, nil, nil), "/api/units/sshd.service/logs/older?cursor=c1&since=6h")
	if want := `{"lines":[{"t":1,"msg":"old","c":"c0"}],"more":false}`; rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != want {
		t.Errorf("got %d %s, want %s", rec.Code, rec.Body, want)
	}
	if ago := time.Since(logs.since); logs.cursor != "c1" || logs.last != logLines || ago < 6*time.Hour || ago > 6*time.Hour+time.Minute {
		t.Errorf("read before %q since %v ago, %d lines", logs.cursor, ago, logs.last)
	}
}

func TestGroupLogs(t *testing.T) {
	logs := &fakeLogs{past: journal.Page{Lines: []journal.Entry{}}}
	h := New(builtUI, &fakeUnits{units: []systemd.Unit{sshd}}, nil, logs, nil, nil, nil, Nix{Folder: nixos.NewDemo()}, nil, nil, nil)
	rec := get(t, h, "/api/units/"+systemd.DemoGroup+"/logs/older?cursor=x")
	want := []string{"docker-gitea.service", "docker-gitea-db.service"}
	if rec.Code != http.StatusOK || !slices.Equal(logs.units, want) {
		t.Fatalf("got %d, read %v; want %v", rec.Code, logs.units, want)
	}
	// Not a group the app manages: homepage is Disabled, so not built.
	if rec := get(t, h, "/api/units/homepage.target/logs/older?cursor=x"); rec.Code != http.StatusNotFound {
		t.Errorf("homepage: got %d, want 404", rec.Code)
	}
}
