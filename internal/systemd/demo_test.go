package systemd

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

// settle is how long the tests' demo takes to start or stop a service.
const settle = time.Millisecond

func TestDemoUnitsAreSorted(t *testing.T) {
	units, _ := NewDemo(t.Context(), settle).Units(t.Context())
	if len(units) == 0 || !slices.IsSortedFunc(units, func(a, b Unit) int {
		return strings.Compare(a.Name, b.Name)
	}) {
		t.Fatalf("got %v", units)
	}
}

func TestDemoChangesOnlyWhenActedOn(t *testing.T) {
	d := NewDemo(t.Context(), settle)
	changes, _ := d.Watch(t.Context())
	select {
	case c := <-changes:
		t.Fatalf("changed by itself: %+v", c)
	case <-time.After(50 * time.Millisecond):
	}
	units, _ := d.Units(t.Context())
	var failed int
	for _, u := range units {
		if u.ActiveState == "failed" {
			failed++
		}
	}
	if failed != 1 {
		t.Errorf("%d failed, want one to show the state", failed)
	}
}

func TestDemoWatchEndsWithContext(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	changes, _ := NewDemo(t.Context(), settle).Watch(ctx)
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

func TestDemoActs(t *testing.T) {
	d := NewDemo(t.Context(), settle)
	changes, _ := d.Watch(t.Context())
	if err := d.Act(t.Context(), "docker-caddy.service", Stop); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"deactivating", "inactive"} {
		if c := <-changes; c.Unit.Name != "docker-caddy.service" || c.Unit.ActiveState != want {
			t.Fatalf("got %+v, want %s", c, want)
		}
	}
	if err := d.Act(t.Context(), "docker-jellyfin.service", Start); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"activating", "active"} {
		if c := <-changes; c.Unit.Name != "docker-jellyfin.service" || c.Unit.ActiveState != want {
			t.Fatalf("got %+v, want %s", c, want)
		}
	}
	if err := d.Act(t.Context(), "nope.service", Start); !errors.Is(err, ErrNoUnit) {
		t.Fatalf("got %v", err)
	}
}
