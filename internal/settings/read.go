package settings

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.yaml.in/yaml/v4"

	"github.com/zabriskije/sysdeck/internal/alerts"
	"github.com/zabriskije/sysdeck/internal/auth"
	"github.com/zabriskije/sysdeck/internal/images"
)

// Settings are what the file says, with the defaults for what it does not.
type Settings struct {
	Images images.Schedule
	Alerts alerts.Kept
	// SessionTimeout is how long a sign-in lasts unused, one of auth.Timeouts.
	SessionTimeout string
	Containers     Containers
}

// Default are the settings with nothing in the file.
func Default() Settings {
	return Settings{
		Images: images.DefaultSchedule, Alerts: alerts.Kept{Events: alerts.DefaultEvents},
		SessionTimeout: auth.DefaultTimeout,
		Containers:     Containers{ShowPorts: true, NewTab: true, Links: map[string]Link{}},
	}
}

// Problem is why the file is not valid, never quoting a value: one may be a secret.
type Problem struct {
	// Line is where, from 1; 0 when it is the whole file.
	Line int `json:"line,omitempty"`
	// Text says what, names between backticks.
	Text string `json:"text"`
}

// ChannelProblem is why a channel cannot send, for a reason outside the file: its secret's.
type ChannelProblem struct {
	Channel string `json:"channel"`
	Text    string `json:"text"`
}

// timeouts are auth.Timeouts' names, the shortest first.
var timeouts = slices.SortedFunc(maps.Keys(auth.Timeouts), func(a, b string) int {
	return cmp.Compare(auth.Timeouts[a], auth.Timeouts[b])
})

// leaf is a setting with a single value: where it is, and what holds it (*bool, *int, or *string
// for a time or one of a few names). Reading, writing and comparing the settings all go through leaves.
type leaf struct {
	path string
	ptr  any
	// most is an int's highest value; its lowest is 1.
	most int
	// names are those a *string may be; without them it is a time.
	names []string
}

func leaves(s *Settings) []leaf {
	out := []leaf{
		{path: "sessions.timeout", ptr: &s.SessionTimeout, names: timeouts},
		{path: "containers.showPorts", ptr: &s.Containers.ShowPorts},
		{path: "containers.newTab", ptr: &s.Containers.NewTab},
		{path: "images.removeReplaced", ptr: &s.Images.RemoveReplaced},
		{path: "images.removeBuildCache", ptr: &s.Images.RemoveBuildCache},
	}
	daily := func(name string, d *images.Daily) {
		out = append(out, leaf{path: "images." + name + ".on", ptr: &d.On}, leaf{path: "images." + name + ".at", ptr: &d.At})
	}
	daily("update", &s.Images.Update)
	daily("prune", &s.Images.Prune)
	e := &s.Alerts.Events
	event := func(name string, on *bool) { out = append(out, leaf{path: "alerts.events." + name, ptr: on}) }
	event("failed", &e.Failed)
	event("unhealthy", &e.Unhealthy)
	event("updateFound", &e.UpdateFound)
	event("updateFailed", &e.UpdateFailed)
	event("signIn", &e.SignIn)
	threshold := func(name string, t *alerts.Threshold) {
		event(name+".on", &t.On)
		out = append(out, leaf{path: "alerts.events." + name + ".above", ptr: &t.Above, most: alerts.MaxAbove})
	}
	minutes := func(name string, t *alerts.Threshold) {
		out = append(out, leaf{path: "alerts.events." + name + ".minutes", ptr: &t.Minutes, most: alerts.MaxMinutes})
	}
	threshold("cpu", &e.CPU)
	minutes("cpu", &e.CPU)
	threshold("memory", &e.Memory)
	minutes("memory", &e.Memory)
	threshold("temp", &e.Temp)
	minutes("temp", &e.Temp)
	threshold("disk", &e.Disk)
	event("restarts.on", &e.Restarts.On)
	out = append(out,
		leaf{path: "alerts.events.restarts.times", ptr: &e.Restarts.Times, most: alerts.MaxTimes},
		leaf{path: "alerts.events.restarts.minutes", ptr: &e.Restarts.Minutes, most: alerts.MaxMinutes})
	return out
}

// value is what the leaf holds.
func (l leaf) value() any { return reflect.ValueOf(l.ptr).Elem().Interface() }

// read takes the leaf's value from n.
func (l leaf) read(n *yaml.Node) *Problem {
	switch p := l.ptr.(type) {
	case *bool:
		if n.Kind != yaml.ScalarNode || n.ShortTag() != "!!bool" {
			return problem(n, "`%s` must be `true` or `false`", l.path)
		}
		*p = strings.EqualFold(n.Value, "true")
	case *int:
		v, err := strconv.Atoi(n.Value)
		if n.Kind != yaml.ScalarNode || err != nil || v < 1 || v > l.most {
			return problem(n, "`%s` must be a number from 1 to %d", l.path, l.most)
		}
		*p = v
	case *string:
		if l.names != nil {
			if n.Kind != yaml.ScalarNode || !slices.Contains(l.names, n.Value) {
				return problem(n, "`%s` must be one of `%s`", l.path, strings.Join(l.names, "`, `"))
			}
			*p = n.Value
			return nil
		}
		at, err := time.Parse("15:04", n.Value)
		if n.Kind != yaml.ScalarNode || err != nil {
			return problem(n, "`%s` must be a time, like `04:30`", l.path)
		}
		*p = at.Format("15:04")
	}
	return nil
}

func problem(n *yaml.Node, format string, a ...any) *Problem {
	return &Problem{Line: n.Line, Text: fmt.Sprintf(format, a...)}
}

// reader reads the file's nodes into settings.
type reader struct {
	leaves map[string]leaf
	// units are the containers' services, which the file names by container.
	units []string
	// linked are the services and targets a name stands for in the links.
	linked func(name string) []string
	secret func(path string) (string, error)
	own    func(path string) bool

	settings Settings
	channels []ChannelProblem
}

// parse reads the file's text. With a problem the settings are not to be used.
func (r *reader) parse(text []byte) *Problem {
	r.settings, r.channels = Default(), nil
	r.leaves = map[string]leaf{}
	for _, l := range leaves(&r.settings) {
		r.leaves[l.path] = l
	}
	doc, p := document(text)
	if p != nil || doc == nil {
		return p
	}
	return r.group(resolved(doc.Content[0]), "")
}

// Check says what is wrong in a settings' file, nil when nothing is, without reading the secrets it
// names: they may not be there yet.
func Check(text []byte) *Problem {
	r := &reader{
		// It passes for any service's, so the other fields are checked past it.
		secret: func(string) (string, error) { return "0:secret", nil },
		own:    func(string) bool { return false },
	}
	return r.parse(text)
}

// document reads the file's text as YAML; nil when nothing but comments is in it.
func document(text []byte) (*yaml.Node, *Problem) {
	d := yaml.NewDecoder(bytes.NewReader(text))
	var doc, more yaml.Node
	if err := d.Decode(&doc); errors.Is(err, io.EOF) {
		return nil, nil
	} else if err != nil {
		return nil, syntax(err)
	}
	if err := d.Decode(&more); err == nil {
		return nil, problem(&more, "only one YAML document is allowed: remove the `---`")
	} else if !errors.Is(err, io.EOF) {
		return nil, syntax(err)
	}
	if len(doc.Content) == 0 || isNull(doc.Content[0]) {
		return nil, nil
	}
	return &doc, nil
}

var (
	lineOf = regexp.MustCompile(`line (\d+)`)
	quoted = regexp.MustCompile("'[^']*'|\"[^\"]*\"|`[^`]*`")
)

// syntax says where the text is not YAML. The parser's own words may quote it, so they stay out.
func syntax(err error) *Problem {
	p := &Problem{Text: "this is not valid YAML: check the indentation, the `:` and the quotes"}
	if m := lineOf.FindStringSubmatch(quoted.ReplaceAllString(err.Error(), "")); m != nil {
		p.Line, _ = strconv.Atoi(m[1])
	}
	return p
}

// resolved is the node an alias stands for, or n.
func resolved(n *yaml.Node) *yaml.Node {
	for n.Kind == yaml.AliasNode {
		n = n.Alias
	}
	return n
}

func isNull(n *yaml.Node) bool { return n.Kind == yaml.ScalarNode && n.ShortTag() == "!!null" }

// entry is a key of a mapping with its value.
type entry struct {
	key, value *yaml.Node
	name       string
}

// entries lists a mapping's, those with nothing in them left out; what names it in a problem.
func entries(n *yaml.Node, what string) ([]entry, *Problem) {
	if isNull(n) {
		return nil, nil
	}
	if n.Kind != yaml.MappingNode {
		return nil, problem(n, "%s must contain `name: value` lines", what)
	}
	var out []entry
	seen := map[string]bool{}
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := resolved(n.Content[i]), resolved(n.Content[i+1])
		if k.Kind != yaml.ScalarNode {
			return nil, problem(n.Content[i], "%s contains a name that is not text", what)
		}
		if seen[k.Value] {
			return nil, problem(n.Content[i], "%s is set twice", named(k.Value))
		}
		seen[k.Value] = true
		// Where the file says it, not where an anchor does.
		at := *v
		at.Line = n.Content[i+1].Line
		out = append(out, entry{key: n.Content[i], value: &at, name: k.Value})
	}
	return out, nil
}

var plainName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_.]{0,63}$`)

// named is a name the file uses, as a problem says it: left out when it does not look like a
// setting's, as a secret written by mistake would not.
func named(name string) string {
	if !plainName.MatchString(name) {
		return "a setting"
	}
	return "`" + name + "`"
}

func unknown(name string) string {
	if !plainName.MatchString(name) {
		return "a setting that does not exist"
	}
	return "unknown setting `" + name + "`"
}

// group reads a mapping of settings, those under path.
func (r *reader) group(n *yaml.Node, path string) *Problem {
	what := "the file"
	if path != "" {
		what = "`" + path + "`"
	}
	list, p := entries(n, what)
	if p != nil {
		return p
	}
	for _, e := range list {
		full := e.name
		if path != "" {
			full = path + "." + e.name
		}
		l, single := r.leaves[full]
		switch {
		case isNull(e.value) && (single || r.known(full)):
			// Nothing after it: the default.
		case single:
			p = l.read(e.value)
		case full == linksPath:
			p = r.links(e.value)
		case full == "alerts.muted":
			p = r.muted(e.value)
		case full == "alerts.channels":
			p = r.readChannels(e.value)
		case r.known(full):
			p = r.group(e.value, full)
		default:
			p = problem(e.key, "%s", unknown(full))
		}
		if p != nil {
			return p
		}
	}
	return nil
}

// known says whether path is a setting that holds others.
func (r *reader) known(path string) bool {
	if path == "alerts.muted" || path == "alerts.channels" || path == linksPath {
		return true
	}
	for full := range r.leaves {
		if strings.HasPrefix(full, path+".") {
			return true
		}
	}
	return false
}

// container is a service's container, as the file names it.
func container(unit string) string {
	name := strings.TrimSuffix(unit, ".service")
	for _, engine := range []string{"docker-", "podman-"} {
		if rest, ok := strings.CutPrefix(name, engine); ok {
			return rest
		}
	}
	return name
}

// unitsOf are the services a name in the file stands for: none, when there is no such container.
func unitsOf(name string, units []string) []string {
	if slices.Contains(units, name) {
		return []string{name}
	}
	var out []string
	for _, u := range units {
		if container(u) == name {
			out = append(out, u)
		}
	}
	return out
}

func (r *reader) muted(n *yaml.Node) *Problem {
	wrong := problem(n, "`alerts.muted` must be a list of containers, like `[jellyfin, caddy]`")
	if n.Kind != yaml.SequenceNode {
		return wrong
	}
	for _, item := range n.Content {
		if item = resolved(item); item.Kind != yaml.ScalarNode {
			return wrong
		}
		r.settings.Alerts.Muted = append(r.settings.Alerts.Muted, unitsOf(item.Value, r.units)...)
	}
	slices.Sort(r.settings.Alerts.Muted)
	r.settings.Alerts.Muted = slices.Compact(r.settings.Alerts.Muted)
	return nil
}

func (r *reader) readChannels(n *yaml.Node) *Problem {
	list, p := entries(n, "`alerts.channels`")
	if p != nil {
		return p
	}
	seen := map[string]bool{}
	for _, e := range list {
		folded := strings.ToLower(strings.TrimSpace(e.name))
		if folded == "" || folded != strings.ToLower(e.name) {
			return problem(e.key, "a channel's name cannot be empty or start or end with a space")
		}
		if seen[folded] {
			return problem(e.key, "two channels have the same name, `%s`", e.name)
		}
		seen[folded] = true
		c, p := r.channel(e)
		if p != nil {
			return p
		}
		r.settings.Alerts.Channels = append(r.settings.Alerts.Channels, c)
	}
	// By name, as Nix does not keep the order its attributes are written in.
	slices.SortFunc(r.settings.Alerts.Channels, func(a, b alerts.Channel) int {
		return cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return nil
}

// secretKey is a secret field's name in the file, which holds the path of the file it is in.
func secretKey(field string) string { return field + "File" }

func (r *reader) channel(e entry) (alerts.Channel, *Problem) {
	c := alerts.Channel{Name: e.name, Fields: map[string]string{}, Files: map[string]alerts.SecretFile{}}
	what := "channel `" + e.name + "`"
	list, p := entries(e.value, what)
	if p != nil {
		return c, p
	}
	at := map[string]*yaml.Node{}
	for _, f := range list {
		at[f.name] = f.value
	}
	service := at["service"]
	if service == nil || isNull(service) {
		return c, problem(e.key, "%s has no `service`", what)
	}
	s, ok := alerts.ServiceOf(service.Value)
	if service.Kind != yaml.ScalarNode || !ok {
		var ids []string
		for _, s := range alerts.Services {
			ids = append(ids, "`"+s.ID+"`")
		}
		return c, problem(service, "%s: `service` must be one of %s", what, strings.Join(ids, ", "))
	}
	c.Service = s.ID

	known := map[string]alerts.Field{}
	for _, f := range s.Fields {
		if f.Secret {
			known[secretKey(f.Key)] = f
		} else {
			known[f.Key] = f
		}
	}
	for _, e := range list {
		f, ok := known[e.name]
		switch {
		case e.name == "service":
		case !ok && slices.ContainsFunc(s.Fields, func(f alerts.Field) bool { return f.Key == e.name }):
			return c, problem(e.key, "%s: `%s` is a secret: put it in its own file and set `%s` to that file's path", what, e.name, secretKey(e.name))
		case !ok:
			return c, problem(e.key, "%s: %s", what, unknown(e.name))
		case isNull(e.value):
		case e.value.Kind != yaml.ScalarNode:
			return c, problem(e.value, "%s: `%s` must be a single value", what, e.name)
		case f.Secret:
			if !filepath.IsAbs(e.value.Value) {
				return c, problem(e.value, "%s: `%s` must be an absolute path, starting with `/`", what, e.name)
			}
			c.Files[f.Key] = alerts.SecretFile{Path: e.value.Value, Own: r.own(e.value.Value)}
		case strings.TrimSpace(e.value.Value) != "":
			c.Fields[f.Key] = strings.TrimSpace(e.value.Value)
		}
	}
	for _, f := range s.Fields {
		key, there := f.Key, c.Fields[f.Key] != ""
		if f.Secret {
			key, there = secretKey(f.Key), c.Files[f.Key].Path != ""
		}
		if !there && !f.Optional {
			return c, problem(e.key, "%s needs `%s`", what, key)
		}
	}
	return c, r.build(c, s, at)
}

// build checks that the channel's fields make a URL. What is wrong with a secret, which is not in
// the file, is the channel's problem and not the file's.
func (r *reader) build(c alerts.Channel, s alerts.Service, at map[string]*yaml.Node) *Problem {
	wrong := func(format string, a ...any) *Problem {
		r.channels = append(r.channels, ChannelProblem{Channel: c.Name, Text: fmt.Sprintf(format, a...)})
		return nil
	}
	fields, err := c.WithSecrets(r.secret)
	if se, ok := errors.AsType[*alerts.SecretError](err); ok {
		return wrong("%s", se)
	}
	_, err = s.Build(fields)
	fe, ok := errors.AsType[*alerts.FieldError](err)
	switch {
	case !ok:
		return nil
	case fe.Shoutrrr:
		return wrong("its settings or secrets are not valid")
	case c.Files[fe.Field].Path != "":
		return wrong("the content of its `%s` is not valid for %s", secretKey(fe.Field), s.Label)
	}
	return problem(at[fe.Field], "channel `%s`, `%s`: %s", c.Name, fe.Field, strings.TrimSuffix(fe.Msg, "."))
}

// reason is why a file could not be read, without its path.
func reason(err error) string {
	if pe, ok := errors.AsType[*fs.PathError](err); ok {
		return pe.Err.Error()
	}
	return err.Error()
}
