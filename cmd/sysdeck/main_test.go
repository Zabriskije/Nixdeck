package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/zabriskije/sysdeck/internal/containers"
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
