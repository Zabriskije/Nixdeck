package images

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/zabriskije/sysdeck/internal/systemd"
	"github.com/zabriskije/sysdeck/internal/watch"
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
	a := newAuto(t)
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
	a := newAuto(t)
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

func TestScheduleHasAPruneTakeTheBuildCache(t *testing.T) {
	a := newAuto(t)
	cached := func() bool {
		list, _ := a.Prunable(t.Context())
		return slices.ContainsFunc(list, func(p Prunable) bool { return p.BuildCache })
	}
	if cached() {
		t.Error("the build cache is prunable at first")
	}
	s := DefaultSchedule
	s.RemoveBuildCache = true
	if err := a.SetSchedule(s); err != nil {
		t.Fatal(err)
	}
	if !cached() {
		t.Error("the build cache is not prunable once chosen")
	}
	a.PruneAll(t.Context())
	if cached() {
		t.Error("the build cache was left")
	}
}

func TestScheduleIsChecked(t *testing.T) {
	a := newAuto(t)
	for _, at := range []string{"24:00", "04:60", ""} {
		s := DefaultSchedule
		s.Prune.At = at
		if err := a.SetSchedule(s); err != ErrSchedule {
			t.Errorf("at %q: %v, want ErrSchedule", at, err)
		}
	}
}

func TestScheduleChangedInTheStoreCounts(t *testing.T) {
	kept := make(chan bool, 8)
	store := &memory{s: DefaultSchedule}
	NewAuto(t.Context(), &keeper{Runner: NewDemo(t.Context(), noUnits{}, time.Millisecond), kept: kept}, store)
	s := DefaultSchedule
	s.RemoveReplaced = false
	if err := store.SetSchedule(s); err != nil {
		t.Fatal(err)
	}
	deadline := time.After(5 * time.Second)
	for {
		select {
		case keep := <-kept:
			if keep {
				return
			}
		case <-deadline:
			t.Fatal("the runner was not told")
		}
	}
}

// keeper tells what KeepReplaced was given.
type keeper struct {
	Runner
	kept chan bool
}

func (k *keeper) KeepReplaced(keep bool) { k.kept <- keep }

// memory keeps a schedule.
type memory struct {
	mu      sync.Mutex
	s       Schedule
	watched watch.Latest[Schedule]
}

func (m *memory) Schedule() Schedule {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.s
}

func (m *memory) SetSchedule(s Schedule) error {
	m.mu.Lock()
	m.s = s
	m.mu.Unlock()
	m.watched.Publish(s)
	return nil
}

func (m *memory) WatchSchedule(ctx context.Context) <-chan Schedule { return m.watched.Watch(ctx) }

// newAuto is the demo's images on the default schedule.
func newAuto(t *testing.T) *Auto {
	return NewAuto(t.Context(), NewDemo(t.Context(), noUnits{}, time.Millisecond), &memory{s: DefaultSchedule})
}
