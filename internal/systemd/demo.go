package systemd

import (
	"context"
	"errors"
	"sync"
	"time"
)

// Demo is a made-up set of containers' services, for working where there is no systemd (a Mac):
// `sysdeck -demo`. They change only when acted on, through the states systemd goes through.
type Demo struct {
	ctx      context.Context
	settle   time.Duration
	mu       sync.Mutex
	units    map[string]Unit
	watchers map[chan Change]struct{}
}

// NewDemo makes the services: all running but one that failed. An action is answered after settle
// and done settle later; immich refuses to restart, to show a refusal.
func NewDemo(ctx context.Context, settle time.Duration) *Demo {
	d := &Demo{ctx: ctx, settle: settle, units: map[string]Unit{}, watchers: map[chan Change]struct{}{}}
	for _, u := range []struct{ name, description, active, sub string }{
		{"docker-caddy.service", "Container caddy", "active", "running"},
		{"docker-glance.service", "Container glance", "active", "running"},
		{"docker-grafana.service", "Container grafana", "active", "running"},
		{"docker-immich.service", "Container immich", "active", "running"},
		{"docker-jellyfin.service", "Container jellyfin", "failed", "failed"},
		{"docker-ntfy.service", "Container ntfy", "active", "running"},
		{"docker-uptime-kuma.service", "Container uptime-kuma", "active", "running"},
	} {
		d.units[u.name] = Unit{u.name, u.description, "loaded", u.active, u.sub}
	}
	return d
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
	if name == "docker-immich.service" && a == Restart {
		return errors.New("demo: immich does not restart")
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	u, ok := d.units[name]
	if !ok || !a.Valid() {
		return ErrNoUnit
	}
	if a == Stop {
		d.set(u, "deactivating", "stop-sigterm")
	} else {
		d.set(u, "activating", "start")
	}
	time.AfterFunc(d.settle, func() {
		d.mu.Lock()
		defer d.mu.Unlock()
		if d.ctx.Err() != nil {
			return
		}
		if a == Stop {
			d.set(d.units[name], "inactive", "dead")
		} else {
			d.set(d.units[name], "active", "running")
		}
	})
	return nil
}
