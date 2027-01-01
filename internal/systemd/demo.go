package systemd

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"sync"
	"time"
)

// Demo is a made-up set of containers' services, for working where there is no systemd (a Mac):
// `nixdeck -demo`. They change only when acted on, through the states systemd goes through.
type Demo struct {
	ctx      context.Context
	settle   time.Duration
	mu       sync.Mutex
	units    map[string]Unit
	watchers map[chan Change]struct{}
}

// DemoGroup is a group of the demo, as a user writes one: its target, and its containers'
// services, all running.
const DemoGroup = "gitea.target"

// demoComposeGroup is the demo's group also as compose2nix writes one.
const demoComposeGroup = "docker-compose-paperless-root.target"

// demoRequires is each service's that need others (dependsOn), as systemd binds them: one starts
// with those it needs, and stops and restarts with them.
var demoRequires = map[string][]string{
	"docker-gitea.service":         {"docker-gitea-db.service"},
	"docker-jellyfin.service":      {"docker-caddy.service"},
	"docker-paperless-web.service": {"docker-paperless-db.service", "docker-paperless-redis.service"},
}

// DemoGroups are the demo's groups, by target.
func DemoGroups() []string { return slices.Sorted(maps.Keys(demoGroups)) }

// demoGroups is the services attached to each target.
var demoGroups = map[string][]string{
	DemoGroup:        {"docker-gitea-db.service", "docker-gitea.service"},
	demoComposeGroup: {"docker-paperless-db.service", "docker-paperless-redis.service", "docker-paperless-web.service"},
}

// refusesRestart are the services that refuse to restart, to show refusals, several at once.
var refusesRestart = map[string]bool{
	"docker-immich.service":   true,
	"docker-jellyfin.service": true,
	"docker-ntfy.service":     true,
}

// NewDemo makes the services: all running but one that failed. An action is answered after settle
// and done settle later; some refuse to restart (refusesRestart). ntfy's description is written by
// hand, the others are the one NixOS gives.
func NewDemo(ctx context.Context, settle time.Duration) *Demo {
	d := &Demo{ctx: ctx, settle: settle, units: map[string]Unit{}, watchers: map[chan Change]struct{}{}}
	for _, u := range []struct{ name, description, active, sub string }{
		{"docker-caddy.service", "Container caddy", "active", "running"},
		{"docker-gitea.service", "Container gitea", "active", "running"},
		{"docker-gitea-db.service", "Container gitea-db", "active", "running"},
		{"docker-glance.service", "Container glance", "active", "running"},
		{"docker-grafana.service", "Container grafana", "active", "running"},
		{"docker-immich.service", "Container immich", "active", "running"},
		{"docker-jellyfin.service", "Container jellyfin", "failed", "failed"},
		{"docker-ntfy.service", "Push notifications", "active", "running"},
		{"docker-paperless-db.service", "Container paperless-db", "active", "running"},
		{"docker-paperless-redis.service", "Container paperless-redis", "active", "running"},
		{"docker-paperless-web.service", "Container paperless-web", "active", "running"},
		{"docker-uptime-kuma.service", "Container uptime-kuma", "active", "running"},
		{"docker-vaultwarden.service", "Container vaultwarden", "active", "running"},
	} {
		d.units[u.name] = Unit{u.name, u.description, "loaded", u.active, u.sub, demoRequires[u.name]}
	}
	return d
}

// touched is the services an action on name reaches, as systemd's: a target's on all its
// services; a start also on those they need, a stop or restart also on those needing them that
// run.
func (d *Demo) touched(name string, a Action) []string {
	seen := map[string]bool{}
	var walk func(string)
	walk = func(n string) {
		if seen[n] {
			return
		}
		seen[n] = true
		if a == Start {
			for _, r := range demoRequires[n] {
				walk(r)
			}
			return
		}
		for other, needs := range demoRequires {
			if slices.Contains(needs, n) && d.units[other].ActiveState == "active" {
				walk(other)
			}
		}
	}
	if members, ok := demoGroups[name]; ok {
		for _, m := range members {
			walk(m)
		}
	} else {
		walk(name)
	}
	return slices.Sorted(maps.Keys(seen))
}

func (d *Demo) Units(context.Context) ([]Unit, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	units := make([]Unit, 0, len(d.units))
	for _, u := range d.units {
		units = append(units, u)
	}
	sortUnits(units)
	return units, nil
}

func (d *Demo) Watch(ctx context.Context) (<-chan Change, error) {
	ch := make(chan Change, 16)
	d.mu.Lock()
	d.watchers[ch] = struct{}{}
	d.mu.Unlock()
	go func() {
		<-ctx.Done()
		d.mu.Lock()
		delete(d.watchers, ch)
		d.mu.Unlock()
		close(ch)
	}()
	return ch, nil
}

// set changes a service's state and tells the watchers. d.mu is held.
func (d *Demo) set(u Unit, active, sub string) {
	u.ActiveState, u.SubState = active, sub
	d.units[u.Name] = u
	for ch := range d.watchers {
		select {
		case ch <- Change{Unit: u}:
		default: // a watcher that does not keep up misses a step, not the demo
		}
	}
}

func (d *Demo) Act(ctx context.Context, name string, a Action) error {
	select {
	case <-time.After(d.settle):
	case <-ctx.Done():
		return ctx.Err()
	}
	if a == Restart && refusesRestart[name] {
		return fmt.Errorf("demo: %s does not restart", DisplayName(name))
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	_, unit := d.units[name]
	_, group := demoGroups[name]
	if (!unit && !group) || !a.Valid() {
		return ErrNoUnit
	}
	var acted []string
	for _, n := range d.touched(name, a) {
		u := d.units[n]
		switch {
		case a == Stop && u.ActiveState == "active":
			d.set(u, "deactivating", "stop-sigterm")
		case a == Start && u.ActiveState == "active":
			continue
		case a == Stop:
			continue
		default:
			d.set(u, "activating", "start")
		}
		acted = append(acted, n)
	}
	time.AfterFunc(d.settle, func() {
		d.mu.Lock()
		defer d.mu.Unlock()
		if d.ctx.Err() != nil {
			return
		}
		for _, n := range acted {
			if a == Stop {
				d.set(d.units[n], "inactive", "dead")
			} else {
				d.set(d.units[n], "active", "running")
			}
		}
	})
	return nil
}
