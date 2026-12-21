// Package alerts tells the user, through the channels they chose (Shoutrrr's services), what
// happens to the containers and the machine while no one looks.
package alerts

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"maps"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/nicholas-fedor/shoutrrr"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"

	"github.com/zabriskije/sysdeck/internal/watch"
)

// Channel is where alerts go, as the user wrote it in the app.
type Channel struct {
	ID      string            `json:"id"`
	Name    string            `json:"name"`
	Service string            `json:"service"`
	Fields  map[string]string `json:"fields"`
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
	Declared    bool              `json:"declared,omitempty"`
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
}

// DefaultEvents are those at first: what breaks, and nothing about the numbers.
var DefaultEvents = Events{
	Failed: true, Unhealthy: true, UpdateFailed: true, SignIn: true,
	CPU:    Threshold{Above: 90, Minutes: 5},
	Memory: Threshold{Above: 90, Minutes: 5},
	Temp:   Threshold{Above: 80, Minutes: 5},
	Disk:   Threshold{Above: 90},
}

// ErrEvents is a threshold out of its range.
var ErrEvents = errors.New("a threshold is from 1 to 100% (the temperature to 150 °C), for 1 to 999 minutes")

// The highest a threshold may be, and how long it may wait. The page keeps the temperature under
// its sensor's limit, which the app does not know when the events change: this is past any.
const (
	maxPercent = 100
	maxTemp    = 150
	maxMinutes = 999
)

func (e Events) valid() bool {
	in := func(t Threshold, most int) bool {
		return t.Above >= 1 && t.Above <= most && t.Minutes >= 1 && t.Minutes <= maxMinutes
	}
	return in(e.CPU, maxPercent) && in(e.Memory, maxPercent) && in(e.Temp, maxTemp) &&
		e.Disk.Above >= 1 && e.Disk.Above <= maxPercent && e.Disk.Minutes == 0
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

// Alerts keeps the channels and the events, in a file, and sends to them.
type Alerts struct {
	file     string
	declared []Declared
	sender   Sender
	mu       sync.Mutex
	channels []Channel
	events   Events
	// muted are the containers' units whose alerts are off, sorted.
	muted        []string
	watchedMuted watch.Latest[[]string]
	// failed holds, by channel ID, why its last send failed.
	failed map[string]string
}

type saved struct {
	Channels []Channel `json:"channels"`
	Events   Events    `json:"events"`
	Muted    []string  `json:"muted,omitempty"`
}

// New keeps the channels and events in file (empty: none kept), and sends through sender to them
// and to those declared.
func New(file string, declared []Declared, sender Sender) (*Alerts, error) {
	a := &Alerts{file: file, declared: declared, sender: sender, events: DefaultEvents, failed: map[string]string{}}
	if err := a.load(); err != nil {
		return nil, err
	}
	a.watchedMuted.Publish(listed(a.muted))
	return a, nil
}

// load reads the file, when there is one.
func (a *Alerts) load() error {
	if a.file == "" {
		return nil
	}
	b, err := os.ReadFile(a.file)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		return err
	}
	s := saved{Events: DefaultEvents}
	if err := json.Unmarshal(b, &s); err != nil || !s.Events.valid() {
		// What it cannot read stays in the file until a change replaces it: the app runs.
		slog.Warn("ignoring the alerts' settings: they are not those", "file", a.file)
		return nil
	}
	a.channels, a.events, a.muted = s.Channels, s.Events, s.Muted
	return nil
}

func (a *Alerts) save(channels []Channel, events Events, muted []string) error {
	if a.file != "" {
		b, err := json.MarshalIndent(saved{channels, events, muted}, "", "  ")
		if err != nil {
			return err
		}
		// The secrets are in it: the app's alone. Through a temporary file, so a crash never
		// leaves half of one.
		if err := os.WriteFile(a.file+".tmp", b, 0o600); err != nil {
			return err
		}
		if err := os.Rename(a.file+".tmp", a.file); err != nil {
			return err
		}
	}
	a.channels, a.events, a.muted = channels, events, muted
	return nil
}

func declaredID(name string) string { return "nix:" + name }

// Channels lists them all, declared or not, by name.
func (a *Alerts) Channels() []View {
	a.mu.Lock()
	defer a.mu.Unlock()
	var views []View
	for _, d := range a.declared {
		label, dest := Describe(d.URL)
		id := declaredID(d.Name)
		views = append(views, View{ID: id, Name: d.Name, Label: label, Destination: dest, Declared: true, Error: a.failed[id]})
	}
	for _, c := range a.channels {
		views = append(views, a.view(c))
	}
	slices.SortFunc(views, func(x, y View) int {
		return cmp.Or(strings.Compare(strings.ToLower(x.Name), strings.ToLower(y.Name)), strings.Compare(x.Name, y.Name))
	})
	return views
}

func (a *Alerts) view(c Channel) View {
	s, _ := ServiceOf(c.Service)
	v := View{ID: c.ID, Name: c.Name, Service: c.Service, Label: s.Label, Fields: map[string]string{}, Error: a.failed[c.ID]}
	switch {
	case c.Service == "custom":
		// Named as a declared URL is: by its own service.
		v.Label, v.Destination = Describe(strings.TrimSpace(c.Fields["url"]))
	case s.destination != nil:
		v.Destination = s.destination(c.Fields)
	}
	for _, f := range s.Fields {
		switch {
		case f.Secret && c.Fields[f.Key] != "":
			v.Secrets = append(v.Secrets, f.Key)
		case !f.Secret:
			v.Fields[f.Key] = c.Fields[f.Key]
		}
	}
	return v
}

// Events says what alerts.
func (a *Alerts) Events() Events {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.events
}

// SetEvents chooses it, and keeps it.
func (a *Alerts) SetEvents(e Events) error {
	if !e.valid() {
		return ErrEvents
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.save(a.channels, e, a.muted)
}

// Muted lists the containers' units whose alerts are off: every other's are on. Never nil.
func (a *Alerts) Muted() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return listed(a.muted)
}

// WatchMuted hands over Muted at once and then on each change, until ctx ends.
func (a *Alerts) WatchMuted(ctx context.Context) <-chan []string {
	return a.watchedMuted.Watch(ctx)
}

// listed is a copy of units, never nil, so the API says an empty list.
func listed(units []string) []string {
	return append([]string{}, units...)
}

// SetMuted turns the alerts of units off, or back on, and keeps it.
func (a *Alerts) SetMuted(units []string, muted bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	next := slices.DeleteFunc(slices.Clone(a.muted), func(u string) bool { return slices.Contains(units, u) })
	if muted {
		next = append(next, units...)
	}
	slices.Sort(next)
	if err := a.save(a.channels, a.events, slices.Compact(next)); err != nil {
		return err
	}
	a.watchedMuted.Publish(listed(a.muted))
	return nil
}

// prepare checks c, its secrets left empty taken from the channel it replaces (zero: none), and
// gives its URL.
func (a *Alerts) prepare(c *Channel, old Channel) (string, error) {
	s, ok := ServiceOf(c.Service)
	if !ok {
		return "", &FieldError{Field: "service", Msg: "Choose a service."}
	}
	fields := map[string]string{}
	for _, f := range s.Fields {
		v := strings.TrimSpace(c.Fields[f.Key])
		if f.Secret && v == "" && old.Service == c.Service {
			v = old.Fields[f.Key]
		}
		if v != "" {
			fields[f.Key] = v
		}
	}
	c.Fields = fields
	return s.Build(fields)
}

// named checks a channel's name: there, and no other channel's but the one with that ID.
func (a *Alerts) named(name, id string) error {
	if name == "" {
		return &FieldError{Field: "name", Msg: "Fill it in."}
	}
	taken := func(other string) bool { return strings.EqualFold(other, name) }
	for _, d := range a.declared {
		if taken(d.Name) {
			return &FieldError{Field: "name", Msg: "A channel of the configuration has this name."}
		}
	}
	for _, c := range a.channels {
		if c.ID != id && taken(c.Name) {
			return &FieldError{Field: "name", Msg: "Another channel has this name."}
		}
	}
	return nil
}

// Add keeps a new channel.
func (a *Alerts) Add(c Channel) (View, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	c.Name = strings.TrimSpace(c.Name)
	if err := a.named(c.Name, ""); err != nil {
		return View{}, err
	}
	if _, err := a.prepare(&c, Channel{}); err != nil {
		return View{}, err
	}
	c.ID = newID()
	if err := a.save(append(slices.Clone(a.channels), c), a.events, a.muted); err != nil {
		return View{}, err
	}
	return a.view(c), nil
}

// Update changes the channel with c's ID; a secret left empty stays as it was.
func (a *Alerts) Update(c Channel) (View, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	i := slices.IndexFunc(a.channels, func(o Channel) bool { return o.ID == c.ID })
	if i < 0 {
		return View{}, ErrNoChannel
	}
	c.Name = strings.TrimSpace(c.Name)
	if err := a.named(c.Name, c.ID); err != nil {
		return View{}, err
	}
	if _, err := a.prepare(&c, a.channels[i]); err != nil {
		return View{}, err
	}
	channels := slices.Clone(a.channels)
	channels[i] = c
	if err := a.save(channels, a.events, a.muted); err != nil {
		return View{}, err
	}
	delete(a.failed, c.ID)
	return a.view(c), nil
}

// Remove forgets a channel.
func (a *Alerts) Remove(id string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	i := slices.IndexFunc(a.channels, func(o Channel) bool { return o.ID == id })
	if i < 0 {
		return ErrNoChannel
	}
	if err := a.save(slices.Delete(slices.Clone(a.channels), i, i+1), a.events, a.muted); err != nil {
		return err
	}
	delete(a.failed, id)
	return nil
}

// Test sends a test message: to draft when given (a channel's fields before they are kept, its
// empty secrets those of the channel with its ID), else to the channel with that ID.
func (a *Alerts) Test(ctx context.Context, id string, draft *Channel) error {
	a.mu.Lock()
	var url string
	var err error
	switch {
	case draft != nil:
		old := Channel{}
		if i := slices.IndexFunc(a.channels, func(o Channel) bool { return o.ID == draft.ID }); i >= 0 {
			old = a.channels[i]
		}
		url, err = a.prepare(draft, old)
	default:
		url, err = a.urlOf(id)
	}
	a.mu.Unlock()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()
	err = redact(a.sender.Send(ctx, url, Message{Title: "Test", Text: "Alerts reach this channel."}), url)
	if draft == nil {
		a.record(id, err)
	}
	return err
}

// urlOf is the URL of the channel with that ID, declared or not.
func (a *Alerts) urlOf(id string) (string, error) {
	for _, d := range a.declared {
		if declaredID(d.Name) == id {
			return d.URL, nil
		}
	}
	for _, c := range a.channels {
		if c.ID == id {
			s, _ := ServiceOf(c.Service)
			return s.Build(c.Fields)
		}
	}
	return "", ErrNoChannel
}

func (a *Alerts) record(id string, err error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err != nil {
		a.failed[id] = err.Error()
	} else {
		delete(a.failed, id)
	}
}

// Send sends m to every channel at once, and waits for them.
func (a *Alerts) Send(ctx context.Context, m Message) {
	type target struct{ name, url string }
	a.mu.Lock()
	targets := map[string]target{}
	for _, d := range a.declared {
		targets[declaredID(d.Name)] = target{d.Name, d.URL}
	}
	for _, c := range a.channels {
		s, _ := ServiceOf(c.Service)
		if url, err := s.Build(c.Fields); err == nil {
			targets[c.ID] = target{c.Name, url}
		} else {
			a.failed[c.ID] = err.Error()
		}
	}
	a.mu.Unlock()
	var wg sync.WaitGroup
	for _, id := range slices.Sorted(maps.Keys(targets)) {
		wg.Go(func() {
			ctx, cancel := context.WithTimeout(ctx, sendTimeout)
			defer cancel()
			t := targets[id]
			err := redact(a.sender.Send(ctx, t.url, m), t.url)
			if err != nil {
				slog.Error("send an alert", "channel", t.name, "error", err)
			}
			a.record(id, err)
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

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
