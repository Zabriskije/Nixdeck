package settings

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestLinkChecked(t *testing.T) {
	for in, want := range map[string]string{
		"jellyfin.example.com":       "https://jellyfin.example.com",
		"192.168.1.5:8096/web":       "https://192.168.1.5:8096/web",
		" http://nas.local/a?b=c#d ": "http://nas.local/a?b=c#d",
		"HTTPS://example.com":        "HTTPS://example.com",
	} {
		if l, err := (Link{URL: in}).checked(); err != nil || l.URL != want {
			t.Errorf("%q: %q, %v; want %q", in, l.URL, err, want)
		}
	}
	for _, in := range []string{
		"", "javascript:alert(1)", "javascript://example.com/%0aalert(1)", "data:text/html,x", "ssh://nas", "/web", "//", "https://",
		"not an address", "https://user:pass@example.com", "https://example.com/" + strings.Repeat("a", maxURL),
	} {
		_, err := (Link{URL: in}).checked()
		if le, ok := errors.AsType[*LinkError](err); !ok || le.Field != "url" {
			t.Errorf("%.40q: %v, want the url refused", in, err)
		}
	}
	_, err := (Link{URL: "example.com", Text: strings.Repeat("è", MaxLinkText+1)}).checked()
	if le, ok := errors.AsType[*LinkError](err); !ok || le.Field != "text" {
		t.Errorf("a long text: %v", err)
	}
	if _, err := (Link{URL: "example.com", Text: strings.Repeat("è", MaxLinkText)}).checked(); err != nil {
		t.Errorf("a text as long as it may be: %v", err)
	}
}

func TestContainersFromTheFile(t *testing.T) {
	s := open(t, "containers:\n  showPorts: false\n  links:\n    jellyfin: {url: watch.example.com, text: Watch}\n    gone: {url: \"http://gone\"}\n    docker-twin.service: {url: \"http://one\"}\n    twin: {url: \"http://both\"}\n")
	want := Containers{NewTab: true, Links: map[string]Link{
		"docker-jellyfin.service": {URL: "https://watch.example.com", Text: "Watch"},
		"docker-twin.service":     {URL: "http://one"},
		"podman-twin.service":     {URL: "http://both"},
	}}
	if got := s.Containers(); s.State().Problem != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, %+v", got, s.State().Problem)
	}

	const links = "containers:\n  links:\n"
	for _, c := range []struct {
		text string
		line int
		want string
	}{
		{links + "    - jellyfin\n", 3, "`containers.links` must contain"},
		{links + "    jellyfin: example.com\n", 3, "the link of `jellyfin` must contain"},
		{links + "    jellyfin: {}\n", 3, "`url`: enter an address"},
		{links + "    jellyfin:\n      url: \"javascript://x\"\n", 4, "must start with"},
		{links + "    jellyfin:\n      url: x.com\n      icon: tv\n", 5, "unknown setting `icon`"},
		{links + "    jellyfin:\n      url: [x.com]\n", 4, "must be a single value"},
	} {
		p := open(t, c.text).State().Problem
		if p == nil || p.Line != c.line || !strings.Contains(p.Text, c.want) {
			t.Errorf("%q: %+v", c.text, p)
		}
	}
}

func TestSetLink(t *testing.T) {
	s := open(t, "containers:\n  # Mine.\n  newTab: true\n  links: {}\n")
	step := func(unit string, l *Link, want string) {
		t.Helper()
		if err := s.SetLink(unit, l); err != nil {
			t.Fatal(err)
		}
		if text := readFile(t, s.File); text != "containers:\n  # Mine.\n  newTab: true\n  links:"+want {
			t.Errorf("%s %+v:\n%s", unit, l, text)
		}
	}
	step("docker-jellyfin.service", &Link{URL: "a.com"}, "\n    jellyfin:\n      url: https://a.com\n")
	step("docker-jellyfin.service", &Link{URL: "b.com", Text: "Watch"}, "\n    jellyfin:\n      url: https://b.com\n      text: Watch\n")
	step("docker-jellyfin.service", &Link{URL: "b.com"}, "\n    jellyfin:\n      url: https://b.com\n")
	// Two have this name: said whole.
	step("podman-twin.service", &Link{URL: "c.com"}, "\n    jellyfin:\n      url: https://b.com\n    podman-twin.service:\n      url: https://c.com\n")
	step("docker-jellyfin.service", nil, "\n    podman-twin.service:\n      url: https://c.com\n")
	step("docker-caddy.service", nil, "\n    podman-twin.service:\n      url: https://c.com\n")

	// Named alone it is both, and one stays when the other's goes.
	byHand(t, s, "containers:\n  links:\n    twin: {url: \"http://both\"}\n")
	if err := s.SetLink("docker-twin.service", nil); err != nil {
		t.Fatal(err)
	}
	if got := s.Containers().Links; !reflect.DeepEqual(got, map[string]Link{"podman-twin.service": {URL: "http://both"}}) {
		t.Errorf("got %+v", got)
	}

	before := readFile(t, s.File)
	if err := s.SetLink("docker-caddy.service", &Link{URL: "ssh://x"}); err == nil || readFile(t, s.File) != before {
		t.Errorf("a wrong one: %v", err)
	}
}

func TestSetContainersKeepsTheLinks(t *testing.T) {
	s := open(t, "containers:\n  newTab: true\n  links:\n    caddy: {url: \"http://a\"}\n")
	seen := s.WatchContainers(t.Context())
	<-seen
	if err := s.SetContainers(Containers{ShowPorts: true}); err != nil {
		t.Fatal(err)
	}
	want := Containers{ShowPorts: true, Links: map[string]Link{"docker-caddy.service": {URL: "http://a"}}}
	if got := <-seen; !reflect.DeepEqual(got, want) || !reflect.DeepEqual(s.Containers(), want) {
		t.Errorf("got %+v", got)
	}
}

func TestAGroupsLink(t *testing.T) {
	s := open(t, "containers:\n  links:\n    jellyfin: {url: \"http://one\"}\n    paperless: {url: \"http://docs\"}\n")
	check := func(want map[string]Link) {
		t.Helper()
		if got := s.Containers().Links; !reflect.DeepEqual(got, want) {
			t.Errorf("got %+v", got)
		}
	}
	// A name a container has too is the container's.
	one, docs := Link{URL: "http://one"}, Link{URL: "http://docs"}
	check(map[string]Link{"docker-jellyfin.service": one, "docker-compose-paperless-root.target": docs})
	if err := s.SetLink("jellyfin.target", &Link{URL: "http://all"}); err != nil {
		t.Fatal(err)
	}
	if text := readFile(t, s.File); !strings.Contains(text, "jellyfin.target:\n") {
		t.Errorf("a group's named whole:\n%s", text)
	}
	for _, u := range []string{"jellyfin.target", "docker-compose-paperless-root.target"} {
		if err := s.SetLink(u, nil); err != nil {
			t.Fatal(err)
		}
	}
	check(map[string]Link{"docker-jellyfin.service": one})
	if err := s.SetLink("docker-compose-paperless-root.target", &docs); err != nil {
		t.Fatal(err)
	}
	if text := readFile(t, s.File); !strings.Contains(text, "    paperless:\n") {
		t.Errorf("a group's by its name:\n%s", text)
	}
	if err := s.SetLink("gone.target", &docs); !errors.Is(err, ErrGone) {
		t.Errorf("a group that is not there: %v", err)
	}
}
