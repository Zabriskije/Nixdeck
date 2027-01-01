package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/zabriskije/nixdeck/internal/compose"
	"github.com/zabriskije/nixdeck/internal/nixos"
	"github.com/zabriskije/nixdeck/internal/systemd"
)

func send(t *testing.T, h http.Handler, method, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, target, strings.NewReader(body)))
	return rec
}

func TestNixOff(t *testing.T) {
	h := New(builtUI, &fakeUnits{}, nil, nil, nil, nil, nil, Nix{}, nil, nil, nil)
	for _, c := range []struct{ method, path string }{
		{"GET", "/api/files"},
		{"GET", "/api/folder"},
		{"GET", "/api/folder/caddy.nix"},
		{"POST", "/api/check"},
		{"POST", "/api/convert"},
		{"POST", "/api/rebuild"},
		{"GET", "/api/rebuild"},
	} {
		if rec := send(t, h, c.method, c.path, `{"content":""}`); rec.Code != http.StatusNotFound {
			t.Errorf("%s %s without a folder = %d, want 404", c.method, c.path, rec.Code)
		}
	}
}

func TestConvert(t *testing.T) {
	demo := nixos.NewDemo()
	h := New(builtUI, &fakeUnits{}, nil, nil, nil, nil, nil, Nix{
		Files: demo, Folder: demo, Check: demo, Rebuild: demo,
		Compose: compose.Options{DataDir: "/srv", Backend: "docker"},
	}, nil, nil, nil)
	rec := send(t, h, "POST", "/api/convert", `{"content":"services:\n  web:\n    image: nginx\n    volumes: [./html:/usr/share/nginx/html]\n","name":"site.nix"}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `containers.site = {`) || !strings.Contains(rec.Body.String(), `/srv/site/html:/usr/share/nginx/html`) {
		t.Errorf("POST /api/convert = %d %s", rec.Code, rec.Body.String())
	}
	rec = send(t, h, "POST", "/api/convert", `{"content":"services:\n  web:\n    build: .\n","name":"site.nix"}`)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "`build`") {
		t.Errorf("POST /api/convert, refused = %d %s", rec.Code, rec.Body.String())
	}
	if rec := send(t, h, "POST", "/api/convert", `{}`); rec.Code != http.StatusBadRequest {
		t.Errorf("POST /api/convert without text = %d, want 400", rec.Code)
	}
}

func TestFilesAndRebuild(t *testing.T) {
	demo := nixos.NewDemo()
	h := New(builtUI, &fakeUnits{}, nil, nil, nil, nil, nil, Nix{Files: demo, Folder: demo, Check: demo, Rebuild: demo}, nil, nil, nil)

	if rec := send(t, h, "GET", "/api/files", ""); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"docker-caddy.service":"/home/demo/nixos/containers/caddy.nix"`) {
		t.Errorf("GET /api/files = %d %s", rec.Code, rec.Body.String())
	}
	if rec := send(t, h, "GET", "/api/folder/caddy.nix", ""); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `virtualisation.oci-containers.containers.caddy`) {
		t.Errorf("GET a file = %d %s", rec.Code, rec.Body.String())
	}
	if rec := send(t, h, "GET", "/api/folder/jellyfin.nix", ""); rec.Code != http.StatusNotFound {
		t.Errorf("GET a file not in the folder = %d, want 404", rec.Code)
	}

	if rec := send(t, h, "POST", "/api/check", `{"content":"{ a = 1; }"}`); rec.Code != http.StatusOK || rec.Body.String() != "{\"problem\":null}\n" {
		t.Errorf("POST /api/check, right = %d %q", rec.Code, rec.Body.String())
	}
	if rec := send(t, h, "POST", "/api/check", `{"content":"{ a = 1;"}`); !strings.Contains(rec.Body.String(), `"line":1,"column":9`) {
		t.Errorf("POST /api/check, wrong = %d %s", rec.Code, rec.Body.String())
	}

	if rec := send(t, h, "GET", "/api/folder", ""); !strings.Contains(rec.Body.String(), `"rebuild":{"state":"idle","started":0}`) {
		t.Errorf("GET /api/folder before any rebuild = %s", rec.Body.String())
	}
	if rec := send(t, h, "GET", "/api/rebuild", ""); !strings.Contains(rec.Body.String(), `"state":"idle"`) {
		t.Errorf("GET /api/rebuild before any = %s", rec.Body.String())
	}
	changes := `{"files": {"caddy.nix": "{ }\n"}, "states": {"caddy.nix": "manual"}}`
	if rec := send(t, h, "POST", "/api/rebuild", changes); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"state":"running"`) {
		t.Fatalf("POST /api/rebuild = %d %s", rec.Code, rec.Body.String())
	}
	if rec := send(t, h, "GET", "/api/folder/caddy.nix", ""); !strings.Contains(rec.Body.String(), `"content":"{ }\n"`) {
		t.Errorf("the file after the rebuild's changes = %s", rec.Body.String())
	}
	if rec := send(t, h, "GET", "/api/folder", ""); !strings.Contains(rec.Body.String(), `"name":"caddy.nix","path":"/home/demo/nixos/containers/caddy.nix","state":"manual"`) {
		t.Errorf("GET /api/folder after the rebuild's changes = %s", rec.Body.String())
	}
	// Nothing is written while one runs.
	if rec := send(t, h, "POST", "/api/rebuild", `{"files": {"caddy.nix": "changed"}}`); rec.Code != http.StatusConflict {
		t.Errorf("POST /api/rebuild while one runs = %d, want 409", rec.Code)
	}
	if rec := send(t, h, "GET", "/api/folder/caddy.nix", ""); strings.Contains(rec.Body.String(), "changed") {
		t.Errorf("the file was written while a rebuild ran: %s", rec.Body.String())
	}
	body := send(t, h, "GET", "/api/rebuild", "").Body.String()
	for _, want := range []string{"event: run\ndata: {\"state\":\"running\"", "event: past", "Finished Rebuild", "event: run\ndata: {\"state\":\"succeeded\""} {
		if !strings.Contains(body, want) {
			t.Errorf("the stream has no %q:\n%s", want, body)
		}
	}
}

// fakeFolder answers Apply with err.
type fakeFolder struct {
	nixos.Folder
	err error
}

func (f fakeFolder) Apply(context.Context, nixos.Changes) error { return f.err }

func TestRebuildRefuses(t *testing.T) {
	demo := nixos.NewDemo()
	for _, c := range []struct {
		err  error
		body string
		code int
		want string
	}{
		{nil, `{"states": 1}`, http.StatusBadRequest, "by file name"},
		{nixos.ErrUnknownState, `{}`, http.StatusBadRequest, "autostart, manual or disabled"},
		{&nixos.NotInFolderError{File: "x.nix"}, `{}`, http.StatusNotFound, `"file":"x.nix"`},
		{&nixos.UnmanagedError{File: "x.nix", Reason: nixos.UnmanagedNoGroup}, `{}`, http.StatusConflict, `"unmanaged":"noGroup"`},
		{&nixos.DependentsError{File: "x.nix", Names: []string{"app"}}, `{}`, http.StatusConflict, `"dependents":["app"]`},
	} {
		h := New(builtUI, &fakeUnits{}, nil, nil, nil, nil, nil, Nix{Files: demo, Folder: fakeFolder{err: c.err}, Check: demo, Rebuild: demo}, nil, nil, nil)
		rec := send(t, h, "POST", "/api/rebuild", c.body)
		if rec.Code != c.code || !strings.Contains(rec.Body.String(), c.want) {
			t.Errorf("Apply fails with %v: %d %s, want %d with %s", c.err, rec.Code, rec.Body.String(), c.code, c.want)
		}
	}
	if last, _ := demo.Last(t.Context()); last.State != systemd.Idle {
		t.Errorf("a refused rebuild started one: %s", last.State)
	}
}
