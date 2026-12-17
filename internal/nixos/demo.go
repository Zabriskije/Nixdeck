package nixos

import (
	"context"
	"fmt"
	"maps"
	"path/filepath"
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
	mu      sync.Mutex
	paths   map[string]string
	files   map[string]string
	states  map[string]State
	run     systemd.Run
	lines   []journal.Entry
	waiting []chan struct{}
}

// NewDemo makes the files of all the demo's containers but jellyfin, declared elsewhere.
func NewDemo() *Demo {
	d := &Demo{paths: map[string]string{}, files: map[string]string{}, states: map[string]State{}, run: systemd.Run{State: systemd.Idle}}
	for name, image := range map[string]string{
		"caddy":   "caddy:2",
		"glance":  "glanceapp/glance",
		"grafana": "grafana/grafana",
		"immich":  "ghcr.io/immich-app/immich-server",
	} {
		unit := "docker-" + name + ".service"
		d.paths[unit] = "/home/demo/nixos/containers/" + name + ".nix"
		d.files[unit] = fmt.Sprintf(`{ ... }:
{
  virtualisation.oci-containers.containers.%s = {
    image = %q;
    pull = "always";
    volumes = [ "/srv/%s:/data" ];
  };
}
`, name, image, name)
	}
	return d
}

func (d *Demo) Paths() map[string]string {
	return maps.Clone(d.paths)
}

func (d *Demo) Read(unit string) (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	content, ok := d.files[unit]
	if !ok {
		return "", ErrNotManaged
	}
	return content, nil
}

func (d *Demo) Write(unit, content string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if _, ok := d.files[unit]; !ok {
		return ErrNotManaged
	}
	d.files[unit] = content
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
	for unit, content := range d.files {
		if p := pairs(content); p != nil {
			broken, problem = d.paths[unit], p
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

// List gives one file per container, each a container alone.
func (d *Demo) List() ([]File, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	var out []File
	for unit, path := range d.paths {
		name := strings.TrimSuffix(strings.TrimPrefix(unit, "docker-"), ".service")
		state := d.states[filepath.Base(path)]
		if state == "" {
			state = Autostart
		}
		out = append(out, File{Name: filepath.Base(path), Path: path, State: state, Built: true, Containers: []string{name}})
	}
	slices.SortFunc(out, func(a, b File) int { return strings.Compare(a.Name, b.Name) })
	return out, nil
}

func (d *Demo) SetState(_ context.Context, name string, state State) error {
	if state != Autostart && state != Manual && state != Disabled {
		return ErrUnknownState
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, path := range d.paths {
		if filepath.Base(path) == name {
			d.states[name] = state
			return nil
		}
	}
	return ErrNotManaged
}
