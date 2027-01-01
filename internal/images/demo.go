package images

import (
	"context"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/zabriskije/nixdeck/internal/systemd"
	"github.com/zabriskije/nixdeck/internal/watch"
)

// Demo makes up the images: a few containers with an update, and a few images to prune, which
// change only when acted on (`nixdeck -demo`).
type Demo struct {
	ctx   context.Context
	units Units
	// took is how long a check or an update takes.
	took time.Duration

	mu sync.Mutex
	// keep leaves the image an update replaced, untagged, to prune.
	keep bool
	// cache has a prune take the build cache too, cached its size.
	cache  bool
	cached int64
	// newer is the containers with an update.
	newer    map[string]State
	updates  Updates
	prunable []Prunable
	watched  watch.Latest[Updates]
}

// NewDemo starts with a check done an hour ago.
func NewDemo(ctx context.Context, units Units, took time.Duration) *Demo {
	d := &Demo{
		ctx: ctx, units: units, took: took, cached: 1200 << 20,
		newer: map[string]State{
			"docker-caddy.service": {Status: "available", Image: "caddy:2", Version: "2.10.2"},
			// An image that says no version.
			"docker-grafana.service":       {Status: "available", Image: "grafana/grafana:latest"},
			"docker-paperless-web.service": {Status: "available", Image: "ghcr.io/paperless-ngx/paperless-ngx:latest", Version: "2.20.3"},
		},
		prunable: []Prunable{
			{ID: "sha256:3f1d2a9c8b7e6d5f4a3b2c1d0e9f8a7b6c5d4e3f2a1b0c9d8e7f6a5b4c3d2e1f", Engine: "docker", Name: "postgres:15", Size: 412 << 20},
			{ID: "sha256:8a7b6c5d4e3f2a1b0c9d8e7f6a5b4c3d2e1f3f1d2a9c8b7e6d5f4a3b2c1d0e9f", Engine: "docker", Name: "nginx:1.25", Size: 187 << 20},
			{ID: "sha256:c9d8e7f6a5b4c3d2e1f3f1d2a9c8b7e6d5f4a3b2c1d0e9f8a7b6c5d4e3f2a1b0", Engine: "docker", Size: 96 << 20},
			{ID: "sha256:e1f3f1d2a9c8b7e6d5f4a3b2c1d0e9f8a7b6c5d4e3f2a1b0c9d8e7f6a5b4c3d2", Engine: "docker", Size: 54 << 20},
		},
	}
	d.updates = Updates{Checked: time.Now().Add(-time.Hour), Units: maps.Clone(d.newer)}
	d.watched.Publish(d.updates)
	return d
}

// demoUnchecked is an image whose registry refuses the login: a check asked for finds it, not the
// first one, so no warning greets the page.
var demoUnchecked = []Unchecked{{Image: "ghcr.io/immich-app/immich-server:release", Error: "the registry refused the login"}}

func (d *Demo) Watch(ctx context.Context) <-chan Updates {
	return d.watched.Watch(ctx)
}

func (d *Demo) Check() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.updates.Checking {
		return
	}
	d.updates.Checking = true
	d.publish()
	time.AfterFunc(d.took, func() {
		d.mu.Lock()
		defer d.mu.Unlock()
		units := maps.Clone(d.newer)
		for unit, s := range d.updates.Units {
			if s.Status == "updating" {
				units[unit] = s
			}
		}
		d.updates = Updates{Checked: time.Now(), Units: units, Unchecked: demoUnchecked}
		d.publish()
	})
}

func (d *Demo) Update(unit string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if s, ok := d.updates.Units[unit]; !ok || s.Status == "updating" {
		return ErrNoUpdate
	}
	s := d.newer[unit]
	s.Status = "updating"
	d.updates.Units = with(d.updates.Units, unit, s)
	d.publish()
	time.AfterFunc(d.took, func() {
		// caddy's always fails, to show an update that failed.
		if unit == "docker-caddy.service" {
			d.mu.Lock()
			defer d.mu.Unlock()
			s.Status, s.Error = "failed", "the registry refused the pull"
			d.updates.Units = with(d.updates.Units, unit, s)
			d.publish()
			return
		}
		list, _ := d.units.Units(d.ctx)
		for _, u := range list {
			if u.Name == unit && u.ActiveState == "active" {
				// The update is through once systemd has the restart, as in New.
				go func() { _ = d.units.Act(d.ctx, unit, systemd.Restart) }()
			}
		}
		d.mu.Lock()
		defer d.mu.Unlock()
		if d.keep {
			d.prunable = append(d.prunable, Prunable{ID: "sha256:replaced-" + unit, Engine: "docker", Size: 120 << 20})
		}
		delete(d.newer, unit)
		d.updates.Units = without(d.updates.Units, unit)
		d.publish()
	})
	return nil
}

func (d *Demo) Prunable(context.Context) ([]Prunable, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	list := slices.Clone(d.prunable)
	if d.cache && d.cached > 0 {
		list = append(list, buildCache("docker", d.cached))
	}
	sortPrunable(list)
	return list, nil
}

func (d *Demo) PruneBuildCache(on bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.cache = on
}

func (d *Demo) KeepReplaced(keep bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.keep = keep
}

// Prune never removes postgres:15, to show an image that could not be removed.
func (d *Demo) Prune(_ context.Context, ids []string) (int64, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	var freed int64
	var failed []Prunable
	d.prunable = slices.DeleteFunc(d.prunable, func(p Prunable) bool {
		if !slices.Contains(ids, p.ID) {
			return false
		}
		if p.Name == "postgres:15" {
			failed = append(failed, p)
			return false
		}
		freed += p.Size
		return true
	})
	if d.cache && slices.Contains(ids, buildCache("docker", 0).ID) {
		freed += d.cached
		d.cached = 0
	}
	if failed != nil {
		return freed, &NotRemoved{Failed: failed, Reasons: []string{"read-only file system"}}
	}
	return freed, nil
}

// publish hands the updates to the watchers; with mu held.
func (d *Demo) publish() {
	d.watched.Publish(d.updates)
}
