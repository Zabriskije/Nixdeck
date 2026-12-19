package images

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"

	"github.com/zabriskije/sysdeck/internal/containers"
)

func TestParseRef(t *testing.T) {
	for _, c := range []struct {
		in   string
		want Ref
	}{
		{"caddy", Ref{Registry: "docker.io", Repo: "library/caddy", Tag: "latest"}},
		{"caddy:2.8", Ref{Registry: "docker.io", Repo: "library/caddy", Tag: "2.8"}},
		{"docker.io/library/caddy:2", Ref{Registry: "docker.io", Repo: "library/caddy", Tag: "2"}},
		{"index.docker.io/owner/app", Ref{Registry: "docker.io", Repo: "owner/app", Tag: "latest"}},
		{"owner/app:edge", Ref{Registry: "docker.io", Repo: "owner/app", Tag: "edge"}},
		{"ghcr.io/owner/app:1.2", Ref{Registry: "ghcr.io", Repo: "owner/app", Tag: "1.2"}},
		{"lscr.io/linuxserver/plex", Ref{Registry: "lscr.io", Repo: "linuxserver/plex", Tag: "latest"}},
		{"localhost:5000/app", Ref{Registry: "localhost:5000", Repo: "app", Tag: "latest"}},
		{"app@sha256:abc", Ref{Registry: "docker.io", Repo: "library/app", Tag: "latest", Pinned: true}},
		{"ghcr.io/o/a:1@sha256:abc", Ref{Registry: "ghcr.io", Repo: "o/a", Tag: "1", Pinned: true}},
	} {
		if got := ParseRef(c.in); got != c.want {
			t.Errorf("ParseRef(%q) = %+v, want %+v", c.in, got, c.want)
		}
	}
}

func TestSameRepo(t *testing.T) {
	r := ParseRef("caddy:2")
	// Docker writes Docker Hub's names short, Podman whole: both are caddy's.
	for _, d := range []string{"caddy@sha256:a", "docker.io/library/caddy@sha256:a"} {
		if !r.sameRepo(d) {
			t.Errorf("%s is not caddy's", d)
		}
	}
	if r.sameRepo("ghcr.io/x/caddy@sha256:a") {
		t.Error("another registry's caddy counts as Docker Hub's")
	}
}

func TestParseChallenge(t *testing.T) {
	scheme, p := parseChallenge(`Bearer realm="https://auth.example/token",service="reg",scope="repository:a/b:pull,push"`)
	if scheme != "Bearer" || p["realm"] != "https://auth.example/token" || p["service"] != "reg" || p["scope"] != "repository:a/b:pull,push" {
		t.Errorf("got %s %v", scheme, p)
	}
}

// registry serves a manifest whose digest is sha256:new, behind a token when token is not empty
// (and, with user, a login), with the digest in a HEAD's headers only when headed.
func registry(t *testing.T, token, user string, headed bool) (*httptest.Server, *Distribution) {
	t.Helper()
	var srv *httptest.Server
	srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			if u, p, _ := r.BasicAuth(); user != "" && (u != user || p != "secret") {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			if r.URL.Query().Get("scope") != "repository:owner/app:pull" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			_, _ = w.Write([]byte(`{"token":"` + token + `"}`))
		case "/v2/owner/app/manifests/1":
			if token != "" && r.Header.Get("Authorization") != "Bearer "+token {
				w.Header().Set("WWW-Authenticate", `Bearer realm="`+srv.URL+`/token",service="test",scope="repository:owner/app:pull"`)
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			if !strings.Contains(r.Header.Get("Accept"), "application/vnd.oci.image.index.v1+json") {
				w.WriteHeader(http.StatusNotAcceptable)
				return
			}
			if headed {
				w.Header().Set("Docker-Content-Digest", "sha256:new")
			}
			if r.Method == http.MethodGet {
				_, _ = w.Write([]byte("manifest"))
			}
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, &Distribution{Client: srv.Client()}
}

func refOn(srv *httptest.Server) Ref {
	return ParseRef(strings.TrimPrefix(srv.URL, "https://") + "/owner/app:1")
}

func TestDistributionDigest(t *testing.T) {
	ctx := context.Background()
	t.Run("public", func(t *testing.T) {
		srv, d := registry(t, "", "", true)
		if got, err := d.Digest(ctx, refOn(srv), nil); err != nil || got != "sha256:new" {
			t.Errorf("got %q, %v", got, err)
		}
	})
	t.Run("behind an anonymous token", func(t *testing.T) {
		srv, d := registry(t, "anon", "", true)
		if got, err := d.Digest(ctx, refOn(srv), nil); err != nil || got != "sha256:new" {
			t.Errorf("got %q, %v", got, err)
		}
	})
	t.Run("private, with its login", func(t *testing.T) {
		srv, d := registry(t, "mine", "me", true)
		login := &containers.Login{Username: "me", Password: "secret"}
		if got, err := d.Digest(ctx, refOn(srv), login); err != nil || got != "sha256:new" {
			t.Errorf("got %q, %v", got, err)
		}
		if _, err := d.Digest(ctx, refOn(srv), &containers.Login{Username: "me", Password: "wrong"}); err == nil {
			t.Error("a wrong login got a digest")
		}
	})
	t.Run("no digest in the headers", func(t *testing.T) {
		srv, d := registry(t, "", "", false)
		want := fmt.Sprintf("sha256:%x", sha256.Sum256([]byte("manifest")))
		if got, err := d.Digest(ctx, refOn(srv), nil); err != nil || got != want {
			t.Errorf("got %q, %v, want the manifest's hash", got, err)
		}
	})
	t.Run("unknown tag", func(t *testing.T) {
		srv, d := registry(t, "", "", true)
		ref := refOn(srv)
		ref.Tag = "nope"
		if _, err := d.Digest(ctx, ref, nil); err == nil {
			t.Error("an unknown tag got a digest")
		}
	})
}

func TestDistributionVersion(t *testing.T) {
	ctx := context.Background()
	// A list of platforms, behind a token: an attestation first, then this machine's image,
	// whose config says its version.
	var srv *httptest.Server
	srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/token" {
			_, _ = w.Write([]byte(`{"token":"anon"}`))
			return
		}
		if r.Header.Get("Authorization") != "Bearer anon" {
			w.Header().Set("WWW-Authenticate", `Bearer realm="`+srv.URL+`/token"`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/v2/owner/app/manifests/1":
			_, _ = fmt.Fprintf(w, `{"manifests":[
				{"digest":"sha256:att","platform":{"os":"unknown","architecture":"unknown"}},
				{"digest":"sha256:other","platform":{"os":"linux","architecture":"s390x"}},
				{"digest":"sha256:mine","platform":{"os":"linux","architecture":%q}}]}`, runtime.GOARCH)
		case "/v2/owner/app/manifests/sha256:mine":
			_, _ = w.Write([]byte(`{"config":{"digest":"sha256:cfg"}}`))
		case "/v2/owner/app/blobs/sha256:cfg":
			_, _ = w.Write([]byte(`{"config":{"Labels":{"org.opencontainers.image.version":"2.14.1"}}}`))
		case "/v2/owner/app/manifests/2":
			_, _ = w.Write([]byte(`{"config":{"digest":"sha256:bare"}}`))
		case "/v2/owner/app/blobs/sha256:bare":
			_, _ = w.Write([]byte(`{"config":{}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	d := &Distribution{Client: srv.Client()}
	ref := refOn(srv)
	if got, err := d.Version(ctx, ref, nil); err != nil || got != "2.14.1" {
		t.Errorf("got %q, %v, want 2.14.1", got, err)
	}
	ref.Tag = "2"
	if got, err := d.Version(ctx, ref, nil); err != nil || got != "" {
		t.Errorf("an image that says no version: got %q, %v", got, err)
	}
	ref.Tag = "nope"
	var status *StatusError
	if _, err := d.Version(ctx, ref, nil); !errors.As(err, &status) || status.Code != http.StatusNotFound {
		t.Errorf("an unknown tag: %v, want a 404", err)
	}
}
