package metrics

import (
	"context"
	"slices"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

// counted is a Source that counts its readings.
type counted struct{ n atomic.Int32 }

func (c *counted) Info(context.Context) (Info, error)     { return Info{}, nil }
func (c *counted) Sample(context.Context) (Sample, error) { c.n.Add(1); return Sample{}, nil }

func TestRecorderReadsOftenOnlyForAnOpenPage(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, stop := context.WithCancel(t.Context())
		defer stop()
		src := &counted{}
		r := NewRecorder(ctx, src, Pace{Live: time.Second, Idle: time.Minute, Span: time.Hour}, nil)
		// What the alerts do: it asks for no more.
		r.Watch(ctx)
		readings := func(what string, d time.Duration, want int32) {
			t.Helper()
			before := src.n.Load()
			time.Sleep(d)
			synctest.Wait()
			if got := src.n.Load() - before; got != want {
				t.Errorf("%s: %d readings in %s, want %d", what, got, d, want)
			}
		}
		// Half a second off, so no reading falls on a check.
		readings("just started", time.Second+500*time.Millisecond, 1)
		readings("closed", 2*time.Minute+30*time.Second, 2)

		page, leave := context.WithCancel(ctx)
		r.Live(page)
		readings("just opened", time.Millisecond, 1)
		readings("open", 10*time.Second, 10)

		// Opened again right after a reading: not before the live pace.
		r.Live(page)
		readings("a second page", 500*time.Millisecond, 0)
		leave()
		synctest.Wait()
		readings("just closed", time.Second, 1)
		readings("closed again", 2*time.Minute, 2)
	})
}

// The points are thinned, and the last is always the latest reading.
func TestRecorderKeepsPointsApart(t *testing.T) {
	r := &Recorder{pace: Pace{Keep: 5 * time.Second, Span: time.Hour}}
	start := time.Now()
	for i := range 13 {
		r.add(Reading{Time: start.Add(time.Duration(i) * time.Second)})
	}
	var got []int
	for _, p := range r.History() {
		got = append(got, int(p.Time.Sub(start.Round(0)).Seconds()))
	}
	if want := []int{0, 5, 10, 12}; !slices.Equal(got, want) {
		t.Errorf("points at %v, want %v", got, want)
	}
}

func TestRecorderKeepsTheSpan(t *testing.T) {
	r := &Recorder{pace: Pace{Span: time.Minute}}
	start := time.Now()
	for i := range 5 {
		r.add(Reading{Time: start.Add(time.Duration(i) * 30 * time.Second), Sample: Sample{System: System{Usage: Usage{CPU: float64(i)}}}})
	}
	h := r.History()
	if len(h) != 3 || h[0].System.CPU != 2 || h[2].System.CPU != 4 {
		t.Fatalf("got %+v", h)
	}
}

// A sleep cannot be faked, so this checks that no point keeps a monotonic reading: == tells a
// time with one from the same time without.
func TestRecorderUsesTheWallClock(t *testing.T) {
	r := &Recorder{pace: Pace{Span: time.Hour}}
	r.add(Reading{Time: time.Now()})
	if p := r.History()[0]; p.Time != p.Time.Round(0) {
		t.Fatalf("point keeps the monotonic clock: %v", p.Time)
	}
}

func TestRecorderWatch(t *testing.T) {
	r := &Recorder{pace: Pace{Span: time.Hour}}
	r.add(Reading{Time: time.Now(), Sample: Sample{System: System{Usage: Usage{CPU: 1}}}})

	ctx, cancel := context.WithCancel(t.Context())
	w := r.Watch(ctx)
	if got := <-w; got.System.CPU != 1 {
		t.Fatalf("first: %v", got.System.CPU)
	}
	// One that falls behind gets only the newest.
	r.add(Reading{Time: time.Now(), Sample: Sample{System: System{Usage: Usage{CPU: 2}}}})
	r.add(Reading{Time: time.Now(), Sample: Sample{System: System{Usage: Usage{CPU: 3}}}})
	if got := <-w; got.System.CPU != 3 {
		t.Fatalf("behind: %v", got.System.CPU)
	}

	cancel()
	deadline := time.Now().Add(time.Second)
	for r.reading.Watchers() > 0 {
		if time.Now().After(deadline) {
			t.Fatal("watcher kept after its context ended")
		}
		time.Sleep(time.Millisecond)
	}
}

func TestPointKeepsTheStates(t *testing.T) {
	if p := PointOf(time.Now(), Sample{States: map[string]string{}}); p.States != nil {
		t.Errorf("states %v, want none when everything runs", p.States)
	}
	p := PointOf(time.Now(), Sample{States: map[string]string{"docker-a.service": "failed"}})
	if p.States["docker-a.service"] != "failed" {
		t.Errorf("states %v, want docker-a.service failed", p.States)
	}
}
