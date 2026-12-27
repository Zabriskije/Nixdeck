// Package settings keeps the app's settings in one YAML file, which the user edits too: what the
// app changes is written there, and what the user changes there applies at once. Secrets stay out
// of it, each in a file of its own that it names. Or the NixOS configuration sets them, and nothing
// here changes them.
package settings

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"go.yaml.in/yaml/v4"

	"github.com/zabriskije/sysdeck/internal/alerts"
	"github.com/zabriskije/sysdeck/internal/atomicfile"
	"github.com/zabriskije/sysdeck/internal/auth"
	"github.com/zabriskije/sysdeck/internal/images"
	"github.com/zabriskije/sysdeck/internal/watch"
)

// FileName is the settings' file, in the containers' folder or, without one, in the state folder.
const FileName = "settings.yaml"

// pollEvery is how often the file is read. A change counts once read twice the same, so a file
// caught while an editor writes it does not.
const pollEvery = time.Second

// maxSecret bounds a secret's file: a path given by mistake may be of anything.
const maxSecret = 64 << 10

// Options say where the settings are.
type Options struct {
	// File is the settings' file; empty: they are kept in memory, and so are the secrets.
	File string
	// Managed: the NixOS configuration made File, which is only read.
	Managed bool
	// Secrets is the folder of the secrets written by the app.
	Secrets string
	// Units are the containers' services, which the file names by container.
	Units []string
	// Groups are the groups' targets, which a link may be of too.
	Groups []string
	// Track makes a new file known to git, when the folder is in a repository; nil: it is not told.
	Track func(ctx context.Context, path string) error
}

// State is how the file is, for the pages.
type State struct {
	// Version changes each time the settings change by the file: a page showing them reads them again.
	Version int `json:"version"`
	// Managed: the NixOS configuration sets them, and the app does not change them.
	Managed bool `json:"managed,omitempty"`
	// Problem is why the file is not valid: until it is, the settings are the last valid ones
	// (Defaults: those of a new file, as none were valid since the app started) and the app does
	// not change them.
	Problem  *Problem `json:"problem,omitempty"`
	Defaults bool     `json:"defaults,omitempty"`
	// Channels are those that cannot send for their secret.
	Channels []ChannelProblem `json:"channels,omitempty"`
}

// ErrManaged refuses a change to settings the NixOS configuration sets.
var ErrManaged = errors.New("the settings are managed in `services.sysdeck.settings`")

// InvalidError refuses a change while the file is not valid.
type InvalidError struct{ Problem Problem }

func (e *InvalidError) Error() string {
	where := "`" + FileName + "`"
	if e.Problem.Line > 0 {
		where = fmt.Sprintf("line %d of %s", e.Problem.Line, where)
	}
	return "Fix " + where + " first: " + e.Problem.Text
}

// content is the file as it was read.
type content struct {
	text    string
	missing bool
	// err is why it could not be read.
	err string
}

// Store keeps the settings.
type Store struct {
	Options
	ctx   context.Context
	first bool

	mu sync.Mutex
	// seen is the file at the last look; now are the settings in use, ever says they came from a
	// valid file.
	seen  content
	now   Settings
	ever  bool
	state State
	// memory holds the file and the secrets of a store with no File.
	memory map[string]string

	watchedState      watch.Latest[State]
	watchedSchedule   watch.Latest[images.Schedule]
	watchedMuted      watch.Latest[[]string]
	watchedContainers watch.Latest[Containers]
}

// Open reads the settings, making the file with the defaults when there is none, and follows it
// until ctx ends. A file that is not valid or cannot be made does not stop the app: the log and
// State say why.
func Open(ctx context.Context, o Options) *Store {
	s := &Store{Options: o, ctx: ctx, now: Default(), state: State{Managed: o.Managed}}
	if s.File == "" {
		s.memory = map[string]string{}
		s.File, s.Secrets = "/"+FileName, "/secrets"
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if c := s.look(); c.missing && !s.Managed {
		s.first = true
		if err := s.write(firstText()); err != nil {
			slog.Error("could not create settings.yaml", "file", s.File, "error", err)
		}
	}
	s.seen = s.look()
	s.adopt(s.seen, false)
	s.watchedState.Publish(s.state)
	s.watchedSchedule.Publish(s.now.Images)
	s.watchedMuted.Publish(s.muted())
	s.watchedContainers.Publish(s.now.Containers)
	if s.memory == nil {
		go s.follow()
	}
	return s
}

// First says that the app made the file at this start.
func (s *Store) First() bool { return s.first }

func (s *Store) follow() {
	tick := time.NewTicker(pollEvery)
	defer tick.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-tick.C:
			s.poll()
		}
	}
}

// poll looks at the file, and takes it when it is as the last look left it: also when it was taken
// already, as a secret it names may have changed.
func (s *Store) poll() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c := s.look(); c != s.seen {
		s.seen = c
	} else {
		s.adopt(c, true)
	}
}

func (s *Store) look() content {
	if s.memory != nil {
		text, ok := s.memory[s.File]
		return content{text: text, missing: !ok}
	}
	b, err := os.ReadFile(s.File)
	switch {
	case errors.Is(err, fs.ErrNotExist) && !s.Managed:
		return content{missing: true}
	case err != nil:
		return content{err: reason(err)}
	}
	return content{text: string(b)}
}

// adopt makes c the settings in use, if valid, and tells who watches what changed. byFile: the
// change is the file's, not the app's. The caller holds mu.
func (s *Store) adopt(c content, byFile bool) {
	r := s.reader()
	var p *Problem
	if c.err != "" {
		p = &Problem{Text: "it could not be read: " + c.err}
	} else {
		p = r.parse([]byte(c.text))
	}
	before, state := s.now, s.state
	state.Problem = p
	if p == nil {
		s.now, s.ever = r.settings, true
		state.Channels = r.channels
		if byFile && !reflect.DeepEqual(before, s.now) {
			state.Version++
		}
	}
	state.Defaults = p != nil && !s.ever
	if !reflect.DeepEqual(state, s.state) {
		if p != nil && !reflect.DeepEqual(p, s.state.Problem) {
			slog.Warn("settings.yaml is not valid", "file", s.File, "line", p.Line, "problem", p.Text)
		}
		for _, c := range state.Channels {
			if !slices.Contains(s.state.Channels, c) {
				slog.Warn("an alert channel cannot send", "channel", c.Channel, "problem", c.Text)
			}
		}
		s.state = state
		s.watchedState.Publish(state)
	}
	if before.Images != s.now.Images {
		s.watchedSchedule.Publish(s.now.Images)
	}
	if !slices.Equal(before.Alerts.Muted, s.now.Alerts.Muted) {
		s.watchedMuted.Publish(s.muted())
	}
	if !reflect.DeepEqual(before.Containers, s.now.Containers) {
		s.watchedContainers.Publish(s.now.Containers)
	}
}

func (s *Store) reader() *reader {
	return &reader{units: s.Units, linked: s.linked, secret: s.secret, own: s.own}
}

// write writes the file, new or not, keeping who may read it. The caller holds mu.
func (s *Store) write(text []byte) error {
	if s.memory != nil {
		s.memory[s.File] = string(text)
		return nil
	}
	path, perm, made := s.File, os.FileMode(0o644), true
	// A link stays one: what it leads to is written.
	if target, err := filepath.EvalSymlinks(path); err == nil {
		path = target
	}
	if info, err := os.Stat(path); err == nil {
		perm, made = info.Mode().Perm(), false
	}
	if err := atomicfile.Write(path, text, perm); err != nil {
		return err
	}
	if made && s.Track != nil {
		// A flake sees only the files git knows. The app does not need it to.
		if err := s.Track(s.ctx, s.File); err != nil {
			slog.Warn("could not add settings.yaml to git", "file", s.File, "error", err)
		}
	}
	return nil
}

// edit makes a change to the file as it is now, so one just made by hand stays. The caller holds mu.
func (s *Store) edit(apply func(root *yaml.Node)) error {
	if err := s.refresh(); err != nil {
		return err
	}
	text := []byte(s.seen.text)
	if s.seen.missing {
		text = firstText()
	}
	text, err := edited(text, apply)
	if err != nil {
		return err
	}
	if p := s.reader().parse(text); p != nil {
		return fmt.Errorf("the change would leave line %d wrong: %s", p.Line, p.Text)
	}
	if err := s.write(text); err != nil {
		return err
	}
	before := s.now
	s.seen = content{text: string(text)}
	s.adopt(s.seen, false)
	s.forget(before, s.now)
	return nil
}

// change writes the settings that change makes different from those in use, and only those.
func (s *Store) change(change func(*Settings)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	before, after := s.now, s.now
	change(&after)
	old, now := leaves(&before), leaves(&after)
	return s.edit(func(root *yaml.Node) {
		for i, l := range now {
			if l.value() != old[i].value() {
				set(root, strings.Split(l.path, "."), l.value())
			}
		}
	})
}

// State says how the file is.
func (s *Store) State() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state
}

// WatchState hands over State at once and then on each change, until ctx ends.
func (s *Store) WatchState(ctx context.Context) <-chan State { return s.watchedState.Watch(ctx) }

// Schedule is when the images update and are pruned.
func (s *Store) Schedule() images.Schedule {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.now.Images
}

// SetSchedule keeps a valid one.
func (s *Store) SetSchedule(sc images.Schedule) error {
	return s.change(func(now *Settings) { now.Images = sc })
}

// WatchSchedule hands over Schedule at once and then on each change, until ctx ends.
func (s *Store) WatchSchedule(ctx context.Context) <-chan images.Schedule {
	return s.watchedSchedule.Watch(ctx)
}

// SessionTimeout is how long a sign-in lasts unused, one of auth.Timeouts.
func (s *Store) SessionTimeout() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.now.SessionTimeout
}

// SetSessionTimeout keeps one of auth.Timeouts, else auth.ErrTimeout.
func (s *Store) SetSessionTimeout(name string) error {
	if _, ok := auth.Timeouts[name]; !ok {
		return auth.ErrTimeout
	}
	return s.change(func(now *Settings) { now.SessionTimeout = name })
}

// Alerts are the alerts' settings.
func (s *Store) Alerts() alerts.Kept {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.now.Alerts
}

// SetEvents keeps valid ones.
func (s *Store) SetEvents(e alerts.Events) error {
	return s.change(func(now *Settings) { now.Alerts.Events = e })
}

// muted is a copy, never nil. The caller holds mu.
func (s *Store) muted() []string { return append([]string{}, s.now.Alerts.Muted...) }

// WatchMuted hands over the muted units at once and then on each change, until ctx ends.
func (s *Store) WatchMuted(ctx context.Context) <-chan []string { return s.watchedMuted.Watch(ctx) }

// SetMuted turns the alerts of units off, or back on.
func (s *Store) SetMuted(units []string, muted bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.edit(func(root *yaml.Node) { mute(root, units, s.Units, muted) })
}

// AddChannel keeps a channel, after the others in the file.
func (s *Store) AddChannel(c alerts.Channel) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.keep("", c)
}

// ChangeChannel changes the channel with that name, in its place in the file.
func (s *Store) ChangeChannel(name string, c alerts.Channel) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.keep(name, c)
}

// find is the channel with that name in use.
func (s *Store) find(name string) (alerts.Channel, bool) {
	list := s.now.Alerts.Channels
	i := slices.IndexFunc(list, func(c alerts.Channel) bool { return c.Name == name })
	if i < 0 {
		return alerts.Channel{}, false
	}
	return list[i], true
}

// refresh takes the file as it is now, before a change that depends on it.
func (s *Store) refresh() error {
	if s.Managed {
		return ErrManaged
	}
	s.seen = s.look()
	s.adopt(s.seen, true)
	if p := s.state.Problem; p != nil {
		return &InvalidError{*p}
	}
	return nil
}

// keep writes a channel, new when name is empty. The secrets go first, each in its file, put back
// as they were if the settings are not kept.
func (s *Store) keep(name string, c alerts.Channel) error {
	if err := s.refresh(); err != nil {
		return err
	}
	old, there := s.find(name)
	if name != "" && !there {
		return alerts.ErrNoChannel
	}
	service, _ := alerts.ServiceOf(c.Service)
	same := old.Service == c.Service
	values := map[string]string{"service": c.Service}
	var undo []func()
	back := func() {
		for _, f := range slices.Backward(undo) {
			f()
		}
	}
	// The keys the channel has, and those of its service it no longer has.
	var gone []string
	for _, f := range service.Fields {
		key, v := f.Key, c.Fields[f.Key]
		if f.Secret {
			key = secretKey(f.Key)
			file := old.Files[f.Key]
			if !same {
				file = alerts.SecretFile{}
			}
			switch {
			case file.Path != "" && (!file.Own || v == ""):
				v = file.Path
			case v != "":
				path, restore, err := s.putSecret(file.Path, c.Name+"-"+f.Key, v)
				if err != nil {
					back()
					return fmt.Errorf("could not save a secret: %w", err)
				}
				undo = append(undo, restore)
				v = path
			}
		}
		if v == "" {
			gone = append(gone, key)
		} else {
			values[key] = v
		}
	}
	err := s.edit(func(root *yaml.Node) {
		channels := mapping(root, []string{"alerts", "channels"})
		if name != "" && name != c.Name {
			key := channels.Content[index(channels, name)]
			key.Kind, key.Tag, key.Value, key.Alias = yaml.ScalarNode, "!!str", c.Name, nil
		}
		n := mapping(channels, []string{c.Name})
		if !same {
			n.Content = nil
		}
		for _, key := range gone {
			remove(n, key)
		}
		keys := []string{"service"}
		for _, f := range service.Fields {
			if f.Secret {
				keys = append(keys, secretKey(f.Key))
			} else {
				keys = append(keys, f.Key)
			}
		}
		for _, key := range keys {
			v, ok := values[key]
			if i := index(n, key); !ok || i >= 0 && strings.TrimSpace(resolved(n.Content[i+1]).Value) == v {
				continue
			}
			put(n, key, scalar(v))
		}
	})
	if err != nil {
		back()
	}
	return err
}

// RemoveChannel forgets a channel, and its secrets the app wrote.
func (s *Store) RemoveChannel(name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refresh(); err != nil {
		return err
	}
	if _, ok := s.find(name); !ok {
		return alerts.ErrNoChannel
	}
	return s.edit(func(root *yaml.Node) { remove(mapping(root, []string{"alerts", "channels"}), name) })
}

// own says whether a secret's file is one the app writes.
func (s *Store) own(path string) bool {
	return s.Secrets != "" && filepath.Dir(filepath.Clean(path)) == filepath.Clean(s.Secrets)
}

// Secret reads a secret's file; its error does not say the path.
func (s *Store) Secret(path string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.secret(path)
}

func (s *Store) secret(path string) (string, error) {
	var text string
	if s.memory != nil {
		text = s.memory[path]
	} else {
		info, err := os.Stat(path)
		if err != nil {
			return "", errors.New(reason(err))
		}
		if !info.Mode().IsRegular() || info.Size() > maxSecret {
			return "", errors.New("it is not a file with a secret")
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return "", errors.New(reason(err))
		}
		text = string(b)
	}
	if text = strings.TrimSpace(text); text == "" {
		return "", errors.New("it is empty")
	}
	return text, nil
}

var notInName = regexp.MustCompile(`[^a-z0-9]+`)

// putSecret writes a secret in the file at path, or in a new one named after name, and gives its
// path and what puts it back as it was.
func (s *Store) putSecret(path, name, secret string) (string, func(), error) {
	if path == "" {
		base := strings.Trim(notInName.ReplaceAllString(strings.ToLower(name), "-"), "-")
		path = filepath.Join(s.Secrets, base)
		for n := 2; s.exists(path); n++ {
			path = filepath.Join(s.Secrets, fmt.Sprintf("%s-%d", base, n))
		}
	}
	if s.memory != nil {
		old, there := s.memory[path]
		s.memory[path] = secret
		return path, func() {
			if s.memory[path] = old; !there {
				delete(s.memory, path)
			}
		}, nil
	}
	if err := os.MkdirAll(s.Secrets, 0o700); err != nil {
		return "", nil, err
	}
	old, err := os.ReadFile(path)
	there := err == nil
	if err := atomicfile.Write(path, []byte(secret+"\n"), 0o600); err != nil {
		return "", nil, err
	}
	return path, func() {
		var err error
		if there {
			err = atomicfile.Write(path, old, 0o600)
		} else {
			err = os.Remove(path)
		}
		if err != nil {
			slog.Error("could not restore a secret", "error", err)
		}
	}, nil
}

func (s *Store) exists(path string) bool {
	if s.memory != nil {
		_, ok := s.memory[path]
		return ok
	}
	_, err := os.Lstat(path)
	return err == nil
}

// forget deletes the secrets the app wrote that a change of its own left no channel with.
func (s *Store) forget(before, after Settings) {
	used := map[string]bool{}
	for _, c := range after.Alerts.Channels {
		for _, f := range c.Files {
			used[filepath.Clean(f.Path)] = true
		}
	}
	for _, c := range before.Alerts.Channels {
		for _, f := range c.Files {
			path := filepath.Clean(f.Path)
			if !f.Own || used[path] {
				continue
			}
			if s.memory != nil {
				delete(s.memory, path)
			} else if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
				slog.Error("could not delete a channel's secret", "error", err)
			}
		}
	}
}
