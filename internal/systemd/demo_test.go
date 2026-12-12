package systemd

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"
)

// never keeps the demo's own clock out of the tests, which step it by hand.
const never = time.Hour

func TestDemoUnitsAreSorted(t *testing.T) {
	units, _ := NewDemo(t.Context(), never).Units(t.Context())
	if len(units) == 0 || !slices.IsSortedFunc(units, func(a, b Unit) int {
		return strings.Compare(a.Name, b.Name)
	}) {
		t.Fatalf("got %v", units)
	}
}

func TestDemoStopsAndStartsThroughSystemdStates(t *testing.T) {
	d := NewDemo(t.Context(), never)
	changes, _ := d.Watch(t.Context())

	d.step() // one running service starts to stop
	first := <-changes
	if first.Unit.ActiveState != "deactivating" {
		t.Fatalf("first step: %+v", first)
	}
	d.step() // it stops, and another starts to stop
	var stopped bool
	for range 2 {
		c := <-changes
		if c.Unit.Name == first.Unit.Name && c.Unit.ActiveState == "inactive" {
			stopped = true
		}
	}
	if !stopped {
		t.Fatalf("%s did not stop", first.Unit.Name)
	}
}

func TestDemoWatchEndsWithContext(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	changes, _ := NewDemo(t.Context(), never).Watch(ctx)
	cancel()
	select {
	case _, open := <-changes:
		if open {
			t.Fatal("got a change after the end")
		}
	case <-time.After(time.Second):
		t.Fatal("the channel stayed open")
	}
}
