package metrics

import (
	"context"
	"math/rand/v2"
	"strings"
	"sync"
	"time"

	"github.com/zabriskije/sysdeck/internal/containers"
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
	sample Sample
	// silent is why Docker does not answer, when it is made not to ("stopped", "denied", "failed").
	silent string
}

// Silence makes Docker not answer, for why ("stopped", "denied" or "failed"): its containers get
// no numbers.
func (d *Demo) Silence(why string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.silent = why
}

// demoHealth is the health checks of the demo's containers that have one, while running.
var demoHealth = map[string]containers.Health{
	"docker-caddy.service":        {Status: "healthy"},
	"docker-gitea-db.service":     {Status: "healthy"},
	"docker-ntfy.service":         {Status: "starting"},
	"docker-paperless-db.service": {Status: "healthy"},
	"docker-vaultwarden.service": {
		Status: "unhealthy",
		Output: "curl: (7) Failed to connect to localhost port 80 after 0 ms: Couldn't connect to server",
	},
}

// level is where one service's numbers wander around.
type level struct {
	cpu, memory, disk, net float64
}

// NewDemo takes a reading every interval until ctx ends.
func NewDemo(ctx context.Context, units systemd.Manager, interval time.Duration) *Demo {
	d := &Demo{units: units, booted: time.Now().Add(-76 * time.Hour), levels: map[string]*level{}, temp: 43}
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
	if d.silent == "" {
		return d.sample, nil
	}
	s := d.sample
	s.Units, s.Unmeasured, s.Health = map[string]Usage{}, map[string]string{}, map[string]containers.Health{}
	for name, u := range d.sample.Units {
		if strings.HasPrefix(name, "docker-") {
			s.Unmeasured[name] = "engine"
		} else {
			s.Units[name] = u
		}
	}
	for name, h := range d.sample.Health {
		if !strings.HasPrefix(name, "docker-") {
			s.Health[name] = h
		}
	}
	p := containers.Problem{Engine: "docker", Socket: "/run/docker.sock", Why: d.silent}
	if d.silent == "failed" {
		p.Error = "unexpected EOF"
	}
	s.Engines = []containers.Problem{p}
	return s, nil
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
		Health:     map[string]containers.Health{},
	}
	d.temp = wander(d.temp, 0.3, 38, 60)
	temp := d.temp
	s.System.Temp = &temp
	limit := 100.0
	s.System.TempLimit = &limit

	s.Containers.Total = len(units)
	// Each running service's share of what the machine has left, so the totals stay within it
	// however many run.
	running := 0
	for _, u := range units {
		if u.ActiveState == "active" {
			running++
		}
	}
	cpuMost, memoryMost := 25.0, 4000.0
	if running > 0 {
		cpuMost = min(cpuMost, 90/float64(running))
		memoryMost = min(memoryMost, 28*1024/float64(running))
	}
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
		l.cpu = wander(l.cpu, 0.4, 0.05, cpuMost)
		l.memory = wander(l.memory, 8, 20, memoryMost)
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
		if h, ok := demoHealth[u.Name]; ok {
			s.Health[u.Name] = h
		}
	}
	d.sample = s
}

// wander moves v by up to step either way, kept within [low, high].
func wander(v, step, low, high float64) float64 {
	return min(high, max(low, v+(rand.Float64()*2-1)*step))
}
