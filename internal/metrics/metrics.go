// Package metrics reads what the machine is and how busy it is, as a whole and per container: the
// real numbers on Linux (NewLinux), or made-up ones anywhere (NewDemo).
package metrics

import (
	"context"
	"time"

	"github.com/zabriskije/sysdeck/internal/containers"
)

// Info is what the machine is. Empty fields are unknown.
type Info struct {
	Hostname string `json:"hostname"`
	OS       string `json:"os"`
	Kernel   string `json:"kernel"`
	CPU      string `json:"cpu"`
	Cores    int    `json:"cores"`
	Threads  int    `json:"threads"`
	GPU      string `json:"gpu,omitempty"`
	// Boot is when the machine started: the front end counts the uptime from it.
	Boot time.Time `json:"boot"`
	// Generation is the running NixOS generation, Rebuilt when it was made.
	Generation int       `json:"generation,omitempty"`
	Rebuilt    time.Time `json:"rebuilt,omitzero"`
	// Nixpkgs is the date of the nixpkgs the system was built from, the last update of the lock.
	Nixpkgs time.Time `json:"nixpkgs,omitzero"`
}

// IO is a flow in bytes per second: read and written for a disk, received and sent for a network.
type IO struct {
	In  float64 `json:"in"`
	Out float64 `json:"out"`
}

// Usage is how busy something is. A nil Disk or Net is not measured.
type Usage struct {
	// CPU is the share of the whole machine, in percent.
	CPU    float64 `json:"cpu"`
	Memory uint64  `json:"memory"`
	Disk   *IO     `json:"disk,omitempty"`
	Net    *IO     `json:"net,omitempty"`
}

// add sums u into total. A flow is measured in the total once any part of it is.
func add(total *Usage, u Usage) {
	total.CPU += u.CPU
	total.Memory += u.Memory
	total.Disk = addIO(total.Disk, u.Disk)
	total.Net = addIO(total.Net, u.Net)
}

func addIO(total, part *IO) *IO {
	if part == nil {
		return total
	}
	if total == nil {
		total = &IO{}
	}
	return &IO{In: total.In + part.In, Out: total.Out + part.Out}
}

// System is the whole machine.
type System struct {
	Usage
	MemoryTotal uint64 `json:"memoryTotal"`
	// DiskUsed and DiskTotal are the root filesystem's space.
	DiskUsed  uint64 `json:"diskUsed"`
	DiskTotal uint64 `json:"diskTotal"`
	// Temp is the processor's temperature in °C, or the hottest sensor's when none is the
	// processor's; nil without sensors.
	Temp *float64 `json:"temp,omitempty"`
	// TempLimit is that sensor's critical temperature in °C, or its highest when it has no
	// critical one; nil when it says neither.
	TempLimit *float64 `json:"tempLimit,omitempty"`
	// Unknown names what this reading has no number for: "cpu", "memory", "space". A nil Disk or
	// Net is unknown too.
	Unknown []string `json:"unknown,omitempty"`
}

// Containers is every container together.
type Containers struct {
	Usage
	Running int `json:"running"`
	Total   int `json:"total"`
}

// Sample is one reading of everything.
type Sample struct {
	System     System     `json:"system"`
	Containers Containers `json:"containers"`
	// Units holds the running containers, by their service's name.
	Units map[string]Usage `json:"units"`
	// Unmeasured holds the running containers with no numbers, by their service's name, and why:
	// "engine" when Docker or Podman did not answer, "unknown" when neither knows the container.
	Unmeasured map[string]string `json:"unmeasured,omitempty"`
	// States holds the containers not running, by their service's name, and systemd's state for
	// them ("inactive", "failed", "activating"...).
	States map[string]string `json:"states,omitempty"`
	// Health holds the running containers with a health check, by their service's name.
	Health map[string]containers.Health `json:"health,omitempty"`
	// Ports holds the running containers that publish ports on the machine, by their service's
	// name.
	Ports map[string][]containers.Port `json:"ports,omitempty"`
	// Networks holds the running containers' networks, by their service's name.
	Networks map[string][]string `json:"networks,omitempty"`
	// Started holds when each running container started, by its service's name.
	Started map[string]time.Time `json:"started,omitempty"`
	// Engines are Docker and Podman when there but not answering, and why.
	Engines []containers.Problem `json:"engines,omitempty"`
}

// newSample is a reading with nothing in it yet.
func newSample() Sample {
	return Sample{
		Units:      map[string]Usage{},
		Unmeasured: map[string]string{},
		States:     map[string]string{},
		Health:     map[string]containers.Health{},
		Ports:      map[string][]containers.Port{},
		Networks:   map[string][]string{},
		Started:    map[string]time.Time{},
	}
}

// describe keeps what the engine says of a running container: its health check, ports, networks
// and start.
func (s *Sample) describe(unit string, c containers.Container) {
	if c.Health != nil {
		s.Health[unit] = *c.Health
	}
	if len(c.Ports) > 0 {
		s.Ports[unit] = c.Ports
	}
	if len(c.Networks) > 0 {
		s.Networks[unit] = c.Networks
	}
	if !c.Started.IsZero() {
		s.Started[unit] = c.Started
	}
}

// Source is what sysdeck needs to measure.
type Source interface {
	Info(ctx context.Context) (Info, error)
	// Sample takes a reading, its rates counted from the one before: only the Recorder calls it, one
	// at a time.
	Sample(ctx context.Context) (Sample, error)
}
