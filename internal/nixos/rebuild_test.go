package nixos

import (
	"testing"
	"time"

	"github.com/zabriskije/nixdeck/internal/journal"
	"github.com/zabriskije/nixdeck/internal/systemd"
)

func TestRunOf(t *testing.T) {
	at := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		job   journal.Job
		found bool
		want  systemd.RunState
	}{
		{journal.Job{}, false, systemd.Idle},
		{journal.Job{Started: at}, true, systemd.Running},
		{journal.Job{Started: at, Result: "done"}, true, systemd.Succeeded},
		{journal.Job{Started: at, Result: "failed"}, true, systemd.Failed},
	} {
		got := runOf(c.job, c.found)
		if got.State != c.want {
			t.Errorf("runOf(%+v, %v) = %s, want %s", c.job, c.found, got.State, c.want)
		}
		if c.found && !got.Started.Equal(at) {
			t.Errorf("runOf(%+v).Started = %v, want %v", c.job, got.Started, at)
		}
	}
}
