package nixos

import (
	"context"
	"time"

	"github.com/zabriskije/nixdeck/internal/journal"
	"github.com/zabriskije/nixdeck/internal/systemd"
)

// RebuildUnit is the service the NixOS module makes to rebuild the system.
const RebuildUnit = "nixdeck-rebuild.service"

// Rebuild runs the module's rebuild service, and reads from the journal how it went and what it
// wrote.
type Rebuild struct {
	bus     *systemd.Bus
	journal journal.Journalctl
}

func NewRebuild(bus *systemd.Bus) *Rebuild {
	return &Rebuild{bus: bus}
}

func (r *Rebuild) Last(ctx context.Context) (systemd.Run, error) {
	job, found, err := r.journal.LastStart(ctx, RebuildUnit)
	if err != nil {
		return systemd.Run{}, err
	}
	return runOf(job, found), nil
}

// runOf names a run from systemd's last start job of the rebuild.
func runOf(job journal.Job, found bool) systemd.Run {
	switch {
	case !found:
		return systemd.Run{State: systemd.Idle}
	case job.Result == "":
		return systemd.Run{State: systemd.Running, Started: job.Started}
	case job.Result == "done":
		return systemd.Run{State: systemd.Succeeded, Started: job.Started}
	default:
		return systemd.Run{State: systemd.Failed, Started: job.Started}
	}
}

// Start waits for the new run to show, so the caller follows it and not the one before.
func (r *Rebuild) Start(ctx context.Context) (systemd.Run, error) {
	before, err := r.Last(ctx)
	if err != nil {
		return systemd.Run{}, err
	}
	if before.State == systemd.Running {
		return before, ErrRunning
	}
	if err := r.bus.Start(ctx, RebuildUnit); err != nil {
		return systemd.Run{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for {
		run, err := r.Last(ctx)
		if err != nil {
			return systemd.Run{}, err
		}
		if run.Started.After(before.Started) {
			return run, nil
		}
		select {
		case <-ctx.Done():
			return systemd.Run{}, ctx.Err()
		case <-tick.C:
		}
	}
}

func (r *Rebuild) Follow(ctx context.Context, started time.Time, last int) (journal.Page, <-chan []journal.Entry, error) {
	return r.journal.Follow(ctx, []string{RebuildUnit}, started, last)
}
