package metrics

import (
	"context"
	"testing"
	"time"
)

func TestRecorderKeepsTheSpan(t *testing.T) {
	r := &Recorder{span: time.Minute, watchers: map[chan Reading]struct{}{}}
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
	r := &Recorder{span: time.Hour, watchers: map[chan Reading]struct{}{}}
	r.add(Reading{Time: time.Now()})
	if p := r.History()[0]; p.Time != p.Time.Round(0) {
		t.Fatalf("point keeps the monotonic clock: %v", p.Time)
	}
}

func TestRecorderWatch(t *testing.T) {
	r := &Recorder{span: time.Hour, watchers: map[chan Reading]struct{}{}}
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
	for {
		r.mu.Lock()
		n := len(r.watchers)
		r.mu.Unlock()
		if n == 0 {
			break
		}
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
