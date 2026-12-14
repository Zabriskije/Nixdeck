package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/zabriskije/sysdeck/internal/nixos"
)

func send(t *testing.T, h http.Handler, method, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, target, strings.NewReader(body)))
	return rec
}

func TestNixOff(t *testing.T) {
	h := New(builtUI, &fakeUnits{}, nil, nil, nil, nil, Nix{})
	for _, c := range []struct{ method, path string }{
		{"GET", "/api/files"},
		{"GET", "/api/units/docker-caddy.service/file"},
		{"PUT", "/api/units/docker-caddy.service/file"},
		{"POST", "/api/check"},
		{"POST", "/api/rebuild"},
		{"GET", "/api/rebuild"},
	} {
		if rec := send(t, h, c.method, c.path, `{"content":""}`); rec.Code != http.StatusNotFound {
			t.Errorf("%s %s without a folder = %d, want 404", c.method, c.path, rec.Code)
		}
	}
}

func TestFilesAndRebuild(t *testing.T) {
	demo := nixos.NewDemo()
	h := New(builtUI, &fakeUnits{}, nil, nil, nil, nil, Nix{demo, demo, demo})

	if rec := send(t, h, "GET", "/api/files", ""); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"docker-caddy.service":"/home/demo/nixos/containers/caddy.nix"`) {
		t.Errorf("GET /api/files = %d %s", rec.Code, rec.Body.String())
	}
	if rec := send(t, h, "PUT", "/api/units/docker-caddy.service/file", `{"content":"{ }\n"}`); rec.Code != http.StatusNoContent {
		t.Errorf("PUT the file = %d %s", rec.Code, rec.Body.String())
	}
	if rec := send(t, h, "GET", "/api/units/docker-caddy.service/file", ""); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"content":"{ }\n"`) {
		t.Errorf("GET the file after PUT = %d %s", rec.Code, rec.Body.String())
	}
	if rec := send(t, h, "PUT", "/api/units/docker-jellyfin.service/file", `{"content":""}`); rec.Code != http.StatusNotFound {
		t.Errorf("PUT a file outside the folder = %d, want 404", rec.Code)
	}
	if rec := send(t, h, "PUT", "/api/units/docker-caddy.service/file", `{}`); rec.Code != http.StatusBadRequest {
		t.Errorf("PUT without content = %d, want 400", rec.Code)
	}

	if rec := send(t, h, "POST", "/api/check", `{"content":"{ a = 1; }"}`); rec.Code != http.StatusOK || rec.Body.String() != "{\"problem\":null}\n" {
		t.Errorf("POST /api/check, right = %d %q", rec.Code, rec.Body.String())
	}
	if rec := send(t, h, "POST", "/api/check", `{"content":"{ a = 1;"}`); !strings.Contains(rec.Body.String(), `"line":1,"column":9`) {
		t.Errorf("POST /api/check, wrong = %d %s", rec.Code, rec.Body.String())
	}

	if rec := send(t, h, "GET", "/api/rebuild", ""); !strings.Contains(rec.Body.String(), `"state":"idle"`) {
		t.Errorf("GET /api/rebuild before any = %s", rec.Body.String())
	}
	if rec := send(t, h, "POST", "/api/rebuild", ""); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"state":"running"`) {
		t.Fatalf("POST /api/rebuild = %d %s", rec.Code, rec.Body.String())
	}
	if rec := send(t, h, "POST", "/api/rebuild", ""); rec.Code != http.StatusConflict {
		t.Errorf("POST /api/rebuild while one runs = %d, want 409", rec.Code)
	}
	body := send(t, h, "GET", "/api/rebuild", "").Body.String()
	for _, want := range []string{"event: run\ndata: {\"state\":\"running\"", "event: past", "Finished Rebuild", "event: run\ndata: {\"state\":\"succeeded\""} {
		if !strings.Contains(body, want) {
			t.Errorf("the stream has no %q:\n%s", want, body)
		}
	}
}
