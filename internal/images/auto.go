package images

import (
	"context"
	"errors"
	"log/slog"
	"time"
)

// Daily is whether something runs by itself, every day at At (15:04) on the machine's clock.
type Daily struct {
	On bool   `json:"on"`
	At string `json:"at"`
}

// Schedule is what the images do: whether an update removes the image it replaced and a prune the
// build cache, both by hand or not, and when the images update and are pruned by themselves of
// those no container needs.
type Schedule struct {
	RemoveReplaced   bool  `json:"removeReplaced"`
	RemoveBuildCache bool  `json:"removeBuildCache"`
	Update           Daily `json:"update"`
	Prune            Daily `json:"prune"`
}

// DefaultSchedule is the one at first: replaced images removed, nothing by itself.
var DefaultSchedule = Schedule{RemoveReplaced: true, Update: Daily{At: "05:00"}, Prune: Daily{At: "05:30"}}

// ErrSchedule is a schedule with a time that is not one.
var ErrSchedule = errors.New("the time must be written as `04:30`")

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
	PruneBuildCache(on bool)
}

// Schedules keeps the schedule: settings.Store.
type Schedules interface {
	Schedule() Schedule
	SetSchedule(s Schedule) error
	// WatchSchedule hands over the schedule at once and then on each change, until ctx ends.
	WatchSchedule(ctx context.Context) <-chan Schedule
}

// Auto is a Runner that also runs by itself, as its schedule says.
type Auto struct {
	Runner
	ctx   context.Context
	store Schedules
}

// NewAuto runs r as the schedule in store says, also when it changes there, until ctx ends.
func NewAuto(ctx context.Context, r Runner, store Schedules) *Auto {
	a := &Auto{Runner: r, ctx: ctx, store: store}
	a.apply(store.Schedule())
	go a.loop()
	return a
}

// apply tells the runner what s says of every update and prune, by hand or not.
func (a *Auto) apply(s Schedule) {
	a.KeepReplaced(!s.RemoveReplaced)
	a.PruneBuildCache(s.RemoveBuildCache)
}

// Schedule says what the images do by themselves.
func (a *Auto) Schedule() Schedule { return a.store.Schedule() }

// SetSchedule chooses it, and keeps it.
func (a *Auto) SetSchedule(s Schedule) error {
	if !s.valid() {
		return ErrSchedule
	}
	if err := a.store.SetSchedule(s); err != nil {
		return err
	}
	a.apply(s)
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
	changed := a.store.WatchSchedule(a.ctx)
	s := a.Schedule()
	update, stopUpdate := timer(s.Update)
	prune, stopPrune := timer(s.Prune)
	for {
		select {
		case <-a.ctx.Done():
			stopUpdate()
			stopPrune()
			return
		case <-changed:
			// What is there now: the one handed over may be older than the last set.
			s = a.Schedule()
			a.apply(s)
			stopUpdate()
			stopPrune()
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

// PruneAll removes all that is prunable; the runner holds it while updates run.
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
	_, err = a.Prune(ctx, ids)
	// What it left it logged itself.
	if _, left := errors.AsType[*NotRemoved](err); err != nil && !left {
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
