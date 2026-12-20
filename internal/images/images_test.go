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
	// broken is the images whose removal fails.
	broken map[string]bool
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
	if e.broken[id] {
		return errors.New("broken")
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
	m := New(ctx, map[string]Engine{"docker": e}, r, &units{}, images, []string{"docker-built.service"}, []containers.Login{login}, time.Hour)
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
		{Image: "ghcr.io/me/private:1", Error: "login refused"},
		{Image: "quay.io/them/hidden:1", Error: "needs a login"},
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
		{errNeedsLogin, false, "needs a login"},
		{&StatusError{Code: http.StatusForbidden}, true, "login refused"},
		{&StatusError{Code: http.StatusNotFound}, false, "not found"},
		{&url.Error{Op: "Head", URL: "https://x", Err: &net.DNSError{Err: "no such host", Name: "x"}}, false, "registry not reachable"},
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
	m := New(ctx, map[string]Engine{"docker": e}, r, sd, images, nil, nil, time.Hour)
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
	m := New(ctx, map[string]Engine{"docker": e}, &remote{}, &units{}, images, nil, nil, time.Hour)

	list, err := m.Prunable(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, p := range list {
		ids = append(ids, p.ID)
	}
	if want := []string{"old", "big", "small"}; !slices.Equal(ids, want) {
		t.Errorf("prunable %v, want %v: named first, then the largest", ids, want)
	}

	// Asked for one in use since, and an unknown one: only what is still prunable goes.
	freed, err := m.Prune(ctx, []string{"old", "running", "nope"})
	if err != nil {
		t.Fatal(err)
	}
	if freed != 30 || !slices.Equal(e.removedIDs(), []string{"old"}) {
		t.Errorf("freed %d removing %v, want 30 removing old", freed, e.removedIDs())
	}

	// Those it could not remove are named, those without a name counted.
	e.broken = map[string]bool{"big": true, "small": true}
	_, err = m.Prune(ctx, []string{"big", "small"})
	nr, ok := errors.AsType[*NotRemoved](err)
	if !ok || len(nr.Images) != 2 {
		t.Fatalf("prune with two broken: %v, want both not removed", err)
	}
	if want := "could not remove 2 untagged images"; nr.Error() != want {
		t.Errorf("said %q, want %q", nr.Error(), want)
	}
	named := NotRemoved{Images: []Prunable{{Name: "nginx:1.25"}, {}}}
	if want := "could not remove `nginx:1.25`, 1 untagged image"; named.Error() != want {
		t.Errorf("said %q, want %q", named.Error(), want)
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
	m := New(ctx, map[string]Engine{"docker": e}, r, sd, map[string]string{"docker-web.service": "caddy:2"}, nil, nil, time.Hour)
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
	m := New(ctx, map[string]Engine{"docker": e}, &remote{}, &units{}, nil, nil, nil, time.Hour)

	// An update runs: what it pulled is in no container until its restart.
	m.work.RLock()
	done := make(chan struct{})
	go func() {
		_, _ = m.Prune(ctx, []string{"old"})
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
