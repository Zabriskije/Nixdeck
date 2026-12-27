package settings

import (
	"context"
	"errors"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v4"
)

// Containers are what shows after the containers' names.
type Containers struct {
	// ShowPorts shows their ports; NewTab opens a port or a link in a new tab.
	ShowPorts bool `json:"showPorts"`
	NewTab    bool `json:"newTab"`
	// Links are by service, a group's by its target. Never nil.
	Links map[string]Link `json:"links"`
}

// Link is a container's or a group's address as the user reaches it, such as through a proxy.
type Link struct {
	URL string `json:"url"`
	// Text is what it shows as; empty: an icon.
	Text string `json:"text,omitempty"`
}

// MaxLinkText is the longest a link's text may be, in characters: it shows beside a name.
const MaxLinkText = 24

const maxURL = 2048

// LinkError is what is wrong with a link's field, url or text.
type LinkError struct{ Field, Msg string }

func (e *LinkError) Error() string { return e.Msg }

// checked is the link as it is kept: an address with no scheme gets https. Any other scheme but http
// is refused, as javascript: would run in the app's page.
func (l Link) checked() (Link, error) {
	l.URL, l.Text = strings.TrimSpace(l.URL), strings.TrimSpace(l.Text)
	if utf8.RuneCountInString(l.Text) > MaxLinkText {
		return l, &LinkError{"text", "use 24 characters at most"}
	}
	if l.URL == "" {
		return l, &LinkError{"url", "enter an address, like `https://example.com`"}
	}
	if !strings.Contains(l.URL, "://") {
		l.URL = "https://" + l.URL
	}
	u, err := url.Parse(l.URL)
	switch {
	case err == nil && u.Scheme != "http" && u.Scheme != "https":
		return l, &LinkError{"url", "the address must start with `http://` or `https://`"}
	case err != nil || u.Hostname() == "" || len(l.URL) > maxURL:
		return l, &LinkError{"url", "this is not a valid address: write it like `https://example.com`"}
	case u.User != nil:
		return l, &LinkError{"url", "remove the user and the password from the address"}
	}
	return l, nil
}

const linksPath = "containers.links"

// links reads the containers' links. One named by its whole service wins over one named by a
// container's name that two services share.
func (r *reader) links(n *yaml.Node) *Problem {
	list, p := entries(n, "`"+linksPath+"`")
	if p != nil {
		return p
	}
	shared, exact := map[string]Link{}, map[string]Link{}
	for _, e := range list {
		what := "the link of `" + e.name + "`"
		fields, p := entries(e.value, what)
		if p != nil {
			return p
		}
		var l Link
		at := map[string]*yaml.Node{}
		for _, f := range fields {
			var to *string
			switch f.name {
			case "url":
				to = &l.URL
			case "text":
				to = &l.Text
			default:
				return problem(f.key, "%s: %s", what, unknown(f.name))
			}
			if isNull(f.value) {
				continue
			}
			if f.value.Kind != yaml.ScalarNode {
				return problem(f.value, "%s: `%s` must be a single value", what, f.name)
			}
			*to, at[f.name] = f.value.Value, f.value
		}
		l, err := l.checked()
		if le, ok := errors.AsType[*LinkError](err); ok {
			node := at[le.Field]
			if node == nil {
				node = e.key
			}
			return problem(node, "%s, `%s`: %s", what, le.Field, le.Msg)
		}
		for _, u := range r.linked(e.name) {
			if u == e.name {
				exact[u] = l
			} else {
				shared[u] = l
			}
		}
	}
	maps.Copy(shared, exact)
	r.settings.Containers.Links = shared
	return nil
}

// composeGroup is a target named as compose2nix names one: docker-compose-<project>-root.
var composeGroup = regexp.MustCompile(`^(?:docker|podman)-compose-(.+)-root$`)

// linkName is the name the file has a link by, a container's or a group's.
func linkName(unit string) string {
	target, ok := strings.CutSuffix(unit, ".target")
	if !ok {
		return container(unit)
	}
	if m := composeGroup.FindStringSubmatch(target); m != nil {
		return m[1]
	}
	return target
}

// linked are the containers' services a name in the links stands for or, when no container has it,
// the groups' targets.
func (s *Store) linked(name string) []string {
	if out := unitsOf(name, s.Units); len(out) > 0 {
		return out
	}
	var out []string
	for _, g := range s.Groups {
		if g == name {
			return []string{g}
		}
		if linkName(g) == name {
			out = append(out, g)
		}
	}
	return out
}

// setLink writes unit's link in its place in the file, or with nil removes it.
func setLink(root *yaml.Node, unit string, linked func(string) []string, l *Link) {
	m := mapping(root, strings.Split(linksPath, "."))
	// The names the file has it by: its own, and one it shares with another service.
	own, shared := "", ""
	for i := 0; i+1 < len(m.Content); i += 2 {
		name := resolved(m.Content[i]).Value
		switch theirs := linked(name); {
		case !slices.Contains(theirs, unit):
		case len(theirs) > 1:
			shared = name
		case own == "" || name == unit:
			own = name
		}
	}
	if l != nil {
		if own == "" {
			own = unit
			if name := linkName(unit); slices.Equal(linked(name), []string{unit}) {
				own = name
			}
		}
		link := mapping(m, []string{own})
		put(link, "url", scalar(l.URL))
		if l.Text != "" {
			put(link, "text", scalar(l.Text))
		} else {
			remove(link, "text")
		}
		return
	}
	for _, name := range []string{linkName(unit), unit} {
		if name != shared && slices.Contains(linked(name), unit) {
			remove(m, name)
		}
	}
	if shared == "" {
		return
	}
	// The other services with this name keep theirs.
	link := resolved(m.Content[index(m, shared)+1])
	for _, u := range linked(shared) {
		if u != unit && index(m, u) < 0 {
			put(m, u, copied(link))
		}
	}
	remove(m, shared)
}

// Containers is what shows after the containers' names.
func (s *Store) Containers() Containers {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.now.Containers
}

// WatchContainers hands over Containers at once and then on each change, until ctx ends.
func (s *Store) WatchContainers(ctx context.Context) <-chan Containers {
	return s.watchedContainers.Watch(ctx)
}

// SetContainers keeps what shows, and how it opens; the links stay as they are.
func (s *Store) SetContainers(c Containers) error {
	return s.change(func(now *Settings) {
		c.Links = now.Containers.Links
		now.Containers = c
	})
}

// ErrGone is that a link's container or group is not there.
var ErrGone = errors.New("no longer exists")

// SetLink keeps the link of a container, by its service, or of a group, by its target, or with nil
// removes it. A field that is wrong is a LinkError.
func (s *Store) SetLink(unit string, l *Link) error {
	if !slices.Contains(s.Units, unit) && !slices.Contains(s.Groups, unit) {
		return ErrGone
	}
	if l != nil {
		kept, err := l.checked()
		if err != nil {
			return err
		}
		l = &kept
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.edit(func(root *yaml.Node) { setLink(root, unit, s.linked, l) })
}
