// Package systemd runs the containers' services: the real ones over D-Bus (Connect), or a made-up
// set that changes only when acted on, for working on a machine without systemd (NewDemo).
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
	// Needs is the containers' services it needs (dependsOn): systemd starts them with it, and
	// stops and restarts it with them.
	Needs []string `json:"needs,omitempty"`
}

// Change is one thing that happened to the services.
type Change struct {
	// Unit is the service's whole state after the change.
	Unit Unit
	// Reset: systemd reloaded its configuration and any unit may have changed. Unit is empty: read
	// the list again.
	Reset bool
}

// Manager is what sysdeck needs from systemd.
type Manager interface {
	// Units lists the containers' services, sorted by name.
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

func sortUnits(units []Unit) {
	slices.SortFunc(units, func(a, b Unit) int { return strings.Compare(a.Name, b.Name) })
}

// DisplayName is a container's name, from its service's: docker-caddy.service is caddy.
func DisplayName(unit string) string {
	return strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(unit, "docker-"), "podman-"), ".service")
}
