package containers

import (
	"context"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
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
		if !reflect.DeepEqual(list[i], want[i]) {
			t.Errorf("got %+v, want %+v", list[i], want[i])
		}
	}
}

func TestEngineSaysEachContainersPortsNetworksAndStart(t *testing.T) {
	path := serve(t, map[string]string{
		"/containers/json": `[{"Id":"web","Names":["/caddy"]},{"Id":"new","Names":["/ntfy"]}]`,
		"/containers/web/json": `{
			"State":{"StartedAt":"2026-12-20T10:30:00.5Z"},
			"NetworkSettings":{
				"Ports":{
					"443/tcp":[{"HostIp":"0.0.0.0","HostPort":"443"},{"HostIp":"::","HostPort":"443"}],
					"80/tcp":[{"HostIp":"0.0.0.0","HostPort":"8080"}],
					"443/udp":[{"HostIp":"0.0.0.0","HostPort":"443"}],
					"9000/tcp":null
				},
				"Networks":{"proxy":{},"bridge":{}}
			}
		}`,
		"/containers/new/json": `{"State":{"StartedAt":"0001-01-01T00:00:00Z"},"NetworkSettings":{}}`,
	})
	list, err := NewEngine("docker", path).List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("got %+v", list)
	}
	web, fresh := list[0], list[1]
	wantPorts := []Port{{443, "tcp"}, {443, "udp"}, {8080, "tcp"}}
	if !reflect.DeepEqual(web.Ports, wantPorts) {
		t.Errorf("ports: got %+v, want %+v", web.Ports, wantPorts)
	}
	if !reflect.DeepEqual(web.Networks, []string{"bridge", "proxy"}) {
		t.Errorf("networks: got %v", web.Networks)
	}
	if want := time.Date(2026, 12, 20, 10, 30, 0, 5e8, time.UTC); !web.Started.Equal(want) {
		t.Errorf("started: got %v, want %v", web.Started, want)
	}
	if fresh.Ports != nil || len(fresh.Networks) != 0 || !fresh.Started.IsZero() {
		t.Errorf("a container with none: got %+v", fresh)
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

func TestReasonIsTheEnginesOwnWords(t *testing.T) {
	for want, err := range map[string]error{
		"unable to delete: read-only file system": &httpError{status: 500, message: "unable to delete:\n read-only file system", text: "/run/docker.sock: 500"},
		"Podman answered with error 500":          &httpError{status: 500, text: "/run/docker.sock: 500"},
		"Podman did not answer":                   os.ErrDeadlineExceeded,
	} {
		if got := Reason("podman", err); got != want {
			t.Errorf("Reason(%v) = %q, want %q", err, got, want)
		}
	}
}

func TestEngineSaysAndRemovesItsBuildCache(t *testing.T) {
	for name, c := range map[string]struct {
		kind, df string
		want     int64
	}{
		"since API 1.52":  {"docker", `{"BuildCache":[{"Size":7}],"BuildCacheUsage":{"TotalSize":50,"Reclaimable":40}}`, 40},
		"none":            {"docker", `{"BuildCache":[],"BuildCacheUsage":{}}`, 0},
		"before":          {"docker", `{"BuildCache":[{"Size":10},{"Size":20,"InUse":true},{"Size":30,"Shared":true},{"Size":5}]}`, 15},
		"podman has none": {"podman", `not asked`, 0},
	} {
		e := NewEngine(c.kind, serve(t, map[string]string{"/system/df": c.df}))
		if got, err := e.BuildCache(t.Context()); got != c.want || err != nil {
			t.Errorf("%s: %d, %v, want %d", name, got, err, c.want)
		}
	}
	e := NewEngine("docker", serve(t, map[string]string{"/build/prune": `{"CachesDeleted":["a"],"SpaceReclaimed":40}`}))
	if freed, err := e.RemoveBuildCache(t.Context()); freed != 40 || err != nil {
		t.Errorf("freed %d, %v, want 40", freed, err)
	}
}

func TestSystemGivesEachUserAnEngine(t *testing.T) {
	engines := System(
		[]string{"podman-web.service", "podman-app.service", "podman-db.service", "podman-bot.service"},
		[]Rootless{
			{Unit: "podman-app.service", User: "alice", Socket: "/run/a.sock"},
			{Unit: "podman-db.service", User: "alice", Socket: "/run/a.sock"},
			{Unit: "podman-bot.service", User: "bob", Socket: "/run/b.sock"},
		},
	)
	got := map[string][]string{}
	for _, e := range engines {
		got[EngineID(e.Kind, e.User)+" "+e.Socket] = e.Units
	}
	want := map[string][]string{
		"docker /run/docker.sock":        {},
		"podman /run/podman/podman.sock": {"podman-web.service"},
		"podman:alice /run/a.sock":       {"podman-app.service", "podman-db.service"},
		"podman:bob /run/b.sock":         {"podman-bot.service"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestListLeavesOutTheContainersOfOtherEngines(t *testing.T) {
	e := NewEngine("podman", serve(t, map[string]string{
		"/containers/json": `[{"Id":"1","Names":["/app"]},{"Id":"2","Names":["/web"]}]`,
	}))
	e.Units = []string{"podman-app.service"}
	list, err := e.List(t.Context())
	if err != nil || len(list) != 1 || list[0].Name != "app" {
		t.Errorf("got %v, %v, want app alone", list, err)
	}
}

func TestEngineNameSaysWhose(t *testing.T) {
	for id, want := range map[string]string{"docker": "Docker", "podman": "Podman", "podman:alice": "`alice`'s Podman"} {
		if got := EngineName(id); got != want {
			t.Errorf("%s: got %q, want %q", id, got, want)
		}
	}
}
