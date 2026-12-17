package nixos

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/zabriskije/sysdeck/internal/journal"
	"github.com/zabriskije/sysdeck/internal/systemd"
)

// Demo is a made-up folder of containers' files and a rebuild that takes a few seconds, for
// working without NixOS: `sysdeck -demo`. Its check finds brackets without their pair, and the
// rebuild fails on such a file, as a Nix syntax error would.
type Demo struct {
	mu     sync.Mutex
	paths  map[string]string
	files  map[string]string
	facts  map[string]facts
	states map[string]State
	// applied is the states the last rebuild applied.
	applied map[string]State
	run     systemd.Run
	lines   []journal.Entry
	waiting []chan struct{}
}

// demoDir is where the demo's folder would be.
const demoDir = "/home/demo/nixos/containers"

// NewDemo makes the files of all the demo's containers but jellyfin, declared elsewhere and
// needing caddy, with grafana Manual, a group Disabled, homepage, whose containers are not in the
// system, and files the app may not change the state of: ntfy, in mkIf, and uptime-kuma, declared
// in two files.
func NewDemo() *Demo {
	d := &Demo{
		paths:  map[string]string{},
		files:  map[string]string{},
		facts:  map[string]facts{},
		states: map[string]State{"grafana.nix": Manual, "homepage.nix": Disabled},
		run:    systemd.Run{State: systemd.Idle},
	}
	d.applied = maps.Clone(d.states)
	for name, image := range map[string]string{
		"caddy":   "caddy:2",
		"glance":  "glanceapp/glance",
		"grafana": "grafana/grafana",
		"immich":  "ghcr.io/immich-app/immich-server",
	} {
		d.paths["docker-"+name+".service"] = demoDir + "/" + name + ".nix"
		d.files[name+".nix"] = fmt.Sprintf(`{ ... }:
{
  virtualisation.oci-containers.containers.%s = {
    image = %q;
    pull = "always";
    volumes = [ "/srv/%s:/data" ];
  };
}
`, name, image, name)
		d.facts[name+".nix"] = alone(name)
	}
	caddy := alone("caddy")
	caddy.Dependents = []Dependent{{Name: "jellyfin"}}
	d.facts["caddy.nix"] = caddy
	d.files["homepage.nix"] = `{ ... }:
{
  virtualisation.oci-containers.containers = {
    homepage-web = {
      image = "ghcr.io/gethomepage/homepage";
      dependsOn = [ "homepage-db" ];
      extraOptions = [ "--network=homepage" ];
    };
    homepage-db = {
      image = "postgres:16";
      volumes = [ "/srv/homepage/db:/var/lib/postgresql/data" ];
    };
  };
  systemd.targets.homepage = {
    wantedBy = [ "multi-user.target" ];
  };
  systemd.services.docker-homepage-web.partOf = [ "homepage.target" ];
  systemd.services.docker-homepage-db.partOf = [ "homepage.target" ];
}
`
	d.paths["docker-ntfy.service"] = demoDir + "/ntfy.nix"
	d.files["ntfy.nix"] = `{ config, lib, ... }:
{
  virtualisation.oci-containers.containers = lib.mkIf (config.networking.hostName == "server") {
    ntfy = {
      image = "binwiederhier/ntfy";
      cmd = [ "serve" ];
    };
  };
}
`
	ntfy := alone("ntfy")
	ntfy.Unmanaged = &Unmanaged{Reason: UnmanagedConditional, Mk: "mkIf"}
	d.facts["ntfy.nix"] = ntfy
	d.paths["docker-uptime-kuma.service"] = demoDir + "/uptime.nix"
	d.files["uptime.nix"] = `{ ... }:
{
  virtualisation.oci-containers.containers.uptime-kuma = {
    image = "louislam/uptime-kuma:1";
    volumes = [ "/srv/uptime-kuma:/app/data" ];
  };
}
`
	d.files["monitoring.nix"] = `{ ... }:
{
  virtualisation.oci-containers.containers.uptime-kuma = {
    ports = [ "3001:3001" ];
  };
}
`
	for file, other := range map[string]string{"uptime.nix": "monitoring.nix", "monitoring.nix": "uptime.nix"} {
		f := alone("uptime-kuma")
		f.Unmanaged = &Unmanaged{Reason: UnmanagedShared, Container: "uptime-kuma", File: other}
		d.facts[file] = f
	}
	return d
}

func (d *Demo) Paths() map[string]string {
	return maps.Clone(d.paths)
}

func (d *Demo) Path() string { return demoDir }

func (d *Demo) Read(name string) (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	content, ok := d.files[name]
	if !ok {
		return "", &NotInFolderError{name}
	}
	return content, nil
}

func (d *Demo) Apply(_ context.Context, c Changes) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	for name := range c.Files {
		if _, ok := d.files[name]; !ok {
			return &NotInFolderError{name}
		}
	}
	if err := checkStates(c.States, d.built(), func(name string) error {
		if _, ok := d.files[name]; !ok {
			return &NotInFolderError{name}
		}
		return nil
	}); err != nil {
		return err
	}
	maps.Copy(d.files, c.Files)
	maps.Copy(d.states, c.States)
	return nil
}

func (d *Demo) Last(context.Context) (systemd.Run, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.run, nil
}

func (d *Demo) Start(ctx context.Context) (systemd.Run, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.run.State == systemd.Running {
		return d.run, ErrRunning
	}
	d.run = systemd.Run{State: systemd.Running, Started: time.Now()}
	d.lines = nil
	broken, problem := "", (*Problem)(nil)
	for name, content := range d.files {
		if p := pairs(content); p != nil {
			broken, problem = demoDir+"/"+name, p
		}
	}
	go d.play(context.WithoutCancel(ctx), broken, problem)
	return d.run, nil
}

func (d *Demo) Check(_ context.Context, content string) (*Problem, error) {
	return pairs(content), nil
}

// play writes the rebuild's lines one after the other, then ends it.
func (d *Demo) play(ctx context.Context, broken string, problem *Problem) {
	script := []string{
		"Starting Rebuild the system for Sysdeck...",
		"building the system configuration...",
	}
	if broken != "" {
		script = append(script,
			"error: "+problem.Message,
			fmt.Sprintf("       at %s:%d:%d:", broken, problem.Line, problem.Column),
			"sysdeck-rebuild.service: Main process exited, code=exited, status=1/FAILURE",
			"sysdeck-rebuild.service: Failed with result 'exit-code'.",
		)
	} else {
		script = append(script,
			"these 3 derivations will be built:",
			"  /nix/store/8m1x…-unit-docker-caddy.service.drv",
			"  /nix/store/q2kd…-system-units.drv",
			"  /nix/store/za0c…-nixos-system-demo.drv",
			"building '/nix/store/za0c…-nixos-system-demo.drv'...",
			"activating the configuration...",
			"setting up /etc...",
			"restarting the following units: docker-caddy.service",
			"Finished Rebuild the system for Sysdeck.",
		)
	}
	for i, text := range script {
		select {
		case <-ctx.Done():
			return
		case <-time.After(400 * time.Millisecond):
		}
		d.mu.Lock()
		d.lines = append(d.lines, journal.Entry{Time: time.Now(), Message: text, Cursor: fmt.Sprint(i)})
		if i == len(script)-1 {
			d.run.State = systemd.Succeeded
			if broken != "" {
				d.run.State = systemd.Failed
			} else {
				d.applied = maps.Clone(d.states)
			}
		}
		for _, w := range d.waiting {
			close(w)
		}
		d.waiting = nil
		d.mu.Unlock()
	}
}

// Follow gives the lines of the run started at that time; an older run has none to give.
func (d *Demo) Follow(ctx context.Context, started time.Time, last int) (journal.Page, <-chan []journal.Entry, error) {
	d.mu.Lock()
	if d.run.Started.UnixMilli() != started.UnixMilli() {
		d.mu.Unlock()
		out := make(chan []journal.Entry)
		go func() { <-ctx.Done(); close(out) }()
		return journal.Page{Lines: []journal.Entry{}}, out, nil
	}
	past := append([]journal.Entry{}, d.lines...)
	if len(past) > last {
		past = past[len(past)-last:]
	}
	d.mu.Unlock()
	out := make(chan []journal.Entry, 16)
	go func() {
		defer close(out)
		sent := len(past)
		for {
			d.mu.Lock()
			wake := make(chan struct{})
			d.waiting = append(d.waiting, wake)
			fresh := append([]journal.Entry{}, d.lines[min(sent, len(d.lines)):]...)
			d.mu.Unlock()
			if len(fresh) > 0 {
				sent += len(fresh)
				select {
				case out <- fresh:
				case <-ctx.Done():
					return
				}
			}
			select {
			case <-wake:
			case <-ctx.Done():
				return
			}
		}
	}()
	return journal.Page{Lines: past}, out, nil
}

// alone is what the module finds in a file declaring one container.
func alone(name string) facts {
	return facts{Containers: []string{name}, Units: []string{"docker-" + name + ".service"}}
}

// built is what the last rebuild found: every file but those it applied Disabled.
func (d *Demo) built() map[string]facts {
	out := map[string]facts{}
	for name, f := range d.facts {
		if d.applied[name] != Disabled {
			out[name] = f
		}
	}
	return out
}

// List gives the folder's files, as the last rebuild found them.
func (d *Demo) List() ([]File, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	built := d.built()
	var out []File
	for name := range d.files {
		state := d.states[name]
		if state == "" {
			state = Autostart
		}
		f, ok := built[name]
		file := File{
			Name: name, Path: demoDir + "/" + name, State: state, Built: ok,
			Containers: f.Containers, Units: f.Units, Group: f.Group, Unmanaged: f.Unmanaged,
			DependsOutside: f.DependsOutside, Dependents: f.Dependents,
		}
		if file.Containers == nil {
			file.Containers, file.Units = []string{}, []string{}
		}
		out = append(out, file)
	}
	slices.SortFunc(out, func(a, b File) int { return strings.Compare(a.Name, b.Name) })
	return out, nil
}
