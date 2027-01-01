package metrics

import (
	"context"
	"maps"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/zabriskije/nixdeck/internal/containers"
	"github.com/zabriskije/nixdeck/internal/systemd"
)

const (
	gib = 1 << 30
	mib = 1 << 20
)

// Demo makes up readings for the services units lists, for working where there is nothing to
// measure (a Mac): `nixdeck -demo`.
type Demo struct {
	units  systemd.Manager
	booted time.Time

	mu     sync.Mutex
	levels map[string]*level
	// started is when each running service started.
	started map[string]time.Time
	temp    float64
	sample  Sample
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

// demoPorts is the ports the demo's containers publish, while running: none, one, two, and more
// than two in a group.
var demoPorts = map[string][]containers.Port{
	"docker-caddy.service":           {{Port: 80, Proto: "tcp"}, {Port: 443, Proto: "tcp"}, {Port: 443, Proto: "udp"}},
	"docker-gitea.service":           {{Port: 22, Proto: "tcp"}, {Port: 3000, Proto: "tcp"}},
	"docker-glance.service":          {{Port: 8280, Proto: "tcp"}},
	"docker-grafana.service":         {{Port: 3001, Proto: "tcp"}},
	"docker-immich.service":          {{Port: 2283, Proto: "tcp"}},
	"docker-ntfy.service":            {{Port: 8090, Proto: "tcp"}},
	"docker-paperless-db.service":    {{Port: 5432, Proto: "tcp"}},
	"docker-paperless-redis.service": {{Port: 6379, Proto: "tcp"}},
	"docker-paperless-web.service":   {{Port: 8000, Proto: "tcp"}},
	"docker-uptime-kuma.service":     {{Port: 3002, Proto: "tcp"}},
	"docker-vaultwarden.service":     {{Port: 8222, Proto: "tcp"}},
}

// demoUptime is how long some of the demo's containers have run at its start, each in the middle
// of what it shows: a minute or minutes, an hour or hours, a day or days. The others started with
// the machine.
var demoUptime = map[string]time.Duration{
	"docker-ntfy.service":          90 * time.Second,
	"docker-glance.service":        12*time.Minute + 30*time.Second,
	"docker-vaultwarden.service":   45*time.Minute + 30*time.Second,
	"docker-uptime-kuma.service":   90 * time.Minute,
	"docker-immich.service":        5*time.Hour + 30*time.Minute,
	"docker-grafana.service":       23*time.Hour + 30*time.Minute,
	"docker-paperless-web.service": 36 * time.Hour,
	"docker-gitea.service":         60 * time.Hour,
}

// demoNetworks is the networks of the demo's containers not on the default one.
var demoNetworks = map[string][]string{
	"docker-caddy.service":           {"bridge", "proxy"},
	"docker-gitea.service":           {"gitea", "proxy"},
	"docker-gitea-db.service":        {"gitea"},
	"docker-paperless-db.service":    {"paperless"},
	"docker-paperless-redis.service": {"paperless"},
	"docker-paperless-web.service":   {"paperless", "proxy"},
}

// level is where one service's numbers wander around.
type level struct {
	cpu, memory, disk, net float64
}

// NewDemo makes up readings of the services units lists.
func NewDemo(units systemd.Manager) *Demo {
	return &Demo{units: units, booted: time.Now().Add(-76 * time.Hour), levels: map[string]*level{}, started: map[string]time.Time{}, temp: 43}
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

func (d *Demo) Sample(ctx context.Context) (Sample, error) {
	if err := d.step(ctx); err != nil {
		return Sample{}, err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.silent == "" {
		return d.sample, nil
	}
	s := newSample()
	s.System, s.Containers, s.States = d.sample.System, d.sample.Containers, d.sample.States
	for name, u := range d.sample.Units {
		if strings.HasPrefix(name, "docker-") {
			s.Unmeasured[name] = "engine"
		} else {
			s.Units[name] = u
		}
	}
	// The stopped ones too: they have no numbers either way.
	units := slices.Collect(maps.Keys(s.Unmeasured))
	for name := range s.States {
		if strings.HasPrefix(name, "docker-") {
			units = append(units, name)
		}
	}
	slices.Sort(units)
	for name, h := range d.sample.Health {
		if !strings.HasPrefix(name, "docker-") {
			s.Health[name] = h
		}
	}
	p := containers.Problem{Engine: "docker", Socket: "/run/docker.sock", Units: units, Why: d.silent}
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
		if d.step(ctx) != nil {
			continue
		}
		d.mu.Lock()
		points = append(points, PointOf(now.Add(-time.Duration(i)*interval), d.sample))
		d.mu.Unlock()
	}
	return points
}

// step moves every running service's numbers a little and adds them up.
func (d *Demo) step(ctx context.Context) error {
	units, err := d.units.Units(ctx)
	if err != nil {
		return err
	}
	d.mu.Lock()
	defer d.mu.Unlock()

	s := newSample()
	s.System = System{
		Usage:       Usage{CPU: 3, Memory: 2 * gib, Disk: &IO{}, Net: &IO{}},
		MemoryTotal: 32 * gib,
		DiskUsed:    1100 * gib,
		DiskTotal:   1863 * gib,
	}
	s.Containers = Containers{Usage: Usage{Disk: &IO{}, Net: &IO{}}}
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
			delete(d.started, u.Name)
			continue
		}
		// Those running at the first reading started as demoUptime says, else with the machine;
		// the others as they do.
		if _, ok := d.started[u.Name]; !ok {
			d.started[u.Name] = time.Now()
			if d.sample.Units == nil {
				d.started[u.Name] = d.booted.Add(2 * time.Minute)
				if up, ok := demoUptime[u.Name]; ok {
					d.started[u.Name] = time.Now().Add(-up)
				}
			}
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
		c := containers.Container{Ports: demoPorts[u.Name], Networks: demoNetworks[u.Name], Started: d.started[u.Name]}
		if c.Networks == nil {
			c.Networks = []string{"bridge"}
		}
		if h, ok := demoHealth[u.Name]; ok {
			c.Health = &h
		}
		s.describe(u.Name, c)
	}
	d.sample = s
	return nil
}

// wander moves v by up to step either way, kept within [low, high].
func wander(v, step, low, high float64) float64 {
	return min(high, max(low, v+(rand.Float64()*2-1)*step))
}
