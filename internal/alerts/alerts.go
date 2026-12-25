// Package alerts tells the user, through the channels they chose (Shoutrrr's services), what
// happens to the containers and the machine while no one looks.
package alerts

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/nicholas-fedor/shoutrrr"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"

	"github.com/zabriskije/sysdeck/internal/watch"
)

// Channel is where alerts go, as the user wrote it, in the app or in the settings' file.
type Channel struct {
	// ID follows the name: a channel renamed is another.
	ID      string `json:"id"`
	Name    string `json:"name"`
	Service string `json:"service"`
	// Fields are a kept channel's but the secret ones; what a form sends holds those typed too.
	Fields map[string]string `json:"fields"`
	// Files say where each secret field is. Never from the API, nor to it.
	Files map[string]SecretFile `json:"-"`
}

// SecretFile is the file a secret is in: Own when the app wrote it, else the app only reads it.
type SecretFile struct {
	Path string
	Own  bool
}

// SecretError is a channel's secret that could not be read. It does not say the file's path.
type SecretError struct {
	Field string
	Err   error
}

func (e *SecretError) Error() string {
	return fmt.Sprintf("could not read its `%sFile`: %s", e.Field, e.Err)
}

// WithSecrets is the channel's fields with its secrets, each read from its file.
func (c Channel) WithSecrets(read func(path string) (string, error)) (map[string]string, error) {
	fields := maps.Clone(c.Fields)
	if fields == nil {
		fields = map[string]string{}
	}
	for _, key := range slices.Sorted(maps.Keys(c.Files)) {
		v, err := read(c.Files[key].Path)
		if err != nil {
			return nil, &SecretError{key, err}
		}
		fields[key] = v
	}
	return fields, nil
}

// Kept is what the settings hold of the alerts: the channels in the user's order, what alerts,
// and the containers' units whose alerts are off, sorted.
type Kept struct {
	Channels []Channel
	Events   Events
	Muted    []string
}

// Store keeps the alerts' settings: settings.Store.
type Store interface {
	Alerts() Kept
	SetEvents(e Events) error
	SetMuted(units []string, muted bool) error
	// WatchMuted hands over the muted units at once and then on each change, until ctx ends.
	WatchMuted(ctx context.Context) <-chan []string
	// AddChannel and ChangeChannel keep a channel, each secret among its Fields in a file of its
	// own; one not there stays as it was. ErrNoChannel when there is none with that name.
	AddChannel(c Channel) error
	ChangeChannel(name string, c Channel) error
	RemoveChannel(name string) error
	// Secret reads a secret's file; its error does not say the path.
	Secret(path string) (string, error)
}

// Declared is a channel the configuration names: its Shoutrrr URL, which the app only reads.
type Declared struct {
	Name string
	URL  string
}

// View is a channel as the API shows it: no secret, only which are set.
type View struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Service is the form's service; empty for a declared channel, which has none.
	Service     string            `json:"service,omitempty"`
	Label       string            `json:"label"`
	Destination string            `json:"destination"`
	Fields      map[string]string `json:"fields,omitempty"`
	Secrets     []string          `json:"secrets,omitempty"`
	// Locked are the secrets that come from a file of the user's, which the app does not change.
	Locked   []string `json:"locked,omitempty"`
	Declared bool     `json:"declared,omitempty"`
	// Error is why the last alert sent through it failed; empty once one goes through.
	Error string `json:"error,omitempty"`
}

// Threshold is a number of the machine's, in percent (the temperature in °C), that alerts when
// it stays above for Minutes (the disk's space: at once).
type Threshold struct {
	On      bool `json:"on"`
	Above   int  `json:"above"`
	Minutes int  `json:"minutes"`
}

// Restarts alerts on a container that systemd restarted by itself, after it stopped with an error,
// Times or more in Minutes.
type Restarts struct {
	On      bool `json:"on"`
	Times   int  `json:"times"`
	Minutes int  `json:"minutes"`
}

// Events are what alerts.
type Events struct {
	// Failed: a container fails (systemd's failed state). Unhealthy: its health check fails.
	Failed    bool `json:"failed"`
	Unhealthy bool `json:"unhealthy"`
	// UpdateFound: a newer image is found for a container. UpdateFailed: taking one fails.
	UpdateFound  bool `json:"updateFound"`
	UpdateFailed bool `json:"updateFailed"`
	// SignIn: a browser signs in with the password.
	SignIn bool      `json:"signIn"`
	CPU    Threshold `json:"cpu"`
	Memory Threshold `json:"memory"`
	Temp   Threshold `json:"temp"`
	Disk   Threshold `json:"disk"`

	Restarts Restarts `json:"restarts"`
}

// DefaultEvents are those at first: what breaks, and nothing about the numbers.
var DefaultEvents = Events{
	Failed: true, Unhealthy: true, UpdateFailed: true, SignIn: true,
	CPU:    Threshold{Above: 90, Minutes: 5},
	Memory: Threshold{Above: 90, Minutes: 5},
	Temp:   Threshold{Above: 80, Minutes: 5},
	Disk:   Threshold{Above: 90},

	// Long, for one that fails now and then: one that fails over and over gets there at once.
	Restarts: Restarts{On: true, Times: 5, Minutes: 60},
}

// ErrEvents is a threshold out of its range.
var ErrEvents = errors.New("use 1 to 100 for CPU, memory, temperature and disk, and 1 to 999 for restarts and minutes")

// The highest a threshold may be, how long it may wait, and the most restarts. The page keeps the temperature under
// its sensor's limit too, which the app does not know when the events change.
const (
	MaxAbove   = 100
	MaxMinutes = 999
	MaxTimes   = 999
)

func (e Events) valid() bool {
	in := func(t Threshold) bool {
		return t.Above >= 1 && t.Above <= MaxAbove && t.Minutes >= 1 && t.Minutes <= MaxMinutes
	}
	return in(e.CPU) && in(e.Memory) && in(e.Temp) &&
		e.Disk.Above >= 1 && e.Disk.Above <= MaxAbove && e.Disk.Minutes == 0 &&
		e.Restarts.Times >= 1 && e.Restarts.Times <= MaxTimes &&
		e.Restarts.Minutes >= 1 && e.Restarts.Minutes <= MaxMinutes
}

// ErrNoChannel: there is no channel with that ID, or it is declared and may not change.
var ErrNoChannel = errors.New("no such channel")

// Sender sends a message to a Shoutrrr URL.
type Sender interface {
	Send(ctx context.Context, url string, m Message) error
}

// Message is an alert: Problem says whether it is about something wrong or a fix of it.
type Message struct {
	Title   string
	Text    string
	Problem bool
}

// Shoutrrr sends through Shoutrrr's services.
type Shoutrrr struct{}

func (Shoutrrr) Send(ctx context.Context, url string, m Message) error {
	params := types.Params{types.TitleKey: m.Title}
	level := types.Info
	if m.Problem {
		level = types.Error
	}
	params.SetLevel(level)
	return shoutrrr.SendContext(ctx, url, m.Text, &params)
}

// sendTimeout bounds one channel's send.
const sendTimeout = 30 * time.Second

// Failure is an alert a channel could not send.
type Failure struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Error string `json:"error"`
}

// Alerts sends to the channels its store keeps and to those declared.
type Alerts struct {
	store    Store
	declared []Declared
	sender   Sender
	mu       sync.Mutex
	// failed holds, by channel ID, why its last send failed.
	failed   map[string]failed
	failures watch.Feed[Failure]
}

// failed is a send's error, and the channel as it was: changed since, it no longer holds.
type failed struct {
	err string
	of  string
}

// New sends through sender to the channels store keeps and to those declared.
func New(store Store, declared []Declared, sender Sender) *Alerts {
	declared = slices.Clone(declared)
	slices.SortFunc(declared, func(x, y Declared) int {
		return cmp.Or(strings.Compare(strings.ToLower(x.Name), strings.ToLower(y.Name)), strings.Compare(x.Name, y.Name))
	})
	return &Alerts{store: store, declared: declared, sender: sender, failed: map[string]failed{}}
}

func declaredID(name string) string { return "nix:" + name }
func keptID(name string) string     { return "app:" + name }

// channels are the kept ones, with their IDs.
func (a *Alerts) channels() []Channel {
	list := slices.Clone(a.store.Alerts().Channels)
	for i := range list {
		list[i].ID = keptID(list[i].Name)
	}
	return list
}

// byID is the kept channel with that ID.
func (a *Alerts) byID(id string) (Channel, bool) {
	list := a.channels()
	i := slices.IndexFunc(list, func(c Channel) bool { return c.ID == id })
	if i < 0 {
		return Channel{}, false
	}
	return list[i], true
}

// Channels lists the kept ones in the user's order, then the declared ones by name.
func (a *Alerts) Channels() []View {
	var views []View
	for _, c := range a.channels() {
		views = append(views, a.view(c))
	}
	for _, d := range a.declared {
		label, dest := Describe(d.URL)
		id := declaredID(d.Name)
		views = append(views, View{ID: id, Name: d.Name, Label: label, Destination: dest, Declared: true, Error: a.failure(id, d.URL)})
	}
	return views
}

// failure is why the last send to a channel failed, unless the channel changed since.
func (a *Alerts) failure(id, of string) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if f := a.failed[id]; f.of == of {
		return f.err
	}
	return ""
}

// print is what tells whether a channel changed: its secrets' files count, not what is in them.
func (c Channel) print() string { return fmt.Sprint(c.Service, c.Fields, c.Files) }

func (a *Alerts) view(c Channel) View {
	s, _ := ServiceOf(c.Service)
	v := View{ID: c.ID, Name: c.Name, Service: c.Service, Label: s.Label, Fields: map[string]string{}, Error: a.failure(c.ID, c.print())}
	switch {
	case c.Service == "custom":
		// Named as a declared URL is: by its own service.
		if raw, err := a.store.Secret(c.Files["url"].Path); err == nil {
			v.Label, v.Destination = Describe(raw)
		}
	case s.destination != nil:
		v.Destination = s.destination(c.Fields)
	}
	for _, f := range s.Fields {
		file, there := c.Files[f.Key]
		switch {
		case !f.Secret:
			v.Fields[f.Key] = c.Fields[f.Key]
		case there:
			v.Secrets = append(v.Secrets, f.Key)
			if !file.Own {
				v.Locked = append(v.Locked, f.Key)
			}
		}
	}
	return v
}

// Events says what alerts.
func (a *Alerts) Events() Events { return a.store.Alerts().Events }

// SetEvents chooses it, and keeps it.
func (a *Alerts) SetEvents(e Events) error {
	if !e.valid() {
		return ErrEvents
	}
	return a.store.SetEvents(e)
}

// Muted lists the containers' units whose alerts are off: every other's are on. Never nil.
func (a *Alerts) Muted() []string { return append([]string{}, a.store.Alerts().Muted...) }

// WatchMuted hands over Muted at once and then on each change, until ctx ends.
func (a *Alerts) WatchMuted(ctx context.Context) <-chan []string { return a.store.WatchMuted(ctx) }

// SetMuted turns the alerts of units off, or back on, and keeps it.
func (a *Alerts) SetMuted(units []string, muted bool) error { return a.store.SetMuted(units, muted) }

// WatchFailures hands over each alert that could not be sent from now on, until ctx ends. A test
// is not one: who asked for it is told.
func (a *Alerts) WatchFailures(ctx context.Context) <-chan Failure { return a.failures.Watch(ctx) }

// prepare checks what a form sends for c, with the secrets left empty those of the channel it
// replaces (zero: none), and gives its URL. A secret of the user's file is never a form's. The
// error is a *SecretError when all that is wrong is that a kept secret does not read.
func (a *Alerts) prepare(c *Channel, old Channel) (string, error) {
	s, ok := ServiceOf(c.Service)
	if !ok {
		return "", &FieldError{Field: "service", Msg: "Choose a service."}
	}
	fields := map[string]string{}
	kept := Channel{Files: map[string]SecretFile{}}
	for _, f := range s.Fields {
		v := strings.TrimSpace(c.Fields[f.Key])
		file, there := old.Files[f.Key]
		if there = there && f.Secret && old.Service == c.Service; there && (v == "" || !file.Own) {
			kept.Files[f.Key] = file
			continue
		}
		if v != "" {
			fields[f.Key] = v
		}
	}
	c.Fields = fields
	secrets, err := kept.WithSecrets(a.store.Secret)
	if err != nil {
		return "", err
	}
	all := maps.Clone(fields)
	maps.Copy(all, secrets)
	return s.Build(all)
}

// named checks a channel's name: there, and no other channel's but the one with that ID.
func (a *Alerts) named(name, id string) error {
	if name == "" {
		return &FieldError{Field: "name", Msg: "Fill it in."}
	}
	if strings.ContainsFunc(name, unicode.IsControl) {
		return &FieldError{Field: "name", Msg: "Write it on one line."}
	}
	for _, d := range a.declared {
		if strings.EqualFold(d.Name, name) {
			return &FieldError{Field: "name", Msg: "A channel in the NixOS configuration already has this name."}
		}
	}
	for _, c := range a.channels() {
		if c.ID != id && strings.EqualFold(c.Name, name) {
			return &FieldError{Field: "name", Msg: "Another channel already has this name."}
		}
	}
	return nil
}

// Add keeps a new channel, after the others.
func (a *Alerts) Add(c Channel) (View, error) {
	c.Name = strings.TrimSpace(c.Name)
	if err := a.named(c.Name, ""); err != nil {
		return View{}, err
	}
	if _, err := a.prepare(&c, Channel{}); err != nil {
		return View{}, err
	}
	if err := a.store.AddChannel(c); err != nil {
		return View{}, err
	}
	return a.kept(c.Name)
}

// Update changes the channel with c's ID; a secret left empty stays as it was.
func (a *Alerts) Update(c Channel) (View, error) {
	old, ok := a.byID(c.ID)
	if !ok {
		return View{}, ErrNoChannel
	}
	c.Name = strings.TrimSpace(c.Name)
	if err := a.named(c.Name, c.ID); err != nil {
		return View{}, err
	}
	// One whose kept secret does not read can still change in the rest.
	if _, err := a.prepare(&c, old); err != nil {
		if _, ok := errors.AsType[*SecretError](err); !ok {
			return View{}, err
		}
	}
	if err := a.store.ChangeChannel(old.Name, c); err != nil {
		return View{}, err
	}
	a.record(old.ID, "", nil)
	return a.kept(c.Name)
}

// kept is a channel as it was just kept.
func (a *Alerts) kept(name string) (View, error) {
	c, ok := a.byID(keptID(name))
	if !ok {
		return View{}, ErrNoChannel
	}
	return a.view(c), nil
}

// Remove forgets a channel.
func (a *Alerts) Remove(id string) error {
	c, ok := a.byID(id)
	if !ok {
		return ErrNoChannel
	}
	if err := a.store.RemoveChannel(c.Name); err != nil {
		return err
	}
	a.record(id, "", nil)
	return nil
}

// Test sends a test message: to draft when given (a channel's fields before they are kept, its
// empty secrets those of the channel with its ID), else to the channel with that ID.
func (a *Alerts) Test(ctx context.Context, id string, draft *Channel) error {
	var t target
	var err error
	if draft != nil {
		old, _ := a.byID(draft.ID)
		t.url, err = a.prepare(draft, old)
	} else {
		var ok bool
		if t, ok = a.target(id); !ok {
			return ErrNoChannel
		}
		err = t.err
	}
	if err == nil {
		err = a.send(ctx, t.url, Message{Title: "Test", Text: "IT'S ALIVE!"})
	}
	if draft == nil {
		a.record(id, t.of, err)
	}
	return err
}

// target is a channel to send to, declared or not: its URL, or why it has none.
type target struct {
	id, name, url string
	err           error
	// of tells whether the channel changed since.
	of string
}

func (a *Alerts) targets() []target {
	var out []target
	for _, d := range a.declared {
		out = append(out, target{id: declaredID(d.Name), name: d.Name, url: d.URL, of: d.URL})
	}
	for _, c := range a.channels() {
		t := target{id: c.ID, name: c.Name, of: c.print()}
		var fields map[string]string
		if fields, t.err = c.WithSecrets(a.store.Secret); t.err == nil {
			s, _ := ServiceOf(c.Service)
			t.url, t.err = s.Build(fields)
		}
		if fe, ok := errors.AsType[*FieldError](t.err); ok && (fe.Shoutrrr || c.Files[fe.Field].Path != "") {
			// Its message may quote the secret.
			t.err = errors.New("its settings or secrets are not valid")
		}
		out = append(out, t)
	}
	return out
}

func (a *Alerts) target(id string) (target, bool) {
	list := a.targets()
	i := slices.IndexFunc(list, func(t target) bool { return t.id == id })
	if i < 0 {
		return target{}, false
	}
	return list[i], true
}

func (a *Alerts) send(ctx context.Context, url string, m Message) error {
	ctx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()
	return redact(a.sender.Send(ctx, url, m), url)
}

func (a *Alerts) record(id, of string, err error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err != nil {
		a.failed[id] = failed{err.Error(), of}
	} else {
		delete(a.failed, id)
	}
}

// Send sends m to every channel at once, and waits for them.
func (a *Alerts) Send(ctx context.Context, m Message) {
	var wg sync.WaitGroup
	for _, t := range a.targets() {
		wg.Go(func() {
			err := t.err
			if err == nil {
				err = a.send(ctx, t.url, m)
			}
			a.record(t.id, t.of, err)
			if err != nil {
				slog.Error("send an alert", "channel", t.name, "error", err)
				a.failures.Publish(Failure{ID: t.id, Name: t.name, Error: err.Error()})
			}
		})
	}
	wg.Wait()
}

// redact hides in err what of url may be a secret (a password, a long part of its path or query),
// as an error that names the request it made would show it.
func redact(err error, raw string) error {
	if err == nil {
		return nil
	}
	var secrets []string
	add := func(s string, least int) {
		if len(s) >= least {
			secrets = append(secrets, s, url.PathEscape(s), url.QueryEscape(s))
		}
	}
	if u, perr := url.Parse(raw); perr == nil {
		if u.User != nil {
			add(u.User.Username(), 4)
			p, _ := u.User.Password()
			add(p, 4)
		}
		path := u.Path
		if inner, perr := url.Parse(u.Opaque); perr == nil && u.Opaque != "" {
			path = inner.Path
		}
		for seg := range strings.SplitSeq(path, "/") {
			add(seg, 8)
		}
		for _, vs := range u.Query() {
			for _, v := range vs {
				add(v, 8)
			}
		}
	}
	// The longest first, so a secret inside another goes with it.
	slices.SortFunc(secrets, func(x, y string) int { return len(y) - len(x) })
	msg := err.Error()
	for _, s := range secrets {
		msg = strings.ReplaceAll(msg, s, "…")
	}
	return errors.New(msg)
}
