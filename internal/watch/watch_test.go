package watch

import (
	"context"
	"testing"
	"time"
)

func TestLatest(t *testing.T) {
	var l Latest[int]
	ctx, cancel := context.WithCancel(t.Context())
	w := l.Watch(ctx)
	select {
	case v := <-w:
		t.Fatalf("got %d before any value", v)
	default:
	}
	l.Publish(1)
	if v := <-w; v != 1 {
		t.Fatalf("first: %d", v)
	}
	// One that falls behind gets only the newest.
	l.Publish(2)
	l.Publish(3)
	if v := <-w; v != 3 {
		t.Fatalf("behind: %d", v)
	}
	// A new watcher gets the latest at once.
	if v := <-l.Watch(t.Context()); v != 3 {
		t.Fatalf("late watcher: %d", v)
	}

	cancel()
	deadline := time.Now().Add(time.Second)
	for l.Watchers() > 1 {
		if time.Now().After(deadline) {
			t.Fatal("watcher kept after its context ended")
		}
		time.Sleep(time.Millisecond)
	}
}

func TestFeed(t *testing.T) {
	var f Feed[int]
	f.Publish(1)
	w := f.Watch(t.Context())
	f.Publish(2)
	f.Publish(3)
	for _, want := range []int{2, 3} {
		if v := <-w; v != want {
			t.Fatalf("got %d, want %d", v, want)
		}
	}
	select {
	case v := <-w:
		t.Fatalf("got %d, want nothing more", v)
	default:
	}
}
