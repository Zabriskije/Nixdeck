package systemd

import (
	"context"
	"math/rand/v2"
	"sync"
	"time"
)

// Demo is a made-up set of services that change by themselves, for working where there is no
// systemd (a Mac): `sysdeck -demo`.
type Demo struct {
	mu       sync.Mutex
	units    map[string]Unit
	watchers map[chan Change]struct{}
}

// NewDemo makes the services and, until ctx ends, changes one of them every interval.
func NewDemo(ctx context.Context, interval time.Duration) *Demo {
	d := &Demo{units: map[string]Unit{}, watchers: map[chan Change]struct{}{}}
	for _, u := range []Unit{
		{Name: "cockpit.service", Description: "Cockpit Web Service"},
		{Name: "docker.service", Description: "Docker Application Container Engine"},
		{Name: "docker-caddy.service", Description: "Container caddy"},
		{Name: "docker-glance.service", Description: "Container glance"},
		{Name: "docker-plex-server.service", Description: "Container plex-server"},
		{Name: "docker-sillytavern.service", Description: "Container sillytavern"},
		{Name: "docker-yapper.service", Description: "Container yapper"},
		{Name: "minidlna.service", Description: "MiniDLNA Server"},
		{Name: "nfs-server.service", Description: "NFS server and services"},
		{Name: "nix-daemon.service", Description: "Nix Daemon"},
		{Name: "sshd.service", Description: "SSH Daemon"},
	} {
		u.LoadState, u.ActiveState, u.SubState = "loaded", "active", "running"
		d.units[u.Name] = u
	}
	go func() {
		tick := time.NewTicker(interval)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				d.step()
			}
		}
	}()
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

// step finishes the stops and starts under way, a start failing now and then, and begins one
// more on a service picked at random.
func (d *Demo) step() {
	d.mu.Lock()
	defer d.mu.Unlock()
	var settled []string
	for name, u := range d.units {
		switch u.ActiveState {
		case "deactivating":
			d.set(u, "inactive", "dead")
		case "activating":
			if rand.IntN(5) == 0 {
				d.set(u, "failed", "failed")
			} else {
				d.set(u, "active", "running")
			}
		default:
			settled = append(settled, name)
		}
	}
	if len(settled) == 0 {
		return
	}
	u := d.units[settled[rand.IntN(len(settled))]]
	if u.ActiveState == "active" {
		d.set(u, "deactivating", "stop-sigterm")
	} else {
		d.set(u, "activating", "start")
	}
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
