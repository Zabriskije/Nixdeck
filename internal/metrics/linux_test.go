package metrics

import (
	"context"
	"errors"
	"io/fs"
	"maps"
	"math"
	"slices"
	"strings"
	"syscall"
	"testing"
	"testing/fstest"
	"time"

	"github.com/zabriskije/nixdeck/internal/containers"
	"github.com/zabriskije/nixdeck/internal/systemd"
)

// units is a fixed list of services.
type units []systemd.Unit

func (u units) Units(context.Context) ([]systemd.Unit, error) { return u, nil }

// engine is a fixed list of containers.
type engine []containers.Container

func (e engine) List(context.Context) ([]containers.Container, error) { return e, nil }

func file(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }

func link(target string, at time.Time) *fstest.MapFile {
	return &fstest.MapFile{Data: []byte(target), Mode: fs.ModeSymlink, ModTime: at}
}

// machine is a small Linux: two processors, a disk, a network card, a plain service, a Docker
// container's service with its scope beside it, and one without an engine that knows it.
func machine() fstest.MapFS {
	const cg = "sys/fs/cgroup/"
	return fstest.MapFS{
		"proc/stat":    file("cpu  100 0 100 700 100 0 0 0 0 0\ncpu0 1 2 3 4 5 6 7 8\nbtime 1700000000\n"),
		"proc/meminfo": file("MemTotal:       1000 kB\nMemFree:         100 kB\nMemAvailable:    400 kB\n"),
		"proc/cpuinfo": file("processor\t: 0\nmodel name\t: Test CPU\nphysical id\t: 0\ncore id\t: 0\n\nprocessor\t: 1\nmodel name\t: Test CPU\nphysical id\t: 0\ncore id\t: 0\n"),
		"proc/diskstats": file("259 0 nvme0n1 1 0 10 0 1 0 20 0 0 0 0\n" +
			"259 1 nvme0n1p1 1 0 10 0 1 0 20 0 0 0 0\n" +
			"7 0 loop0 1 0 99 0 1 0 99 0 0 0 0\n"),
		"sys/block/nvme0n1/device": file(""),
		"sys/block/loop0/stat":     file(""),
		"proc/net/dev": file("Inter-| Receive | Transmit\n face |bytes packets|bytes\n" +
			"    lo: 500 0 0 0 0 0 0 0 500 0 0 0 0 0 0 0\n" +
			"  eth0: 1000 0 0 0 0 0 0 0 2000 0 0 0 0 0 0 0\n" +
			"docker0: 300 0 0 0 0 0 0 0 300 0 0 0 0 0 0 0\n"),
		"sys/class/net/eth0/device":           file(""),
		"sys/class/hwmon/hwmon0/temp1_input":  file("41000\n"),
		"sys/class/hwmon/hwmon1/temp1_input":  file("57500\n"),
		"sys/class/hwmon/hwmon0/temp1_crit":   file("70000\n"),
		"sys/class/hwmon/hwmon1/temp1_crit":   file("95000\n"),
		"sys/class/hwmon/hwmon1/temp1_max":    file("85000\n"),
		"proc/sys/kernel/hostname":            file("box\n"),
		"proc/sys/kernel/osrelease":           file("6.18.1\n"),
		"etc/os-release":                      file("NAME=NixOS\nVERSION_ID=\"26.11\"\nPRETTY_NAME=\"NixOS 26.11 (Xantusia)\"\n"),
		"run/current-system":                  link("/nix/store/b-system", time.Time{}),
		"nix/store/b-system/nixos-version":    file("26.11.20261209.a349d4b\n"),
		"nix/var/nix/profiles/system":         link("system-12-link", time.Time{}),
		"nix/var/nix/profiles/system-11-link": link("/nix/store/a-system", time.Unix(1000, 0)),
		"nix/var/nix/profiles/system-12-link": link("/nix/store/b-system", time.Unix(2000, 0)),

		// A service not in the list: never measured.
		cg + "system.slice/web.service/cpu.stat":       file("usage_usec 1000000\n"),
		cg + "system.slice/web.service/memory.current": file("5000\n"),

		cg + "system.slice/docker-app.service/cpu.stat":       file("usage_usec 1000\n"),
		cg + "system.slice/docker-app.service/memory.current": file("100\n"),
		cg + "system.slice/docker-app.service/cgroup.procs":   file("20\n"),
		cg + "system.slice/docker-abc.scope/cpu.stat":         file("usage_usec 2000000\n"),
		cg + "system.slice/docker-abc.scope/memory.current":   file("10000\n"),
		cg + "system.slice/docker-abc.scope/memory.stat":      file("anon 8000\ninactive_file 1000\n"),
		cg + "system.slice/docker-abc.scope/io.stat":          file("259:0 rbytes=100 wbytes=200 rios=1 wios=1\n"),
		cg + "system.slice/docker-abc.scope/cgroup.procs":     file("30\n"),
		"proc/30/net/dev": file("h\nh\n    lo: 7 0 0 0 0 0 0 0 7 0 0 0 0 0 0 0\n  eth0: 50 0 0 0 0 0 0 0 60 0 0 0 0 0 0 0\n"),

		cg + "system.slice/docker-lost.service/cpu.stat":       file("usage_usec 1000\n"),
		cg + "system.slice/docker-lost.service/memory.current": file("100\n"),

		// A user's own services: not the system's, and not walked into.
		cg + "user.slice/user-1000.slice/user@1000.service/app.slice/web.service/cpu.stat": file("usage_usec 1\n"),
		cg + "user.slice/user-1000.slice/user@1000.service/cpu.stat":                       file("usage_usec 1\n"),
	}
}

var services = units{
	{Name: "docker-app.service", ActiveState: "active"},
	{Name: "docker-lost.service", ActiveState: "active"},
	{Name: "docker-off.service", ActiveState: "inactive"},
}

func near(t *testing.T, what string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-6 {
		t.Errorf("%s = %v, want %v", what, got, want)
	}
}

func TestLinuxReadsTheMachine(t *testing.T) {
	root := machine()
	l := NewLinux(root, "", services, engine{{ID: "abc", Name: "app", Unit: "docker-app.service"}})
	l.space = func() (uint64, uint64, error) { return 30, 100, nil }
	ctx := context.Background()
	start := time.Unix(5000, 0)
	_, _ = l.step(ctx, start)

	// Two seconds later: every counter has grown.
	const cg = "sys/fs/cgroup/system.slice/"
	root["proc/stat"] = file("cpu  200 0 200 1500 100 0 0 0 0 0\n")
	root["proc/diskstats"] = file("259 0 nvme0n1 1 0 30 0 1 0 60 0 0 0 0\n")
	root["proc/net/dev"] = file("h\nh\n  eth0: 3000 0 0 0 0 0 0 0 6000 0 0 0 0 0 0 0\n")
	root[cg+"docker-abc.scope/cpu.stat"] = file("usage_usec 3000000\n")
	root[cg+"docker-abc.scope/io.stat"] = file("259:0 rbytes=300 wbytes=600\n")
	root["proc/30/net/dev"] = file("h\nh\n  eth0: 250 0 0 0 0 0 0 0 460 0 0 0 0 0 0 0\n")
	s, _ := l.step(ctx, start.Add(2*time.Second))

	// cpu: busy 200 of 1000 jiffies.
	near(t, "system CPU", s.System.CPU, 20)
	if s.System.Memory != 600*1024 || s.System.MemoryTotal != 1000*1024 {
		t.Errorf("memory %d of %d", s.System.Memory, s.System.MemoryTotal)
	}
	near(t, "disk read", s.System.Disk.In, 20*512/2)
	near(t, "disk written", s.System.Disk.Out, 40*512/2)
	near(t, "received", s.System.Net.In, 1000)
	near(t, "sent", s.System.Net.Out, 2000)
	if s.System.Temp == nil || *s.System.Temp != 57.5 {
		t.Errorf("temperature %v, want the hottest, 57.5", s.System.Temp)
	}
	if s.System.TempLimit == nil || *s.System.TempLimit != 95 {
		t.Errorf("temperature limit %v, want the hottest sensor's critical one, 95", s.System.TempLimit)
	}
	if s.System.DiskUsed != 30 || s.System.DiskTotal != 100 {
		t.Errorf("disk space %d of %d", s.System.DiskUsed, s.System.DiskTotal)
	}
	if len(s.System.Unknown) != 0 {
		t.Errorf("unknown %v, want nothing", s.System.Unknown)
	}

	if _, ok := s.Units["web.service"]; ok {
		t.Error("a service not in the list has numbers")
	}

	app := s.Units["docker-app.service"]
	// 1 s of processor time in 2 s on 2 processors.
	near(t, "app CPU", app.CPU, 25)
	if app.Memory != 9000 {
		t.Errorf("app memory %d, want the container's 9000, without its client's or the page cache", app.Memory)
	}
	if app.Disk == nil {
		t.Fatal("app disk not measured")
	}
	near(t, "app disk read", app.Disk.In, 100)
	if app.Net == nil {
		t.Fatal("app network not measured")
	}
	near(t, "app received", app.Net.In, 100)
	near(t, "app sent", app.Net.Out, 200)

	if _, ok := s.Units["docker-lost.service"]; ok {
		t.Error("a container no engine knows has numbers: they would be its client's")
	}
	if want := map[string]string{"docker-off.service": "inactive"}; !maps.Equal(s.States, want) {
		t.Errorf("states %v, want %v", s.States, want)
	}
	if s.Unmeasured["docker-lost.service"] != "unknown" {
		t.Errorf("unmeasured %v, want docker-lost.service unknown", s.Unmeasured)
	}
	if s.Containers.Running != 2 || s.Containers.Total != 3 {
		t.Errorf("containers %d of %d, want 2 of 3: one runs without numbers", s.Containers.Running, s.Containers.Total)
	}
	if s.Containers.Memory != app.Memory {
		t.Errorf("containers memory %d, want %d", s.Containers.Memory, app.Memory)
	}
}

// silent is an engine there but not answering.
type silent struct{}

func (silent) List(context.Context) ([]containers.Container, error) {
	return nil, &containers.Error{Engine: "docker", Socket: "/run/docker.sock", Err: syscall.ECONNREFUSED}
}

func TestLinuxSaysWhichEngineDidNotAnswer(t *testing.T) {
	l := NewLinux(machine(), "", services, silent{})
	l.space = func() (uint64, uint64, error) { return 0, 0, nil }
	s, _ := l.step(context.Background(), time.Now())
	if len(s.Engines) != 1 || s.Engines[0].Engine != "docker" || s.Engines[0].Why != "stopped" {
		t.Errorf("engines %+v, want docker stopped", s.Engines)
	}
}

func TestLinuxSaysTheRunningContainersHealthPortsNetworksAndStart(t *testing.T) {
	bad := &containers.Health{Status: "unhealthy", Output: "refused"}
	ports := []containers.Port{{Port: 8080, Proto: "tcp"}}
	started := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	l := NewLinux(machine(), "", services, engine{
		{ID: "abc", Name: "app", Unit: "docker-app.service", Health: bad, Ports: ports, Networks: []string{"bridge"}, Started: started},
		{ID: "lost", Name: "lost", Unit: "docker-lost.service"},
		// Still listed while its service stops: not running for the app.
		{ID: "off", Name: "off", Unit: "docker-off.service", Health: &containers.Health{Status: "healthy"}, Ports: ports, Networks: []string{"bridge"}, Started: started},
	})
	l.space = func() (uint64, uint64, error) { return 0, 0, nil }
	s, _ := l.step(context.Background(), time.Now())
	if want := map[string]containers.Health{"docker-app.service": *bad}; !maps.Equal(s.Health, want) {
		t.Errorf("health %v, want %v", s.Health, want)
	}
	if want := map[string][]containers.Port{"docker-app.service": ports}; !maps.EqualFunc(s.Ports, want, slices.Equal) {
		t.Errorf("ports %v, want %v", s.Ports, want)
	}
	if want := map[string][]string{"docker-app.service": {"bridge"}}; !maps.EqualFunc(s.Networks, want, slices.Equal) {
		t.Errorf("networks %v, want %v", s.Networks, want)
	}
	if want := map[string]time.Time{"docker-app.service": started}; !maps.Equal(s.Started, want) {
		t.Errorf("started %v, want %v", s.Started, want)
	}
}

func TestLinuxFirstReadingHasNoRates(t *testing.T) {
	l := NewLinux(machine(), "", services, engine{})
	l.space = func() (uint64, uint64, error) { return 0, 0, nil }
	s, _ := l.step(context.Background(), time.Now())
	if !slices.Contains(s.System.Unknown, "cpu") || s.System.Disk != nil || s.System.Net != nil {
		t.Errorf("first reading: unknown %v, disk %+v, net %+v; want the CPU unknown and no flows", s.System.Unknown, s.System.Disk, s.System.Net)
	}
}

// What cannot be read is unknown, not 0, and a rate restarts only from a reading that worked.
func TestLinuxUnreadable(t *testing.T) {
	root := machine()
	l := NewLinux(root, "", services, engine{})
	l.space = func() (uint64, uint64, error) { return 0, 0, errors.New("no statfs") }
	ctx := context.Background()
	start := time.Unix(5000, 0)
	_, _ = l.step(ctx, start)

	delete(root, "proc/stat")
	delete(root, "proc/meminfo")
	delete(root, "proc/diskstats")
	s, _ := l.step(ctx, start.Add(2*time.Second))
	for _, want := range []string{"cpu", "memory", "space"} {
		if !slices.Contains(s.System.Unknown, want) {
			t.Errorf("unknown %v, want %s in it", s.System.Unknown, want)
		}
	}
	if s.System.Disk != nil {
		t.Errorf("disk %+v, want unknown", s.System.Disk)
	}
	if s.System.Net == nil {
		t.Error("network unknown, but it could be read")
	}

	// Back, but the reading before failed: still no rate.
	root["proc/diskstats"] = machine()["proc/diskstats"]
	if s, _ = l.step(ctx, start.Add(4*time.Second)); s.System.Disk != nil {
		t.Errorf("disk %+v right after failing, want unknown", s.System.Disk)
	}
	if s, _ = l.step(ctx, start.Add(6*time.Second)); s.System.Disk == nil || *s.System.Disk != (IO{}) {
		t.Errorf("disk %+v, want measured at 0", s.System.Disk)
	}
}

func TestLinuxNothingRunning(t *testing.T) {
	l := NewLinux(machine(), "", units{{Name: "docker-off.service", ActiveState: "inactive"}}, engine{})
	s, _ := l.step(context.Background(), time.Unix(5000, 0))
	if c := s.Containers; c.Disk == nil || c.Net == nil || *c.Disk != (IO{}) || *c.Net != (IO{}) {
		t.Errorf("containers' flows %+v %+v, want 0 with nothing running", c.Disk, c.Net)
	}
}

func TestLinuxInfo(t *testing.T) {
	l := NewLinux(machine(), "", services, engine{})
	i, _ := l.Info(context.Background())
	want := Info{
		Hostname:   "box",
		OS:         "NixOS 26.11",
		Kernel:     "6.18.1",
		CPU:        "Test CPU",
		Cores:      1,
		Threads:    2,
		Boot:       time.Unix(1700000000, 0),
		Generation: 12,
		Rebuilt:    time.Unix(2000, 0),
		Nixpkgs:    time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC),
	}
	if i != want {
		t.Errorf("got  %+v\nwant %+v", i, want)
	}
}

func TestGPUName(t *testing.T) {
	root := fstest.MapFS{
		"sys/class/drm/card0/device/vendor": file("0x8086\n"),
		"sys/class/drm/card0/device/device": file("0x46d2\n"),
		"sys/class/drm/card1/device/vendor": file("0x10de\n"),
		"sys/class/drm/card1/device/device": file("0x2786\n"),
		"usr/share/hwdata/pci.ids": file("# comment\n" +
			"8086  Intel Corporation\n\t46d2  Alder Lake-N [UHD Graphics]\n\t\t1234 5678  Subsystem\n" +
			"10de  NVIDIA Corporation\n\t2786  AD104 [GeForce RTX 4070]\n"),
	}
	if got, want := gpus(root, ""), "Intel UHD Graphics, NVIDIA GeForce RTX 4070"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}

	root["nix/store/hwdata/pci.ids"] = file("8086  Intel Corporation\n\t46d2  Alder Lake-N [Given]\n")
	if got, want := gpus(root, "/nix/store/hwdata/pci.ids"), "Intel Given"; !strings.HasPrefix(got, want) {
		t.Errorf("with the database given: got %q, want %q first", got, want)
	}
}

func TestTemperature(t *testing.T) {
	const nvme, cpu = "sys/class/hwmon/hwmon0/", "sys/class/hwmon/hwmon1/"
	for _, c := range []struct {
		name        string
		files       fstest.MapFS
		temp, limit float64 // a limit of 0 for none
	}{
		{"its highest without a critical one", fstest.MapFS{
			nvme + "temp1_input": file("50000\n"),
			nvme + "temp1_max":   file("80000\n"),
		}, 50, 80},
		{"no limit when it says neither", fstest.MapFS{
			nvme + "temp1_input": file("50000\n"),
		}, 50, 0},
		{"no limit when it says 0", fstest.MapFS{
			nvme + "temp1_input": file("50000\n"),
			nvme + "temp1_crit":  file("0\n"),
		}, 50, 0},
		{"no limit when it says one no sensor has", fstest.MapFS{
			nvme + "temp1_input": file("50000\n"),
			nvme + "temp1_max":   file("65261850\n"),
		}, 50, 0},
		{"the processor's hottest, though another is hotter", fstest.MapFS{
			nvme + "name":        file("nvme\n"),
			nvme + "temp1_input": file("50000\n"),
			nvme + "temp1_crit":  file("84850\n"),
			cpu + "name":         file("coretemp\n"),
			cpu + "temp1_input":  file("41000\n"),
			cpu + "temp1_crit":   file("105000\n"),
			cpu + "temp2_input":  file("42000\n"),
			cpu + "temp2_crit":   file("105000\n"),
		}, 42, 105},
	} {
		t.Run(c.name, func(t *testing.T) {
			temp, limit := temperature(c.files)
			if temp == nil || *temp != c.temp {
				t.Errorf("temperature %v, want %v", temp, c.temp)
			}
			got := 0.0
			if limit != nil {
				got = *limit
			}
			if got != c.limit {
				t.Errorf("limit %v, want %v", got, c.limit)
			}
		})
	}
}

func TestLinuxFindsARootlessContainer(t *testing.T) {
	const user = "sys/fs/cgroup/user.slice/user-1001.slice/user@1001.service/"
	root := fstest.MapFS{
		"sys/fs/cgroup/system.slice/podman-app.service/cgroup.procs": file("1\n"),
		// The user's own service of the same name is not the system's.
		user + "app.slice/podman-app.service/cgroup.procs":          file("2\n"),
		user + "user.slice/libpod-abc.scope/container/cgroup.procs": file("3\n"),
	}
	got := groups(root)
	if want := "sys/fs/cgroup/system.slice/podman-app.service"; got["podman-app.service"] != want {
		t.Errorf("service in %q, want %q", got["podman-app.service"], want)
	}
	if want := user + "user.slice/libpod-abc.scope"; got["libpod-abc.scope"] != want {
		t.Errorf("container in %q, want %q", got["libpod-abc.scope"], want)
	}
}
