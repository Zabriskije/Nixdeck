package images

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/zabriskije/sysdeck/internal/systemd"
)

type noUnits struct{}

func (noUnits) Units(context.Context) ([]systemd.Unit, error)     { return nil, nil }
func (noUnits) Act(context.Context, string, systemd.Action) error { return nil }

func TestNextIsTheFirstTimeAfterNow(t *testing.T) {
	now := time.Date(2026, 3, 1, 4, 30, 0, 0, time.UTC)
	for at, want := range map[string]time.Time{
		"04:45": time.Date(2026, 3, 1, 4, 45, 0, 0, time.UTC),
		"04:30": time.Date(2026, 3, 2, 4, 30, 0, 0, time.UTC),
		"00:00": time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC),
	} {
		if got := next(now, at); !got.Equal(want) {
			t.Errorf("at %s: %v, want %v", at, got, want)
		}
	}
}

func TestRunTakesEveryUpdateAndPruneAllEveryImage(t *testing.T) {
	a, err := NewAuto(t.Context(), NewDemo(t.Context(), noUnits{}, time.Millisecond), "")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	a.Run(ctx)
	u := <-a.Watch(ctx)
	for unit, s := range u.Units {
		// caddy's always fails in the demo.
		if unit != "docker-caddy.service" || s.Status != "failed" {
			t.Errorf("%s left %s", unit, s.Status)
		}
	}
	a.PruneAll(ctx)
	list, _ := a.Prunable(ctx)
	if len(list) != 1 || list[0].Name != "postgres:15" {
		t.Errorf("left to prune %v, want only postgres:15, which the demo never removes", list)
	}
}

func TestScheduleKeepsTheReplacedImages(t *testing.T) {
	a, _ := NewAuto(t.Context(), NewDemo(t.Context(), noUnits{}, time.Millisecond), "")
	s := DefaultSchedule
	s.RemoveReplaced = false
	if err := a.SetSchedule(s); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	before, _ := a.Prunable(ctx)
	a.Run(ctx)
	after, _ := a.Prunable(ctx)
	// grafana's and paperless' updates go through; caddy's fails.
	if len(after) != len(before)+2 {
		t.Errorf("%d to prune, want the 2 replaced images more than %d", len(after), len(before))
	}
}

func TestScheduleIsKept(t *testing.T) {
	file := filepath.Join(t.TempDir(), "updates.json")
	a, _ := NewAuto(t.Context(), NewDemo(t.Context(), noUnits{}, time.Millisecond), file)
	for _, at := range []string{"24:00", "04:60", ""} {
		s := DefaultSchedule
		s.Prune.At = at
		if err := a.SetSchedule(s); err != ErrSchedule {
			t.Errorf("at %q: %v, want ErrSchedule", at, err)
		}
	}
	want := Schedule{Update: Daily{On: true, At: "02:15"}, Prune: Daily{At: "03:00"}}
	if err := a.SetSchedule(want); err != nil {
		t.Fatal(err)
	}
	b, err := NewAuto(t.Context(), NewDemo(t.Context(), noUnits{}, time.Millisecond), file)
	if err != nil || b.Schedule() != want {
		t.Errorf("read again: %v, %v", b.Schedule(), err)
	}
}

func TestScheduleNotOneLeavesTheDefault(t *testing.T) {
	file := filepath.Join(t.TempDir(), "updates.json")
	for body, want := range map[string]Schedule{
		`{"auto":true,"hour":4}`:              DefaultSchedule,
		`{"update":{"on":true,"at":"4h"}}`:    DefaultSchedule,
		`{"update":{"on":true,"at":"03:00"}}`: {RemoveReplaced: true, Update: Daily{On: true, At: "03:00"}, Prune: Daily{At: "05:00"}},
	} {
		if err := os.WriteFile(file, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		a, err := NewAuto(t.Context(), NewDemo(t.Context(), noUnits{}, time.Millisecond), file)
		if err != nil || a.Schedule() != want {
			t.Errorf("%s: %v, %v, want %v", body, a.Schedule(), err, want)
		}
	}
}
