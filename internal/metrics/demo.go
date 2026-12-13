package metrics

import (
	"context"
	"math/rand/v2"
	"sync"
	"time"

	"github.com/zabriskije/sysdeck/internal/systemd"
)

const (
	gib = 1 << 30
	mib = 1 << 20
)

// Demo makes up readings for the services units lists, for working where there is nothing to
// measure (a Mac): `sysdeck -demo`.
type Demo struct {
	units  systemd.Manager
	booted time.Time

	mu     sync.Mutex
	levels map[string]*level
	temp   float64
	load   float64
	sample Sample
}

// level is where one service's numbers wander around.
type level struct {
	cpu, memory, disk, net float64
}

// NewDemo takes a reading every interval until ctx ends.
func NewDemo(ctx context.Context, units systemd.Manager, interval time.Duration) *Demo {
	d := &Demo{units: units, booted: time.Now().Add(-76 * time.Hour), levels: map[string]*level{}, temp: 43, load: 1.2}
	d.step(ctx)
	go func() {
		tick := time.NewTicker(interval)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				d.step(ctx)
			}
		}
	}()
	return d
}

func (d *Demo) Info(context.Context) (Info, error) {
	return Info{
		Hostname:   "nixos",
		OS:         "NixOS 26.11",
		Kernel:     "6.18.67",
		CPU:        "AMD Ryzen 7 5700G",
		Cores:      8,
		Threads:    16,
		GPU:        "AMD Radeon Vega 8",
		Boot:       d.booted,
		Generation: 142,
		Rebuilt:    d.booted.Add(-26 * time.Hour),
		Nixpkgs:    d.booted.Add(-3 * 24 * time.Hour),
	}, nil
}

func (d *Demo) Sample(context.Context) (Sample, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.sample, nil
}

// Past makes up the points of the last span, one every interval, oldest first.
func (d *Demo) Past(ctx context.Context, span, interval time.Duration) []Point {
	now := time.Now()
	n := int(span / interval)
	points := make([]Point, 0, n)
	for i := n; i > 0; i-- {
		d.step(ctx)
		d.mu.Lock()
		points = append(points, PointOf(now.Add(-time.Duration(i)*interval), d.sample))
		d.mu.Unlock()
	}
	return points
}

// step moves every running service's numbers a little and adds them up.
func (d *Demo) step(ctx context.Context) {
	units, err := d.units.Units(ctx)
	if err != nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()

	s := Sample{
		System: System{
			Usage:       Usage{CPU: 3, Memory: 2 * gib, Disk: &IO{}, Net: &IO{}},
			MemoryTotal: 32 * gib,
			DiskUsed:    1100 * gib,
			DiskTotal:   1863 * gib,
		},
		Containers: Containers{Usage: Usage{Disk: &IO{}, Net: &IO{}}},
		Units:      map[string]Usage{},
		States:     map[string]string{},
	}
	d.temp = wander(d.temp, 0.3, 38, 60)
	temp := d.temp
	s.System.Temp = &temp
	d.load = wander(d.load, 0.1, 0.1, 6)
	load := d.load
	s.System.Load = &load

	s.Containers.Total = len(units)
	for _, u := range units {
		if u.ActiveState != "active" {
			s.States[u.Name] = u.ActiveState
			continue
		}
		l := d.levels[u.Name]
		if l == nil {
			l = &level{cpu: rand.Float64() * 6, memory: 50 + rand.Float64()*900, disk: rand.Float64() * 2, net: rand.Float64() * 3}
			d.levels[u.Name] = l
		}
		l.cpu = wander(l.cpu, 0.4, 0.05, 25)
		l.memory = wander(l.memory, 8, 20, 4000)
		l.disk = wander(l.disk, 0.3, 0, 40)
		l.net = wander(l.net, 0.5, 0, 60)

		use := Usage{
			CPU:    l.cpu,
			Memory: uint64(l.memory * mib),
			Disk:   &IO{In: l.disk * mib * 0.7, Out: l.disk * mib * 0.3},
			Net:    &IO{In: l.net * mib * 0.6, Out: l.net * mib * 0.4},
		}
		s.Units[u.Name] = use
		add(&s.System.Usage, use)
		s.Containers.Running++
		add(&s.Containers.Usage, use)
	}
	d.sample = s
}

// wander moves v by up to step either way, kept within [low, high].
func wander(v, step, low, high float64) float64 {
	return min(high, max(low, v+(rand.Float64()*2-1)*step))
}
