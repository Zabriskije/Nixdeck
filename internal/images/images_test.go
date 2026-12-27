package images

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/zabriskije/sysdeck/internal/containers"
	"github.com/zabriskije/sysdeck/internal/systemd"
)

// engine is a fake engine: its images by name, those in use, and what was done to it.
type engine struct {
	mu      sync.Mutex
	byName  map[string]containers.LocalImage
	all     []containers.Image
	inUse   map[string]bool
	busy    int
	pulled  []string
	removed []string
	// pulls is what a pull of a name makes of it.
	pulls map[string]containers.LocalImage
	// broken is the images whose removal fails, and why.
	broken map[string]error
	// base is the images others are built on: each goes only after the one named.
	base map[string]string
	// cache is the build cache's size, cacheErr why it cannot be read.
	cache    int64
	cacheErr error
}

func (e *engine) BuildCache(context.Context) (int64, error) { return e.cache, e.cacheErr }

func (e *engine) RemoveBuildCache(context.Context) (int64, error) {
	if err := e.broken["cache"]; err != nil {
		return 0, err
	}
	freed := e.cache
	e.cache = 0
	return freed, nil
}

func (e *engine) Image(_ context.Context, ref string) (containers.LocalImage, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	img, ok := e.byName[ref]
	if !ok {
		return img, containers.ErrNoImage
	}
	return img, nil
}

func (e *engine) Images(context.Context) ([]containers.Image, error) { return e.all, nil }

func (e *engine) ImagesInUse(context.Context) (map[string]bool, error) {
	out := map[string]bool{}
	for k, v := range e.inUse {
		out[k] = v
	}
	return out, nil
}

func (e *engine) Pull(_ context.Context, name, tag string, _ *containers.Login) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.pulled = append(e.pulled, name+":"+tag)
	for ref, img := range e.pulls {
		if ParseRef(ref).Name()+":"+ParseRef(ref).Tag == name+":"+tag {
			e.byName[ref] = img
		}
	}
	return nil
}

func (e *engine) RemoveImage(_ context.Context, id string, _ bool) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	// The old container is still there for the first tries.
	if e.busy > 0 {
		e.busy--
		return containers.ErrInUse
	}
	if err := e.broken[id]; err != nil {
		return err
	}
	if on := e.base[id]; on != "" && !slices.Contains(e.removed, on) {
		return containers.ErrInUse
	}
	e.removed = append(e.removed, id)
	return nil
}

func (e *engine) removedIDs() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return slices.Clone(e.removed)
}

// remote is a fake registry: each name's digest now, version and refusal, and how often it was
// asked.
type remote struct {
	mu      sync.Mutex
	digest  map[string]string
	version map[string]string
	refuse  map[string]error
	asked   int
	logins  []*containers.Login
}

func (r *remote) Version(_ context.Context, ref Ref, _ *containers.Login) (string, error) {
	return r.version[ref.Name()], nil
}

func (r *remote) Digest(_ context.Context, ref Ref, login *containers.Login) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.asked++
	r.logins = append(r.logins, login)
	if err := r.refuse[ref.Name()]; err != nil {
		return "", err
	}
	d, ok := r.digest[ref.Name()]
	if !ok {
		return "", errors.New("unreachable")
	}
	return d, nil
}

// units is a fake systemd: their states, and the restarts.
type units struct {
	mu        sync.Mutex
	list      []systemd.Unit
	restarted []string
}

func (u *units) Units(context.Context) ([]systemd.Unit, error) { return u.list, nil }

func (u *units) Act(_ context.Context, name string, a systemd.Action) error {
	u.mu.Lock()
	defer u.mu.Unlock()
	if a == systemd.Restart {
		u.restarted = append(u.restarted, name)
	}
	return nil
}

// until waits for the updates w hands over to pass ok.
func until(t *testing.T, w <-chan Updates, ok func(Updates) bool) Updates {
	t.Helper()
	timeout := time.After(2 * time.Second)
	for {
		select {
		case u := <-w:
			if ok(u) {
				return u
			}
		case <-timeout:
			t.Fatal("the updates never got there")
		}
	}
}

func checked(u Updates) bool { return !u.Checked.IsZero() && !u.Checking }

func TestCheckFindsNewerImages(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	e := &engine{byName: map[string]containers.LocalImage{
		"caddy:2":               {ID: "c", Digests: []string{"caddy@sha256:old"}},
		"ghcr.io/me/app:1":      {ID: "a", Digests: []string{"ghcr.io/me/app@sha256:same"}},
		"ghcr.io/me/private:1":  {ID: "m"},
		"quay.io/them/hidden:1": {ID: "h"},
		"postgres:16":           {ID: "p", Digests: []string{"docker.io/library/postgres@sha256:old"}},
		"pinned@sha256:abc":     {ID: "x"},
	}}
	r := &remote{digest: map[string]string{
		"docker.io/library/caddy":    "sha256:new",
		"ghcr.io/me/app":             "sha256:same",
		"docker.io/library/postgres": "sha256:new",
	}, version: map[string]string{
		"docker.io/library/postgres": "16.6",
	}, refuse: map[string]error{
		"ghcr.io/me/private":  &StatusError{Registry: "ghcr.io", Code: http.StatusUnauthorized},
		"quay.io/them/hidden": &StatusError{Registry: "quay.io", Code: http.StatusUnauthorized},
	}}
	images := map[string]string{
		"docker-private.service": "ghcr.io/me/private:1",
		"docker-hidden.service":  "quay.io/them/hidden:1",
		"docker-web.service":     "caddy:2",
		"docker-proxy.service":   "caddy:2",
		"docker-app.service":     "ghcr.io/me/app:1",
		"docker-db.service":      "postgres:16",
		"docker-pinned.service":  "pinned@sha256:abc",
		// Nix builds it.
		"docker-built.service": "caddy:2",
		// Never pulled yet: nothing to compare with.
		"docker-new.service": "redis:7",
		// Its engine is not here.
		"podman-other.service": "caddy:2",
	}
	login := containers.Login{Server: "ghcr.io", Username: "me", Password: "token"}
	m := New(ctx, map[string]Engine{"docker": e}, r, &units{}, images, nil, []string{"docker-built.service"}, []containers.Login{login}, time.Hour)
	u := until(t, m.Watch(ctx), checked)

	want := []string{"docker-db.service", "docker-proxy.service", "docker-web.service"}
	if got := slices.Sorted(func(yield func(string) bool) {
		for k, s := range u.Units {
			if s.Status == "available" && !yield(k) {
				return
			}
		}
	}); !slices.Equal(got, want) {
		t.Errorf("updates for %v, want %v", got, want)
	}
	if v := u.Units["docker-db.service"].Version; v != "16.6" {
		t.Errorf("postgres's version is %q, want 16.6", v)
	}
	if v := u.Units["docker-web.service"].Version; v != "" {
		t.Errorf("caddy says no version, got %q", v)
	}
	// With ghcr.io's login it was refused; quay.io has none.
	wantUnchecked := []Unchecked{
		{Image: "ghcr.io/me/private:1", Error: "the registry refused the login"},
		{Image: "quay.io/them/hidden:1", Error: "the registry needs a login"},
	}
	if !slices.Equal(u.Unchecked, wantUnchecked) {
		t.Errorf("unchecked %v, want %v", u.Unchecked, wantUnchecked)
	}
	// caddy:2 once for both, the app, postgres and the two refused: five.
	if r.asked != 5 {
		t.Errorf("the registry was asked %d times, want 5", r.asked)
	}
	var signed bool
	for _, l := range r.logins {
		if l != nil && *l == login {
			signed = true
		}
	}
	if !signed {
		t.Error("ghcr.io was asked without its login")
	}
}

func TestReason(t *testing.T) {
	for _, c := range []struct {
		err   error
		login bool
		want  string
	}{
		{errNeedsLogin, false, "the registry needs a login"},
		{&StatusError{Code: http.StatusForbidden}, true, "the registry refused the login"},
		{&StatusError{Code: http.StatusNotFound}, false, "the registry has no such image or tag"},
		{&url.Error{Op: "Head", URL: "https://x", Err: &net.DNSError{Err: "no such host", Name: "x"}}, false, "the registry could not be reached"},
		{errors.New("odd"), false, "odd"},
	} {
		if got := reason(c.err, c.login); got != c.want {
			t.Errorf("reason(%v, %v) = %q, want %q", c.err, c.login, got, c.want)
		}
	}
}

func TestUpdatePullsRestartsAndRemovesTheOldImage(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	e := &engine{
		byName: map[string]containers.LocalImage{
			"caddy:2":     {ID: "old", Digests: []string{"caddy@sha256:old"}},
			"postgres:16": {ID: "pg-old", Digests: []string{"postgres@sha256:old"}},
		},
		pulls: map[string]containers.LocalImage{
			"caddy:2":     {ID: "new", Digests: []string{"caddy@sha256:new"}},
			"postgres:16": {ID: "pg-new", Digests: []string{"postgres@sha256:new"}},
		},
		busy: 2,
	}
	r := &remote{digest: map[string]string{"docker.io/library/caddy": "sha256:new", "docker.io/library/postgres": "sha256:new"}}
	sd := &units{list: []systemd.Unit{
		{Name: "docker-web.service", ActiveState: "active"},
		{Name: "docker-db.service", ActiveState: "inactive"},
	}}
	images := map[string]string{"docker-web.service": "caddy:2", "docker-db.service": "postgres:16"}
	m := New(ctx, map[string]Engine{"docker": e}, r, sd, images, nil, nil, nil, time.Hour)
	m.retry = time.Millisecond
	w := m.Watch(ctx)
	until(t, w, checked)

	if err := m.Update("docker-nothing.service"); !errors.Is(err, ErrNoUpdate) {
		t.Errorf("an update with none found: %v, want ErrNoUpdate", err)
	}
	for _, unit := range []string{"docker-web.service", "docker-db.service"} {
		if err := m.Update(unit); err != nil {
			t.Fatal(err)
		}
	}
	until(t, w, func(u Updates) bool { return len(u.Units) == 0 })

	if want := []string{"docker.io/library/caddy:2", "docker.io/library/postgres:16"}; !slices.Equal(slices.Sorted(slices.Values(e.pulled)), want) {
		t.Errorf("pulled %v, want %v", e.pulled, want)
	}
	// The stopped one takes its new image when it next starts.
	if !slices.Equal(sd.restarted, []string{"docker-web.service"}) {
		t.Errorf("restarted %v, want only the running one", sd.restarted)
	}
	deadline := time.Now().Add(time.Second)
	for len(e.removedIDs()) < 2 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if got := slices.Sorted(slices.Values(e.removedIDs())); !slices.Equal(got, []string{"old", "pg-old"}) {
		t.Errorf("removed %v, want the replaced images, once their containers let go", got)
	}
}

func TestPrunableKeepsWhatAContainerNeeds(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	e := &engine{
		byName: map[string]containers.LocalImage{"grafana:11": {ID: "grafana"}},
		all: []containers.Image{
			{ID: "running", Tags: []string{"caddy:2"}, Size: 10},
			{ID: "grafana", Tags: []string{"grafana:11"}, Size: 20},
			{ID: "old", Tags: []string{"nginx:1.25"}, Size: 30},
			{ID: "small", Size: 5},
			{ID: "big", Size: 50},
		},
		inUse: map[string]bool{"running": true},
	}
	// grafana is stopped: its container is gone, but the configuration names its image.
	images := map[string]string{"docker-grafana.service": "grafana:11"}
	m := New(ctx, map[string]Engine{"docker": e}, &remote{}, &units{}, images, nil, nil, nil, time.Hour)

	list, err := m.Prunable(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, p := range list {
		ids = append(ids, p.ID)
	}
	if want := []string{"docker/old", "docker/big", "docker/small"}; !slices.Equal(ids, want) {
		t.Errorf("prunable %v, want %v: named first, then the largest", ids, want)
	}

	// Asked for one in use since, and an unknown one: only what is still prunable goes.
	freed, err := m.Prune(ctx, []string{"docker/old", "docker/running", "nope"})
	if want := "`caddy:2` was not removed: it is still in use"; err == nil || err.Error() != want {
		t.Errorf("said %v, want %q", err, want)
	}
	if freed != 30 || !slices.Equal(e.removedIDs(), []string{"old"}) {
		t.Errorf("freed %d removing %v, want 30 removing old", freed, e.removedIDs())
	}

	e.broken = map[string]error{"big": errors.New("broken"), "small": errors.New("broken")}
	_, err = m.Prune(ctx, []string{"docker/big", "docker/small"})
	if want := "Could not remove 2 untagged images: Docker did not answer"; err == nil || err.Error() != want {
		t.Errorf("said %v, want %q", err, want)
	}

	// One built on another: both go, whichever is first.
	e.broken, e.removed = nil, nil
	e.base = map[string]string{"big": "small"}
	if _, err = m.Prune(ctx, []string{"docker/big", "docker/small"}); err != nil || !slices.Equal(e.removedIDs(), []string{"small", "big"}) {
		t.Errorf("removed %v, %v, want small then big", e.removedIDs(), err)
	}
}

func TestPruneTakesTheBuildCacheWhenToldTo(t *testing.T) {
	ctx := t.Context()
	e := &engine{all: []containers.Image{{ID: "old", Size: 30}}, cache: 100}
	m := New(ctx, map[string]Engine{"docker": e}, &remote{}, &units{}, nil, nil, nil, nil, time.Hour)
	prunable := func() (ids []string) {
		list, err := m.Prunable(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range list {
			ids = append(ids, p.ID)
		}
		return ids
	}
	const cache = "build-cache:docker"

	if got := prunable(); !slices.Equal(got, []string{"docker/old"}) {
		t.Errorf("prunable %v, want the image alone until told to", got)
	}
	if freed, err := m.Prune(ctx, []string{cache}); freed != 0 || err != nil || e.cache != 100 {
		t.Errorf("freed %d, %v, want the cache left until told to", freed, err)
	}

	m.PruneBuildCache(true)
	if got := prunable(); !slices.Equal(got, []string{"docker/old", cache}) {
		t.Errorf("prunable %v, want the image, then the cache", got)
	}
	e.broken = map[string]error{"cache": errors.New("broken")}
	if _, err := m.Prune(ctx, []string{cache}); err == nil || err.Error() != "Could not remove the build cache: Docker did not answer" {
		t.Errorf("said %v, want the build cache named", err)
	}
	e.broken = nil
	if freed, err := m.Prune(ctx, []string{"docker/old", cache}); freed != 130 || err != nil {
		t.Errorf("freed %d, %v, want 130", freed, err)
	}

	// Empty, there is nothing to name; unknown, the images are still listed.
	if got := prunable(); !slices.Equal(got, []string{"docker/old"}) {
		t.Errorf("prunable %v, want no empty cache", got)
	}
	e.cache, e.cacheErr = 100, errors.New("no answer")
	if got := prunable(); !slices.Equal(got, []string{"docker/old"}) {
		t.Errorf("prunable %v, want the images without the cache", got)
	}
}

func TestNotRemovedSaysWhy(t *testing.T) {
	a, b, none := Prunable{Name: "a:1"}, Prunable{Name: "b:1"}, Prunable{}
	for want, e := range map[string]NotRemoved{
		"Could not remove `a:1`, 1 untagged image: disk full":                                         {Failed: []Prunable{a, none}, Reasons: []string{"disk full"}},
		"Could not remove `a:1`, `b:1`: disk full (the other reasons are in `journalctl -u sysdeck`)": {Failed: []Prunable{a, b}, Reasons: []string{"disk full", "denied"}},
		"Could not remove `a:1`: disk full. `b:1` was not removed: it is still in use":                {Failed: []Prunable{a}, Reasons: []string{"disk full"}, InUse: []Prunable{b}},
		"`a:1`, `b:1` were not removed: they are still in use":                                        {InUse: []Prunable{a, b}},
	} {
		if got := e.Error(); got != want {
			t.Errorf("said %q, want %q", got, want)
		}
	}
}

func TestUpdateKeepsTheOldImageWhenToldTo(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	e := &engine{
		byName: map[string]containers.LocalImage{"caddy:2": {ID: "old", Digests: []string{"caddy@sha256:old"}}},
		pulls:  map[string]containers.LocalImage{"caddy:2": {ID: "new", Digests: []string{"caddy@sha256:new"}}},
	}
	r := &remote{digest: map[string]string{"docker.io/library/caddy": "sha256:new"}}
	sd := &units{list: []systemd.Unit{{Name: "docker-web.service", ActiveState: "active"}}}
	m := New(ctx, map[string]Engine{"docker": e}, r, sd, map[string]string{"docker-web.service": "caddy:2"}, nil, nil, nil, time.Hour)
	m.retry = time.Millisecond
	m.KeepReplaced(true)
	w := m.Watch(ctx)
	until(t, w, checked)
	if err := m.Update("docker-web.service"); err != nil {
		t.Fatal(err)
	}
	until(t, w, func(u Updates) bool { return len(u.Units) == 0 })
	time.Sleep(20 * time.Millisecond)
	if got := e.removedIDs(); len(got) != 0 {
		t.Errorf("removed %v, want the replaced image kept", got)
	}
}

func TestPruneWaitsForTheUpdates(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	e := &engine{all: []containers.Image{{ID: "old", Size: 1}}}
	m := New(ctx, map[string]Engine{"docker": e}, &remote{}, &units{}, nil, nil, nil, nil, time.Hour)

	// An update runs: what it pulled is in no container until its restart.
	m.work.RLock()
	done := make(chan struct{})
	go func() {
		_, _ = m.Prune(ctx, []string{"docker/old"})
		close(done)
	}()
	select {
	case <-done:
		t.Error("pruned while an update ran")
	case <-time.After(50 * time.Millisecond):
	}
	m.work.RUnlock()
	<-done
}

// The machine's Podman and alice's have the same images, each its own.
func TestEachContainerGoesToItsOwnEngine(t *testing.T) {
	ctx := t.Context()
	old := containers.LocalImage{ID: "old", Digests: []string{"caddy@sha256:old"}}
	cur := containers.LocalImage{ID: "new", Digests: []string{"caddy@sha256:new"}}
	spare := containers.Image{ID: "spare", Tags: []string{"nginx:1"}, Size: 5}
	root := &engine{byName: map[string]containers.LocalImage{"caddy:2": cur}, all: []containers.Image{{ID: "new"}, spare}}
	alice := &engine{
		byName: map[string]containers.LocalImage{"caddy:2": old},
		pulls:  map[string]containers.LocalImage{"caddy:2": cur},
		all:    []containers.Image{{ID: "old"}, spare},
	}
	r := &remote{digest: map[string]string{"docker.io/library/caddy": "sha256:new"}}
	m := New(ctx, map[string]Engine{"podman": root, "podman:alice": alice}, r, &units{},
		map[string]string{"podman-web.service": "caddy:2", "podman-app.service": "caddy:2"},
		map[string]string{"podman-app.service": "podman:alice"}, nil, nil, time.Hour)
	m.KeepReplaced(true)
	w := m.Watch(ctx)
	u := until(t, w, checked)
	if _, ok := u.Units["podman-app.service"]; !ok || len(u.Units) != 1 {
		t.Fatalf("updates %v, want alice's container's alone", u.Units)
	}

	list, err := m.Prunable(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, p := range list {
		ids = append(ids, p.ID)
	}
	slices.Sort(ids)
	if want := []string{"podman/spare", "podman:alice/spare"}; !slices.Equal(ids, want) {
		t.Fatalf("prunable %v, want %v", ids, want)
	}
	if _, err := m.Prune(ctx, []string{"podman:alice/spare"}); err != nil {
		t.Fatal(err)
	}
	if len(root.removedIDs()) != 0 || !slices.Equal(alice.removedIDs(), []string{"spare"}) {
		t.Errorf("removed %v of root's and %v of alice's, want only alice's spare", root.removedIDs(), alice.removedIDs())
	}

	if err := m.Update("podman-app.service"); err != nil {
		t.Fatal(err)
	}
	until(t, w, func(u Updates) bool { return len(u.Units) == 0 })
	if len(root.pulled) != 0 || len(alice.pulled) != 1 {
		t.Errorf("root pulled %v, alice %v, want alice alone", root.pulled, alice.pulled)
	}
}
