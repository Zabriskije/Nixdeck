package systemd

import (
	"context"
	"time"
)

// Run is how a service run to its end on request went last.
type Run struct {
	// State: idle (never run), running, succeeded or failed.
	State RunState
	// Started is when the last run began; zero when idle.
	Started time.Time
}

type RunState string

const (
	Idle      RunState = "idle"
	Running   RunState = "running"
	Succeeded RunState = "succeeded"
	Failed    RunState = "failed"
)

// Start starts a service that runs to its end (Type=oneshot), outside the containers'. It goes
// through polkit like Act.
func (b *Bus) Start(ctx context.Context, name string) error {
	err := b.conn.Object(busName, managerPath).
		CallWithContext(ctx, managerIface+".StartUnit", 0, name, "replace").
		Err
	return actError(err, name, Start)
}
