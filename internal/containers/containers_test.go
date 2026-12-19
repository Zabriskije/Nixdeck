package containers

import (
	"context"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

// serve answers the Docker API on a socket, as an engine would: each path with its body, any other
// with 404.
func serve(t *testing.T, bodies map[string]string) string {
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
		body, ok := bodies[r.URL.Path]
		if !ok {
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
	path := serve(t, map[string]string{"/containers/json": `[
		{"Id":"aaa","Names":["/caddy"],"HostConfig":{"NetworkMode":"bridge"}},
		{"Id":"bbb","Names":["/plex"],"HostConfig":{"NetworkMode":"host"}}
	]`})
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

func TestEngineSaysEachContainersHealth(t *testing.T) {
	path := serve(t, map[string]string{
		"/containers/json": `[
			{"Id":"ok","Names":["/caddy"]},
			{"Id":"bad","Names":["/vaultwarden"]},
			{"Id":"new","Names":["/ntfy"]},
			{"Id":"none","Names":["/glance"]},
			{"Id":"podman","Names":["/grafana"]},
			{"Id":"gone","Names":["/immich"]}
		]`,
		"/containers/ok/json": `{"State":{"Health":{"Status":"healthy","Log":[{"ExitCode":0,"Output":"ok"}]}}}`,
		"/containers/bad/json": `{"State":{"Health":{"Status":"unhealthy","Log":[
			{"ExitCode":1,"Output":"old"},
			{"ExitCode":7,"Output":"  % Total\n\ncurl: (7) Failed to connect\n\n"}
		]}}}`,
		"/containers/new/json":    `{"State":{"Health":{"Status":"starting","Log":[]}}}`,
		"/containers/none/json":   `{"State":{"Status":"running"}}`,
		"/containers/podman/json": `{"State":{"Health":{"Status":"","Log":null}}}`,
	})
	list, err := NewEngine("docker", path).List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]*Health{
		"caddy":       {Status: "healthy"},
		"vaultwarden": {Status: "unhealthy", Output: "curl: (7) Failed to connect"},
		"ntfy":        {Status: "starting"},
		"glance":      nil,
		"grafana":     nil,
		"immich":      nil,
	}
	if len(list) != len(want) {
		t.Fatalf("got %d containers, want %d", len(list), len(want))
	}
	for _, c := range list {
		w := want[c.Name]
		if (c.Health == nil) != (w == nil) || c.Health != nil && *c.Health != *w {
			t.Errorf("%s: got %+v, want %+v", c.Name, c.Health, w)
		}
	}
}

func TestEnginesKeepWhatAnswers(t *testing.T) {
	path := serve(t, map[string]string{"/containers/json": `[{"Id":"ccc","Names":["/web"],"HostConfig":{}}]`})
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

func TestProblemsSayWhyAnEngineDidNotAnswer(t *testing.T) {
	dir, err := os.MkdirTemp("", "sd")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	// A socket nothing listens on any more: the engine is stopped.
	stopped := filepath.Join(dir, "stopped")
	l, err := net.Listen("unix", stopped)
	if err != nil {
		t.Fatal(err)
	}
	l.(*net.UnixListener).SetUnlinkOnClose(false)
	_ = l.Close()
	// One Sysdeck may not open.
	denied := serve(t, map[string]string{"/containers/json": `[]`})
	if err := os.Chmod(denied, 0); err != nil {
		t.Fatal(err)
	}
	failed := serve(t, map[string]string{"/containers/json": `not json`})

	_, err = Engines{
		NewEngine("docker", stopped),
		NewEngine("podman", denied),
		NewEngine("docker", failed),
		NewEngine("podman", filepath.Join(dir, "missing")),
	}.List(context.Background())
	got := Problems(err)
	want := []string{"docker stopped", "podman denied", "docker failed"}
	if len(got) != len(want) {
		t.Fatalf("got %+v, want %v", got, want)
	}
	for i, p := range got {
		if p.Engine+" "+p.Why != want[i] {
			t.Errorf("got %s %s, want %s", p.Engine, p.Why, want[i])
		}
		if (p.Error != "") != (p.Why == "failed") {
			t.Errorf("%s: error %q", want[i], p.Error)
		}
	}
	if Problems(nil) != nil {
		t.Error("no error, yet problems")
	}
}
