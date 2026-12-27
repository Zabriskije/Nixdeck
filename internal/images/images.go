// Package images keeps the containers' images current and the engines clean: whether a
// container's registry has a newer image for its tag, the update (pull, restart, the old image
// removed), and the images no container needs. The real one (New) goes through the engines'
// sockets and the registries; Demo makes it up.
package images

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/zabriskije/sysdeck/internal/containers"
	"github.com/zabriskije/sysdeck/internal/systemd"
	"github.com/zabriskije/sysdeck/internal/watch"
)

// ErrNoUpdate is a container with no update to take.
var ErrNoUpdate = errors.New("no update")

// State is a container's update of its Image: "available", "updating", or "failed" with Error.
// Version is the new image's, when it says one. A container whose image is current has none.
type State struct {
	Status  string `json:"status"`
	Image   string `json:"image"`
	Version string `json:"version,omitempty"`
	Error   string `json:"error,omitempty"`
}

// Unchecked is an image the last check could not ask about, and why, in a few words.
type Unchecked struct {
	Image string `json:"image"`
	Error string `json:"error"`
}

// Updates is what the last check found, by service.
type Updates struct {
	// Checked is when the last check ended; zero before the first.
	Checked  time.Time        `json:"checked,omitzero"`
	Checking bool             `json:"checking"`
	Units    map[string]State `json:"units"`
	// Unchecked is what the last check could not ask about, by image.
	Unchecked []Unchecked `json:"unchecked,omitempty"`
}

// Prunable is an image no container needs: Name is its first tag, empty for one left without. With
// BuildCache it is an engine's build cache instead.
type Prunable struct {
	// ID is its own among all the engines': two may have the same image.
	ID     string `json:"id"`
	Engine string `json:"engine"`
	// User is whose engine it is, for a rootless Podman.
	User string `json:"user,omitempty"`
	Name string `json:"name,omitempty"`
	Size int64  `json:"size"`

	BuildCache bool `json:"buildCache,omitempty"`

	// image is the engine's own ID for it.
	image string
}

func (p Prunable) engineID() string { return containers.EngineID(p.Engine, p.User) }

func buildCache(engine string, size int64) Prunable {
	return Prunable{ID: "build-cache:" + engine, Engine: engine, Size: size, BuildCache: true}
}

// Engine is what the images need of an engine (containers.Engine).
type Engine interface {
	Image(ctx context.Context, ref string) (containers.LocalImage, error)
	Images(ctx context.Context) ([]containers.Image, error)
	ImagesInUse(ctx context.Context) (map[string]bool, error)
	Pull(ctx context.Context, name, tag string, login *containers.Login) error
	RemoveImage(ctx context.Context, id string, names bool) error
	BuildCache(ctx context.Context) (int64, error)
	RemoveBuildCache(ctx context.Context) (int64, error)
}

// Units is what an update needs of systemd: whether the container runs, and its restart.
type Units interface {
	Units(ctx context.Context) ([]systemd.Unit, error)
	Act(ctx context.Context, name string, action systemd.Action) error
}

// Manager checks the images every interval, and on demand.
type Manager struct {
	ctx      context.Context
	engines  map[string]Engine
	registry Registry
	units    Units
	images   map[string]string
	owners   map[string]string
	built    []string
	logins   []containers.Login
	// retry is how often, and how long, a replaced image's removal is tried while its old
	// container still runs.
	retry, retryFor time.Duration

	// keep leaves the image an update replaced.
	keep atomic.Bool
	// cache has a prune take the build cache too.
	cache atomic.Bool
	// work lets updates run together, and a prune alone: one would remove the image another just
	// pulled, not in use until its restart.
	work sync.RWMutex

	mu      sync.Mutex
	updates Updates
	watched watch.Latest[Updates]
}

// New checks every interval until ctx ends, starting now. engines are by containers.EngineID;
// a service's is the machine's of the kind its name starts with, unless owners names another; images are the containers' images, by service, as the
// configuration names them, built the services whose image Nix builds (not checked); logins sign
// in to the registries they name.
func New(ctx context.Context, engines map[string]Engine, registry Registry, units Units, images, owners map[string]string, built []string, logins []containers.Login, interval time.Duration) *Manager {
	m := &Manager{
		ctx: ctx, engines: engines, registry: registry, units: units, images: images, owners: owners, built: built, logins: logins,
		retry: 5 * time.Second, retryFor: 3 * time.Minute,
		updates: Updates{Units: map[string]State{}},
	}
	m.watched.Publish(m.updates)
	go func() {
		m.check()
		tick := time.NewTicker(interval)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				m.check()
			}
		}
	}()
	return m
}

// Watch hands over the updates at once and then on each change, until ctx ends. A watcher that
// falls behind gets only the newest.
func (m *Manager) Watch(ctx context.Context) <-chan Updates {
	return m.watched.Watch(ctx)
}

// Check starts a check, unless one runs.
func (m *Manager) Check() {
	go m.check()
}

func (m *Manager) check() {
	m.mu.Lock()
	if m.updates.Checking {
		m.mu.Unlock()
		return
	}
	m.updates.Checking = true
	m.publish()
	m.mu.Unlock()

	// A tag several containers of an engine use is asked for once: by engine and image, its update
	// (nil when none) or why it could not be asked.
	type key struct{ engine, image string }
	found := map[key]*State{}
	failed := map[key]string{}
	units := map[string]State{}
	for _, unit := range slices.Sorted(maps.Keys(m.images)) {
		name := m.images[unit]
		e := m.engineOf(unit)
		ref := ParseRef(name)
		if e == nil || ref.Pinned || slices.Contains(m.built, unit) {
			continue
		}
		k := key{m.engineID(unit), name}
		s, seen := found[k]
		_, unasked := failed[k]
		if !seen && !unasked {
			newer, err := m.newer(e, name, ref)
			if err != nil {
				slog.Warn("could not check an image for updates", "image", name, "error", err)
				failed[k] = reason(err, m.loginFor(ref) != nil)
				continue
			}
			if newer {
				s = &State{Status: "available", Image: name, Version: m.version(ref)}
			}
			found[k] = s
		}
		if s != nil {
			units[unit] = *s
		}
	}
	var unchecked []Unchecked
	for k, why := range failed {
		unchecked = append(unchecked, Unchecked{Image: k.image, Error: why})
	}
	slices.SortFunc(unchecked, func(a, b Unchecked) int {
		return cmp.Or(strings.Compare(a.Image, b.Image), strings.Compare(a.Error, b.Error))
	})
	unchecked = slices.Compact(unchecked)

	m.mu.Lock()
	defer m.mu.Unlock()
	for unit, s := range m.updates.Units {
		if s.Status == "updating" {
			units[unit] = s
		}
	}
	m.updates = Updates{Checked: time.Now(), Units: units, Unchecked: unchecked}
	m.publish()
}

// version is the version the registry's image for ref says, empty when it says none or cannot
// be read: the update is there all the same.
func (m *Manager) version(ref Ref) string {
	ctx, cancel := context.WithTimeout(m.ctx, time.Minute)
	defer cancel()
	v, err := m.registry.Version(ctx, ref, m.loginFor(ref))
	if err != nil {
		slog.Warn("could not read an image's version", "image", ref.Name()+":"+ref.Tag, "error", err)
	}
	return v
}

// reason says in a few words why an image could not be checked.
func reason(err error, login bool) string {
	var status *StatusError
	var netErr net.Error
	switch {
	case errors.Is(err, errNeedsLogin):
		return errNeedsLogin.Error()
	case errors.As(err, &status) && (status.Code == http.StatusUnauthorized || status.Code == http.StatusForbidden):
		if login {
			return "the registry refused the login"
		}
		return errNeedsLogin.Error()
	case errors.As(err, &status) && status.Code == http.StatusNotFound:
		return "the registry has no such image or tag"
	case errors.As(err, &netErr):
		return "the registry could not be reached"
	default:
		return err.Error()
	}
}

// newer reports whether the registry's image for ref's tag is not the one the engine has. An
// image the engine does not have yet has nothing to compare with.
func (m *Manager) newer(e Engine, name string, ref Ref) (bool, error) {
	ctx, cancel := context.WithTimeout(m.ctx, time.Minute)
	defer cancel()
	local, err := e.Image(ctx, name)
	if errors.Is(err, containers.ErrNoImage) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	remote, err := m.registry.Digest(ctx, ref, m.loginFor(ref))
	if err != nil {
		return false, err
	}
	for _, d := range local.Digests {
		if ref.sameRepo(d) && strings.HasSuffix(d, "@"+remote) {
			return false, nil
		}
	}
	return true, nil
}

// Update starts unit's update: the new image pulled, the container restarted on it when it runs
// (else it takes it at its next start), and the image it replaced removed. ErrNoUpdate when the
// last check found none for it.
func (m *Manager) Update(unit string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if s, ok := m.updates.Units[unit]; !ok || s.Status == "updating" {
		return ErrNoUpdate
	}
	s := m.updates.Units[unit]
	s.Status, s.Error = "updating", ""
	m.updates.Units = with(m.updates.Units, unit, s)
	m.publish()
	go func() {
		m.work.RLock()
		why, err := m.update(unit)
		m.work.RUnlock()
		m.mu.Lock()
		defer m.mu.Unlock()
		if err != nil {
			slog.Error("update a container's image", "unit", unit, "error", err)
			s.Status, s.Error = "failed", why
			m.updates.Units = with(m.updates.Units, unit, s)
		} else {
			m.updates.Units = without(m.updates.Units, unit)
		}
		m.publish()
	}()
	return nil
}

// update updates unit, or says why not: as the user reads it, and for the log.
func (m *Manager) update(unit string) (string, error) {
	id := m.engineID(unit)
	name := m.images[unit]
	e := m.engineOf(unit)
	if e == nil {
		why := containers.EngineName(id) + " is not enabled on this machine"
		return why, errors.New(why)
	}
	ref := ParseRef(name)
	old, err := e.Image(m.ctx, name)
	if err != nil && !errors.Is(err, containers.ErrNoImage) {
		return containers.Reason(id, err), err
	}
	if err := e.Pull(m.ctx, ref.Name(), ref.Tag, m.loginFor(ref)); err != nil {
		return containers.Reason(id, err), err
	}
	list, err := m.units.Units(m.ctx)
	if err != nil {
		return "systemd did not answer", err
	}
	for _, u := range list {
		if u.Name == unit && (u.ActiveState == "active" || u.ActiveState == "activating") {
			if err := m.units.Act(m.ctx, unit, systemd.Restart); err != nil {
				return "the new image is here, but systemd did not restart the container", err
			}
		}
	}
	if old.ID != "" && !m.keep.Load() {
		go m.remove(e, name, old.ID)
	}
	return "", nil
}

// remove deletes the image an update replaced, once its old container is gone: tried until the
// restart is through, and left when another container keeps it.
func (m *Manager) remove(e Engine, name, id string) {
	if now, err := e.Image(m.ctx, name); err == nil && now.ID == id {
		return
	}
	deadline := time.Now().Add(m.retryFor)
	for {
		err := e.RemoveImage(m.ctx, id, false)
		if !errors.Is(err, containers.ErrInUse) {
			if err != nil {
				slog.Warn("could not remove a replaced image", "image", name, "error", err)
			}
			return
		}
		if time.Now().After(deadline) {
			return
		}
		select {
		case <-m.ctx.Done():
			return
		case <-time.After(m.retry):
		}
	}
}

// Prunable lists the images no container needs: none of the engine's containers uses it, the
// stopped ones' included, and no container of the configuration names it (the image of a
// stopped one, whose container is gone until it starts again). The build cache comes last, when a
// prune takes it and there is any.
func (m *Manager) Prunable(ctx context.Context) ([]Prunable, error) {
	free, _, err := m.split(ctx)
	return free, err
}

// EngineError is an engine that did not list what it has.
type EngineError struct {
	// ID is its containers.EngineID.
	ID  string
	Err error
}

func (e *EngineError) Error() string { return e.ID + ": " + e.Err.Error() }
func (e *EngineError) Unwrap() error { return e.Err }

// split lists the engines' images, those no container needs apart from the others.
func (m *Manager) split(ctx context.Context) (free, needed []Prunable, err error) {
	for _, id := range slices.Sorted(maps.Keys(m.engines)) {
		e := m.engines[id]
		kind, user, _ := strings.Cut(id, ":")
		list, err := e.Images(ctx)
		if errors.Is(err, syscall.ENOENT) {
			continue
		}
		if err != nil {
			return nil, nil, &EngineError{id, err}
		}
		used, err := e.ImagesInUse(ctx)
		if err != nil {
			return nil, nil, &EngineError{id, err}
		}
		for unit, name := range m.images {
			if m.engineID(unit) != id {
				continue
			}
			if img, err := e.Image(ctx, name); err == nil {
				used[img.ID] = true
			}
		}
		for _, img := range list {
			p := Prunable{ID: id + "/" + img.ID, Engine: kind, User: user, Size: img.Size, image: img.ID}
			if len(img.Tags) > 0 {
				p.Name = img.Tags[0]
			}
			if used[img.ID] {
				needed = append(needed, p)
			} else {
				free = append(free, p)
			}
		}
		if !m.cache.Load() {
			continue
		}
		// Unknown, it is left: the images go all the same.
		if size, err := e.BuildCache(ctx); err != nil {
			slog.Warn("could not read the build cache's size", "engine", id, "error", err)
		} else if size > 0 {
			free = append(free, buildCache(kind, size))
		}
	}
	sortPrunable(free)
	sortPrunable(needed)
	return free, needed, nil
}

// NotRemoved is the images a prune was asked for and left.
type NotRemoved struct {
	// Failed are those the engine could not remove, Reasons why, each once.
	Failed  []Prunable
	Reasons []string
	// InUse are those something needs again.
	InUse []Prunable
}

// Error says it as the user reads it, in whole sentences: the first reason, the others being in the
// log.
func (e *NotRemoved) Error() string {
	var parts []string
	if len(e.Failed) > 0 {
		text := "Could not remove " + names(e.Failed)
		if len(e.Reasons) > 0 {
			text += ": " + strings.TrimSuffix(e.Reasons[0], ".")
		}
		if len(e.Reasons) > 1 {
			text += " (the other reasons are in `journalctl -u sysdeck`)"
		}
		parts = append(parts, text)
	}
	switch len(e.InUse) {
	case 0:
	case 1:
		parts = append(parts, names(e.InUse)+" was not removed: it is still in use")
	default:
		parts = append(parts, names(e.InUse)+" were not removed: they are still in use")
	}
	return strings.Join(parts, ". ")
}

// names lists images between backticks, counting those without a name.
func names(list []Prunable) string {
	var parts []string
	untagged := 0
	cache := false
	for _, p := range list {
		switch {
		case p.BuildCache:
			cache = true
		case p.Name == "":
			untagged++
		default:
			name := "`" + p.Name + "`"
			if p.User != "" {
				name += " of `" + p.User + "`"
			}
			parts = append(parts, name)
		}
	}
	switch {
	case untagged == 1:
		parts = append(parts, "1 untagged image")
	case untagged > 1:
		parts = append(parts, fmt.Sprintf("%d untagged images", untagged))
	}
	if cache {
		parts = append(parts, "the build cache")
	}
	return strings.Join(parts, ", ")
}

// Prune removes the images ids names that are still prunable, and says how much room they held;
// those it left are a *NotRemoved, why each failed in the log.
func (m *Manager) Prune(ctx context.Context, ids []string) (int64, error) {
	m.work.Lock()
	defer m.work.Unlock()
	free, needed, err := m.split(ctx)
	if err != nil {
		return 0, err
	}
	other := func(p Prunable) bool { return !slices.Contains(ids, p.ID) }
	left := NotRemoved{InUse: slices.DeleteFunc(needed, other)}
	var freed int64
	// An image another is built on goes only after it: again, as long as some go.
	for todo := slices.DeleteFunc(free, other); len(todo) > 0; {
		var busy []Prunable
		for _, p := range todo {
			size, err := m.pruneOne(ctx, p)
			switch {
			case err == nil:
				freed += size
			case errors.Is(err, containers.ErrInUse):
				busy = append(busy, p)
			default:
				slog.Warn("could not remove an image", "image", cmp.Or(p.Name, p.ID), "error", err)
				left.Failed = append(left.Failed, p)
				if why := containers.Reason(p.engineID(), err); !slices.Contains(left.Reasons, why) {
					left.Reasons = append(left.Reasons, why)
				}
			}
		}
		if len(busy) == len(todo) {
			left.InUse = append(left.InUse, busy...)
			break
		}
		todo = busy
	}
	if left.Failed != nil || len(left.InUse) > 0 {
		return freed, &left
	}
	return freed, nil
}

// pruneOne deletes p, and says how much room it held.
func (m *Manager) pruneOne(ctx context.Context, p Prunable) (int64, error) {
	e := m.engines[p.engineID()]
	if p.BuildCache {
		return e.RemoveBuildCache(ctx)
	}
	return p.Size, e.RemoveImage(ctx, p.image, true)
}

// PruneBuildCache says whether a prune takes the build cache too.
func (m *Manager) PruneBuildCache(on bool) { m.cache.Store(on) }

// KeepReplaced says whether an update leaves the image it replaced, or removes it once free.
func (m *Manager) KeepReplaced(keep bool) { m.keep.Store(keep) }

// engineID is which engine runs unit's container: the owner's, or the one its name starts with.
func (m *Manager) engineID(unit string) string {
	if id, ok := m.owners[unit]; ok {
		return id
	}
	kind, _, _ := strings.Cut(unit, "-")
	return kind
}

func (m *Manager) engineOf(unit string) Engine { return m.engines[m.engineID(unit)] }

// loginFor is the login for ref's registry, if any.
func (m *Manager) loginFor(ref Ref) *containers.Login {
	for i, l := range m.logins {
		if registryName(l.Server) == ref.Registry {
			return &m.logins[i]
		}
	}
	return nil
}

// publish hands the updates to the watchers; with mu held.
func (m *Manager) publish() {
	m.watched.Publish(m.updates)
}

// with is units, copied, with unit's state: a watcher may still hold the old map.
func with(units map[string]State, unit string, s State) map[string]State {
	out := maps.Clone(units)
	if out == nil {
		out = map[string]State{}
	}
	out[unit] = s
	return out
}

func without(units map[string]State, unit string) map[string]State {
	out := with(units, unit, State{})
	delete(out, unit)
	return out
}

// sortPrunable puts the named images first, by name, then the others, the largest first, then the
// build cache.
func sortPrunable(list []Prunable) {
	slices.SortFunc(list, func(a, b Prunable) int {
		if a.BuildCache != b.BuildCache {
			if a.BuildCache {
				return 1
			}
			return -1
		}
		if (a.Name == "") != (b.Name == "") {
			if a.Name == "" {
				return 1
			}
			return -1
		}
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(b.Size, a.Size), cmp.Compare(a.ID, b.ID))
	})
}
