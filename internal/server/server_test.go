package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

var builtUI = fstest.MapFS{
	"index.html":                 {Data: []byte("<!doctype html>app")},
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
	rec := get(t, New(builtUI, &fakeUnits{}, nil, nil, nil, nil, Nix{}), "/api/health")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"ok"`) {
		t.Fatalf("got %d %q", rec.Code, rec.Body.String())
	}
}

func TestUnknownAPIPathIsJSONNotTheApp(t *testing.T) {
	rec := get(t, New(builtUI, &fakeUnits{}, nil, nil, nil, nil, Nix{}), "/api/nope")
	if rec.Code != http.StatusNotFound || rec.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("got %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}
}

func TestFrontEnd(t *testing.T) {
	h := New(builtUI, &fakeUnits{}, nil, nil, nil, nil, Nix{})
	cases := []struct {
		target, body, cache string
	}{
		{"/", "app", "no-cache"},
		{"/services/nginx", "app", "no-cache"}, // the front end's router takes it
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

func TestFrontEndNotBuilt(t *testing.T) {
	rec := get(t, New(fstest.MapFS{".gitkeep": {}}, &fakeUnits{}, nil, nil, nil, nil, Nix{}), "/")
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("got %d", rec.Code)
	}
}
