// Package systemd reads the system's services: the real ones over D-Bus (Connect), or a made-up
// set that changes by itself, for working on a machine without systemd (NewDemo).
package systemd

import (
	"context"
	"errors"
	"slices"
	"strings"
)

// Unit is a service as systemd reports it.
type Unit struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	// LoadState says whether systemd found and read the unit file (loaded, not-found, masked…).
	LoadState string `json:"load"`
	// ActiveState is the coarse state (active, inactive, failed, activating, deactivating…),
	// SubState the unit type's own detail of it (running, exited, dead…).
	ActiveState string `json:"active"`
	SubState    string `json:"sub"`
	// Container: the service runs one of the containers NixOS declares (virtualisation.oci-containers).
	Container bool `json:"container"`
}

// newUnit fills in what follows from the name.
func newUnit(name, description, load, active, sub string) Unit {
	return Unit{
		Name:        name,
		Description: description,
		LoadState:   load,
		ActiveState: active,
		SubState:    sub,
		Container:   isContainer(name),
	}
}

// isContainer says whether name is the unit oci-containers makes for a container:
// <backend>-<container>.service.
func isContainer(name string) bool {
	return strings.HasPrefix(name, "docker-") || strings.HasPrefix(name, "podman-")
}

// Change is one thing that happened to the services.
type Change struct {
	// Unit is the service's whole state after the change; with Removed, only its name.
	Unit Unit
	// Removed: systemd let the unit go, so it leaves the list.
	Removed bool
	// Reset: systemd reloaded its configuration and any unit may have changed. Unit is empty: read
	// the list again.
	Reset bool
}

// Manager is what sysdeck needs from systemd.
type Manager interface {
	// Units lists the loaded services, sorted by name.
	Units(ctx context.Context) ([]Unit, error)
	// Watch reports the services' changes until ctx ends or the connection fails, then closes the
	// channel. Changes made before Watch returns are not reported: list after Watch, not before.
	Watch(ctx context.Context) (<-chan Change, error)
	// Act asks systemd to start, stop or restart a service and returns once the job is queued,
	// not done: the change arrives through Watch.
	Act(ctx context.Context, name string, a Action) error
}

// Action is what can be asked of a service.
type Action string

const (
	Start   Action = "start"
	Stop    Action = "stop"
	Restart Action = "restart"
)

// Valid says whether a is one of the actions.
func (a Action) Valid() bool {
	return a == Start || a == Stop || a == Restart
}

var (
	// ErrDenied: polkit did not allow the action.
	ErrDenied = errors.New("not allowed")
	// ErrNoUnit: there is no such service.
	ErrNoUnit = errors.New("no such service")
)

// isService says whether name is a unit sysdeck shows.
func isService(name string) bool {
	return strings.HasSuffix(name, ".service")
}

func sortUnits(units []Unit) {
	slices.SortFunc(units, func(a, b Unit) int { return strings.Compare(a.Name, b.Name) })
}
