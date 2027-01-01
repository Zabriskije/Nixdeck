package server

import (
	"compress/gzip"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/zabriskije/nixdeck/internal/metrics"
	"github.com/zabriskije/nixdeck/internal/systemd"
)

var builtUI = fstest.MapFS{
	"index.html":                 {Data: []byte("<!doctype html><head></head>app")},
	"_app/immutable/entry/a1.js": {Data: []byte("js")},
	"favicon.svg":                {Data: []byte("<svg/>")},
}

func get(t *testing.T, h http.Handler, target string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	return rec
}

func TestHealth(t *testing.T) {
	rec := get(t, New(builtUI, &fakeUnits{}, nil, nil, nil, nil, nil, Nix{}, nil, nil, nil), "/api/health")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"ok"`) {
		t.Fatalf("got %d %q", rec.Code, rec.Body.String())
	}
}

func TestUnknownAPIPathIsJSONNotTheApp(t *testing.T) {
	rec := get(t, New(builtUI, &fakeUnits{}, nil, nil, nil, nil, nil, Nix{}, nil, nil, nil), "/api/nope")
	if rec.Code != http.StatusNotFound || rec.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("got %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}
}

func TestFrontEnd(t *testing.T) {
	h := New(builtUI, &fakeUnits{}, nil, nil, nil, nil, nil, Nix{}, nil, nil, nil)
	cases := []struct {
		target, body, cache string
	}{
		{"/", "app", "no-store"},
		{"/index.html", "app", "no-store"},
		{"/services/nginx", "app", "no-store"}, // the front end's router takes it
		{"/favicon.svg", "<svg/>", "no-cache"},
		{"/_app/immutable/entry/a1.js", "js", "public, max-age=31536000, immutable"},
	}
	for _, c := range cases {
		rec := get(t, h, c.target)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), c.body) {
			t.Errorf("%s: got %d %q", c.target, rec.Code, rec.Body.String())
		}
		if got := rec.Header().Get("Cache-Control"); got != c.cache {
			t.Errorf("%s: Cache-Control %q, want %q", c.target, got, c.cache)
		}
	}
}

// pageData is what the page carries for the front end.
func pageData(t *testing.T, rec *httptest.ResponseRecorder) map[string]json.RawMessage {
	t.Helper()
	_, rest, ok := strings.Cut(rec.Body.String(), `<script type="application/json" id="initial">`)
	body, _, closed := strings.Cut(rest, "</script></head>")
	if !ok || !closed {
		t.Fatalf("no data in the page: %q", rec.Body.String())
	}
	var data map[string]json.RawMessage
	if err := json.Unmarshal([]byte(body), &data); err != nil {
		t.Fatal(err)
	}
	return data
}

func TestPageCarriesTheFirstData(t *testing.T) {
	readings := make(chan metrics.Reading, 1)
	readings <- metrics.Reading{}
	stats := &fakeStats{info: metrics.Info{Hostname: "box"}, history: []metrics.Point{{}}, readings: readings}
	units := &fakeUnits{units: []systemd.Unit{{Name: "docker-</script>.service"}}}
	h := New(builtUI, units, stats, nil, newGate(t), nil, nil, Nix{}, nil, nil, nil)

	out := pageData(t, get(t, h, "/"))
	if string(out["session"]) != `{"auth":"declared","setup":false,"signedIn":false}` {
		t.Errorf("signed out, session %s", out["session"])
	}
	for _, key := range []string{"units", "system", "history", "stats"} {
		if out[key] != nil {
			t.Errorf("signed out, the page carries %s", key)
		}
	}

	rec := request(h, http.MethodGet, "/containers/x", "", signIn(t, h, "test"))
	if strings.Count(rec.Body.String(), "</script>") != 1 {
		t.Fatalf("a name closed the script: %q", rec.Body.String())
	}
	in := pageData(t, rec)
	if !strings.Contains(string(in["session"]), `"signedIn":true`) {
		t.Errorf("signed in, session %s", in["session"])
	}
	for _, key := range []string{"units", "system", "history", "stats"} {
		if in[key] == nil {
			t.Errorf("signed in, the page lacks %s", key)
		}
	}
}

func TestPageIsCompressed(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	rec := httptest.NewRecorder()
	New(builtUI, &fakeUnits{}, nil, nil, nil, nil, nil, Nix{}, nil, nil, nil).ServeHTTP(rec, req)
	gz, err := gzip.NewReader(rec.Body)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(gz)
	if err != nil || !strings.Contains(string(body), `id="initial"`) {
		t.Fatalf("got %q, %v", body, err)
	}
}

func TestFrontEndNotBuilt(t *testing.T) {
	rec := get(t, New(fstest.MapFS{".gitkeep": {}}, &fakeUnits{}, nil, nil, nil, nil, nil, Nix{}, nil, nil, nil), "/")
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("got %d", rec.Code)
	}
}
