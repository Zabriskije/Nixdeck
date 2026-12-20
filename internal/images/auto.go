package images

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"sync"
	"time"
)

// Daily is whether something runs by itself, every day at At (15:04) on the machine's clock.
type Daily struct {
	On bool   `json:"on"`
	At string `json:"at"`
}

// Schedule is what the images do by themselves: whether an update, by hand or not, removes the
// image it replaced, and when the images update and are pruned of those no container needs.
type Schedule struct {
	RemoveReplaced bool  `json:"removeReplaced"`
	Update         Daily `json:"update"`
	Prune          Daily `json:"prune"`
}

// DefaultSchedule is the one at first: replaced images removed, nothing by itself.
var DefaultSchedule = Schedule{RemoveReplaced: true, Update: Daily{At: "04:00"}, Prune: Daily{At: "05:00"}}

// ErrSchedule is a schedule with a time that is not one.
var ErrSchedule = errors.New("the time is not one, as 04:30")

func (s Schedule) valid() bool {
	for _, at := range []string{s.Update.At, s.Prune.At} {
		if _, err := time.Parse("15:04", at); err != nil {
			return false
		}
	}
	return true
}

// Runner is what a schedule runs: Manager, or Demo.
type Runner interface {
	Watch(ctx context.Context) <-chan Updates
	Check()
	Update(unit string) error
	Prunable(ctx context.Context) ([]Prunable, error)
	Prune(ctx context.Context, ids []string) (int64, error)
	KeepReplaced(keep bool)
}

// Auto is a Runner that also runs by itself, as its schedule says, kept in a file.
type Auto struct {
	Runner
	ctx     context.Context
	file    string
	mu      sync.Mutex
	s       Schedule
	changed chan struct{}
}

// NewAuto runs r as the schedule in file says (empty: none kept, DefaultSchedule until set),
// until ctx ends.
func NewAuto(ctx context.Context, r Runner, file string) (*Auto, error) {
	a := &Auto{Runner: r, ctx: ctx, file: file, s: DefaultSchedule, changed: make(chan struct{}, 1)}
	if file != "" {
		b, err := os.ReadFile(file)
		switch {
		case err == nil:
			// One the app cannot read leaves the default, rather than stop it; what it does not
			// say keeps the default's.
			s := DefaultSchedule
			if err := json.Unmarshal(b, &s); err != nil || !s.valid() {
				slog.Warn("ignoring the updates' schedule: it is not one", "file", file)
			} else {
				a.s = s
			}
		case !errors.Is(err, fs.ErrNotExist):
			return nil, err
		}
	}
	r.KeepReplaced(!a.s.RemoveReplaced)
	go a.loop()
	return a, nil
}

// Schedule says what the images do by themselves.
func (a *Auto) Schedule() Schedule {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.s
}

// SetSchedule chooses it, and keeps it.
func (a *Auto) SetSchedule(s Schedule) error {
	if !s.valid() {
		return ErrSchedule
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.file != "" {
		b, err := json.MarshalIndent(s, "", "  ")
		if err != nil {
			return err
		}
		// Through a temporary file, so a crash never leaves half of one.
		if err := os.WriteFile(a.file+".tmp", b, 0o600); err != nil {
			return err
		}
		if err := os.Rename(a.file+".tmp", a.file); err != nil {
			return err
		}
	}
	a.s = s
	a.KeepReplaced(!s.RemoveReplaced)
	select {
	case a.changed <- struct{}{}:
	default:
	}
	return nil
}

// next is the first time at at (15:04, valid) after now.
func next(now time.Time, at string) time.Time {
	clock, _ := time.Parse("15:04", at)
	t := time.Date(now.Year(), now.Month(), now.Day(), clock.Hour(), clock.Minute(), 0, 0, now.Location())
	if !t.After(now) {
		t = t.AddDate(0, 0, 1)
	}
	return t
}

// timer fires at d's next time, or never when it is off; stop ends it.
func timer(d Daily) (fire <-chan time.Time, stop func()) {
	if !d.On {
		return nil, func() {}
	}
	t := time.NewTimer(time.Until(next(time.Now(), d.At)))
	return t.C, func() { t.Stop() }
}

// loop runs one at a time: a prune due while the updates run follows them, its timer kept.
func (a *Auto) loop() {
	s := a.Schedule()
	update, stopUpdate := timer(s.Update)
	prune, stopPrune := timer(s.Prune)
	for {
		select {
		case <-a.ctx.Done():
			stopUpdate()
			stopPrune()
			return
		case <-a.changed:
			stopUpdate()
			stopPrune()
			s = a.Schedule()
			update, stopUpdate = timer(s.Update)
			prune, stopPrune = timer(s.Prune)
		case <-update:
			a.Run(a.ctx)
			update, stopUpdate = timer(a.Schedule().Update)
		case <-prune:
			a.PruneAll(a.ctx)
			prune, stopPrune = timer(a.Schedule().Prune)
		}
	}
}

// Run checks for updates and takes every one found, waiting for them to end.
func (a *Auto) Run(ctx context.Context) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	watch := a.Watch(ctx)
	start := time.Now()
	a.Check()
	u, ok := waitFor(ctx, watch, func(u Updates) bool { return !u.Checking && !u.Checked.Before(start) })
	if !ok {
		return
	}
	taken := false
	for unit, s := range u.Units {
		if s.Status == "updating" {
			continue
		}
		if err := a.Update(unit); err == nil {
			taken = true
		} else if !errors.Is(err, ErrNoUpdate) {
			slog.Error("update a container's image by itself", "unit", unit, "error", err)
		}
	}
	// Update says updating before it returns, so what waits here is no older than that.
	if taken {
		waitFor(ctx, watch, func(u Updates) bool {
			for _, s := range u.Units {
				if s.Status == "updating" {
					return false
				}
			}
			return true
		})
	}
}

// PruneAll removes every image no container needs; the runner holds it while updates run.
func (a *Auto) PruneAll(ctx context.Context) {
	list, err := a.Prunable(ctx)
	if err != nil {
		slog.Error("list the images to prune by itself", "error", err)
		return
	}
	ids := make([]string, len(list))
	for i, p := range list {
		ids[i] = p.ID
	}
	if len(ids) == 0 {
		return
	}
	if _, err := a.Prune(ctx, ids); err != nil {
		slog.Error("prune the images by itself", "error", err)
	}
}

// waitFor reads watch until ready says yes to what it says, or ctx ends.
func waitFor(ctx context.Context, watch <-chan Updates, ready func(Updates) bool) (Updates, bool) {
	for {
		select {
		case <-ctx.Done():
			return Updates{}, false
		case u := <-watch:
			if ready(u) {
				return u, true
			}
		}
	}
}
