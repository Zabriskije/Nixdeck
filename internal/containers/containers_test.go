package containers

import (
	"context"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

// serve answers the Docker API's container list on a socket, as an engine would.
func serve(t *testing.T, body string) string {
	t.Helper()
	// Short: a socket path has a length limit that t.TempDir can pass on macOS.
	dir, err := os.MkdirTemp("", "sd")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	path := filepath.Join(dir, "s")
	l, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/containers/json" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(body))
	})}
	go func() { _ = srv.Serve(l) }()
	t.Cleanup(func() { _ = srv.Close() })
	return path
}

func TestEngineTiesContainersToServices(t *testing.T) {
	path := serve(t, `[
		{"Id":"aaa","Names":["/caddy"],"HostConfig":{"NetworkMode":"bridge"}},
		{"Id":"bbb","Names":["/plex"],"HostConfig":{"NetworkMode":"host"}}
	]`)
	list, err := NewEngine("docker", path).List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := []Container{
		{ID: "aaa", Name: "caddy", Unit: "docker-caddy.service"},
		{ID: "bbb", Name: "plex", Unit: "docker-plex.service", HostNetwork: true},
	}
	if len(list) != len(want) {
		t.Fatalf("got %+v, want %+v", list, want)
	}
	for i := range want {
		if list[i] != want[i] {
			t.Errorf("got %+v, want %+v", list[i], want[i])
		}
	}
}

func TestEnginesKeepWhatAnswers(t *testing.T) {
	path := serve(t, `[{"Id":"ccc","Names":["/web"],"HostConfig":{}}]`)
	// A file that is not a socket: the engine is there but does not answer.
	broken := filepath.Join(t.TempDir(), "broken")
	if err := os.WriteFile(broken, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name   string
		socket string
		fails  bool
	}{
		{"not installed", filepath.Join(t.TempDir(), "missing"), false},
		{"not answering", broken, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			list, err := Engines{NewEngine("docker", c.socket), NewEngine("podman", path)}.List(context.Background())
			if (err != nil) != c.fails {
				t.Errorf("error %v, want one: %v", err, c.fails)
			}
			if len(list) != 1 || list[0].Unit != "podman-web.service" {
				t.Errorf("got %+v, want podman-web.service", list)
			}
		})
	}
}
