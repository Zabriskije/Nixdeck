package main

import (
	"net"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/zabriskije/nixdeck/internal/containers"
)

func TestParseNeeds(t *testing.T) {
	got := parseNeeds("docker-app.service=docker-db.service+docker-redis.service,,docker-x.service=,docker-y.service")
	want := map[string][]string{"docker-app.service": {"docker-db.service", "docker-redis.service"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if got := parseNeeds(""); len(got) != 0 {
		t.Errorf("empty: got %v", got)
	}
}

func TestParseImages(t *testing.T) {
	got := parseImages("docker-caddy.service=caddy:2,,docker-x.service=,docker-app.service=ghcr.io/me/app:1")
	want := map[string]string{"docker-caddy.service": "caddy:2", "docker-app.service": "ghcr.io/me/app:1"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestParseLogins(t *testing.T) {
	file := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(file, []byte("secret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := parseLogins("ghcr.io=me=" + file)
	want := []containers.Login{{Server: "ghcr.io", Username: "me", Password: "secret"}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, %v, want %v", got, err, want)
	}
	for _, bad := range []string{"ghcr.io=me", "ghcr.io=me=" + file + ".missing"} {
		if _, err := parseLogins(bad); err == nil {
			t.Errorf("%q: no error", bad)
		}
	}
	if got, err := parseLogins(""); err != nil || got != nil {
		t.Errorf("empty: got %v, %v", got, err)
	}
}

func TestListenOn(t *testing.T) {
	probe, err := net.Listen("tcp6", "[::1]:0")
	if err != nil {
		t.Skip("no IPv6 here")
	}
	_ = probe.Close()
	for addr, want := range map[string]struct{ v4, v6 bool }{
		"0.0.0.0:0":   {v4: true},
		"127.0.0.1:0": {v4: true},
		":0":          {v4: true, v6: true},
		"[::]:0":      {v4: true, v6: true},
		"[::1]:0":     {v6: true},
	} {
		t.Run(addr, func(t *testing.T) {
			l, err := listenOn(t.Context(), addr)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = l.Close() }()
			_, port, _ := net.SplitHostPort(l.Addr().String())
			for host, want := range map[string]bool{"127.0.0.1": want.v4, "::1": want.v6} {
				c, err := net.Dial("tcp", net.JoinHostPort(host, port))
				if err == nil {
					_ = c.Close()
				}
				if (err == nil) != want {
					t.Errorf("%s answers: %v, want %v", host, err == nil, want)
				}
			}
		})
	}
}

func TestParseRootless(t *testing.T) {
	got, err := parseRootless("podman-app.service=alice=/run/a.sock,")
	want := []containers.Rootless{{Unit: "podman-app.service", User: "alice", Socket: "/run/a.sock"}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, %v, want %v", got, err, want)
	}
	if _, err := parseRootless("podman-app.service=alice"); err == nil {
		t.Error("no error without a socket")
	}
}
