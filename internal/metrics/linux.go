package metrics

import (
	"context"
	"io/fs"
	"log/slog"
	"path"
	"sync"
	"time"

	"github.com/zabriskije/sysdeck/internal/containers"
	"github.com/zabriskije/sysdeck/internal/systemd"
)

// unitLister is the part of systemd.Manager that measuring needs.
type unitLister interface {
	Units(ctx context.Context) ([]systemd.Unit, error)
}

// Linux measures the machine: the kernel's files under root ("/" outside the tests), the
// services' cgroups, and the container engines for which cgroup is whose container.
type Linux struct {
	root    fs.FS
	units   unitLister
	engines containers.Lister
	space   func() (used, total uint64, err error)
	threads int
	// gpu is read once: naming it reads the whole PCI database, and cards stay while running.
	gpu string

	mu     sync.Mutex
	sample Sample
	last   *snapshot
	// failing holds what could not be read last time, so the log says when that starts and ends.
	failing map[string]bool
	// sensed is set once the first reading has said whether there are temperature sensors.
	sensed bool
}

// snapshot is the totals of one reading, which the next one turns into rates. A nil counter
// could not be read.
type snapshot struct {
	at                time.Time
	cpuTotal, cpuIdle uint64
	disk, net         *counter
	units             map[string]totals
}

// totals is what one service had used when read.
type totals struct {
	// cpu in microseconds.
	cpu       uint64
	disk, net *counter
}

// NewLinux takes a reading every interval until ctx ends.
func NewLinux(ctx context.Context, root fs.FS, units unitLister, engines containers.Lister, interval time.Duration) *Linux {
	l := newLinux(root, units, engines)
	l.step(ctx, time.Now())
	go func() {
		tick := time.NewTicker(interval)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-tick.C:
				l.step(ctx, now)
			}
		}
	}()
	return l
}

func newLinux(root fs.FS, units unitLister, engines containers.Lister) *Linux {
	return &Linux{
		root:    root,
		units:   units,
		engines: engines,
		space:   func() (uint64, uint64, error) { return diskSpace("/") },
		threads: threads(root),
		gpu:     gpus(root),
		failing: map[string]bool{},
	}
}

// note logs when reading what starts or stops failing, once each time.
func (l *Linux) note(what string, ok bool) {
	switch {
	case !ok && !l.failing[what]:
		slog.Warn("could not read " + what)
	case ok && l.failing[what]:
		slog.Info("reading " + what + " again")
	}
	l.failing[what] = !ok
}

// readable is c when ok, nil otherwise.
func readable(c counter, ok bool) *counter {
	if !ok {
		return nil
	}
	return &c
}

func (l *Linux) Info(context.Context) (Info, error) {
	return info(l.root, l.gpu), nil
}

func (l *Linux) Sample(context.Context) (Sample, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.sample, nil
}

// step reads everything and turns it into a Sample against the previous reading.
func (l *Linux) step(ctx context.Context, now time.Time) {
	units, err := l.units.Units(ctx)
	if err != nil {
		return
	}
	// The containers of the engines that answer: without them a container's service holds only
	// the engine's client, whose numbers would pass for the container's.
	list, enginesErr := l.engines.List(ctx)
	byUnit := map[string]containers.Container{}
	for _, c := range list {
		byUnit[c.Unit] = c
	}
	cgroups := groups(l.root)

	l.mu.Lock()
	defer l.mu.Unlock()
	prev := l.last
	snap := &snapshot{at: now, units: map[string]totals{}}
	snap.cpuTotal, snap.cpuIdle = cpuTimes(l.root)
	snap.disk = readable(disks(l.root))
	snap.net = readable(network(l.root, "proc/net/dev", true))
	elapsed := 0.0
	if prev != nil {
		elapsed = now.Sub(prev.at).Seconds()
	}

	s := Sample{Units: map[string]Usage{}, Unmeasured: map[string]string{}, States: map[string]string{}, Health: map[string]containers.Health{}}
	s.Engines = containers.Problems(enginesErr)
	sys := &s.System
	var spaceErr error
	sys.Memory, sys.MemoryTotal = memory(l.root)
	sys.DiskUsed, sys.DiskTotal, spaceErr = l.space()
	sys.Temp, sys.TempLimit = hottest(l.root)
	l.note("the processors' time (/proc/stat)", snap.cpuTotal > 0)
	l.note("the memory (/proc/meminfo)", sys.MemoryTotal > 0)
	l.note("the disk space", spaceErr == nil)
	l.note("the disks (/proc/diskstats)", snap.disk != nil)
	l.note("the network (/proc/net/dev)", snap.net != nil)
	l.note("the containers from Docker or Podman", enginesErr == nil)
	if !l.sensed {
		l.sensed = true
		if sys.Temp == nil {
			slog.Info("no temperature sensors: the temperature is not shown")
		}
	}

	// The CPU and the flows are rates: the first reading after one that failed has none yet.
	if prev != nil && prev.cpuTotal > 0 && snap.cpuTotal > prev.cpuTotal {
		busy := grown(snap.cpuTotal, prev.cpuTotal) - grown(snap.cpuIdle, prev.cpuIdle)
		sys.CPU = 100 * busy / grown(snap.cpuTotal, prev.cpuTotal)
	} else {
		sys.Unknown = append(sys.Unknown, "cpu")
	}
	if sys.MemoryTotal == 0 {
		sys.Unknown = append(sys.Unknown, "memory")
	}
	if spaceErr != nil {
		sys.Unknown = append(sys.Unknown, "space")
	}
	if prev != nil && prev.disk != nil {
		sys.Disk = rate(snap.disk, prev.disk, elapsed)
	}
	if prev != nil && prev.net != nil {
		sys.Net = rate(snap.net, prev.net, elapsed)
	}

	s.Containers.Total = len(units)
	for _, u := range units {
		if u.ActiveState != "active" {
			s.States[u.Name] = u.ActiveState
			continue
		}
		s.Containers.Running++
		if h := byUnit[u.Name].Health; h != nil {
			s.Health[u.Name] = *h
		}
		t, memory, ok := l.read(u, cgroups, byUnit)
		if !ok {
			if enginesErr != nil {
				s.Unmeasured[u.Name] = "engine"
			} else {
				s.Unmeasured[u.Name] = "unknown"
			}
			continue
		}
		snap.units[u.Name] = t
		use := Usage{Memory: memory}
		var before totals
		if prev != nil {
			before = prev.units[u.Name]
		}
		if elapsed > 0 && before.cpu > 0 {
			use.CPU = 100 * grown(t.cpu, before.cpu) / (elapsed * 1e6 * float64(l.threads))
		}
		use.Disk = rate(t.disk, before.disk, elapsed)
		use.Net = rate(t.net, before.net, elapsed)
		s.Units[u.Name] = use
		add(&s.Containers.Usage, use)
	}
	if s.Containers.Running == 0 {
		// Nothing running moves nothing: known to be 0, not unknown.
		s.Containers.Disk, s.Containers.Net = &IO{}, &IO{}
	}

	l.sample = s
	l.last = snap
}

// read is one container's totals and memory, read only with the container known to its engine:
// its service alone holds just the engine's client.
func (l *Linux) read(u systemd.Unit, cgroups map[string]string, byUnit map[string]containers.Container) (totals, uint64, bool) {
	dir, ok := cgroups[u.Name]
	if !ok {
		return totals{}, 0, false
	}
	c, known := byUnit[u.Name]
	if !known {
		return totals{}, 0, false
	}
	r, ok := readGroup(l.root, dir)
	if !ok {
		return totals{}, 0, false
	}
	t := totals{cpu: r.cpu, disk: r.disk}

	// Docker puts the container in a scope of its own beside the service; Podman may nest it.
	own := ""
	for _, name := range []string{"docker-" + c.ID + ".scope", "libpod-" + c.ID + ".scope"} {
		if p, ok := cgroups[name]; ok {
			own = p
			break
		}
	}
	if own != "" {
		// Only the container: its service holds just the engine's client, waiting on it.
		if cr, ok := readGroup(l.root, own); ok {
			r = cr
			t.cpu, t.disk = r.cpu, r.disk
		}
	} else {
		own = within(l.root, dir, c.ID)
	}
	if own != "" && !c.HostNetwork {
		if pid := firstProcess(l.root, own); pid != "" {
			t.net = readable(network(l.root, path.Join("proc", pid, "net/dev"), false))
		}
	}
	return t, r.memory, true
}

// grown is how much a total grew, as a float; nothing when it went back (a restart reset it).
func grown(now, before uint64) float64 {
	if now < before {
		return 0
	}
	return float64(now - before)
}

// rate turns two totals into bytes per second. Nil when not measured; zero on the first reading.
func rate(now, before *counter, seconds float64) *IO {
	if now == nil {
		return nil
	}
	if before == nil || seconds <= 0 {
		return &IO{}
	}
	return &IO{In: grown(now.in, before.in) / seconds, Out: grown(now.out, before.out) / seconds}
}
