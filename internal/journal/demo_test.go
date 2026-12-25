package journal

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/zabriskije/sysdeck/internal/systemd"
)

func TestDemoFollow(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	units := systemd.NewDemo(ctx, time.Millisecond)
	d := NewDemo(units)
	if _, _, err := d.Follow(ctx, []string{"docker-nope.service"}, time.Now().Add(-time.Hour), 10); err == nil {
		t.Fatal("followed a service that is not there")
	}
	page, lines, err := d.Follow(ctx, []string{"docker-caddy.service"}, time.Now().Add(-time.Hour), 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Lines) != 10 || !page.More {
		t.Fatalf("past %d lines, more %v: want the last 10, and more", len(page.Lines), page.More)
	}
	if err := units.Act(ctx, "docker-caddy.service", systemd.Stop); err != nil {
		t.Fatal(err)
	}
	deadline := time.After(10 * time.Second)
	for {
		select {
		case e := <-lines:
			if e[0].Message == "Stopped Container caddy." {
				return
			}
		case <-deadline:
			t.Fatal("no line for the stop")
		}
	}
}

func TestDemoBefore(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	d := NewDemo(systemd.NewDemo(ctx, time.Millisecond))
	first, _, err := d.Follow(ctx, []string{"docker-caddy.service"}, time.Time{}, 10)
	if err != nil {
		t.Fatal(err)
	}
	older, err := d.Before(ctx, []string{"docker-caddy.service"}, first.Lines[0].Cursor, 100)
	if err != nil {
		t.Fatal(err)
	}
	if !older.More || len(older.Lines) != 100 {
		t.Fatalf("got %d older lines, more %v: want 100, and more", len(older.Lines), older.More)
	}
	if last := older.Lines[len(older.Lines)-1]; !last.Time.Before(first.Lines[0].Time) {
		t.Errorf("an older line at %v, not before %v", last.Time, first.Lines[0].Time)
	}
	const all = int(reach / step)
	if whole, err := d.Before(ctx, []string{"docker-caddy.service"}, first.Lines[0].Cursor, 2*all); err != nil || whole.More || len(whole.Lines) > all {
		t.Errorf("read back to the start: %d lines, more %v, %v; want at most %d, and no more", len(whole.Lines), whole.More, err, all)
	}
	again, _ := d.Before(ctx, []string{"docker-caddy.service"}, first.Lines[0].Cursor, 100)
	if again.Lines[0] != older.Lines[0] {
		t.Error("the past changed between two reads")
	}
}

func TestDemoGroup(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	d := NewDemo(systemd.NewDemo(ctx, time.Millisecond))
	units := []string{"docker-caddy.service", "docker-glance.service"}
	first, _, err := d.Follow(ctx, units, time.Time{}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Lines) != 10 || !first.More {
		t.Fatalf("got %d lines, more %v: want the last 10, and more", len(first.Lines), first.More)
	}
	older, err := d.Before(ctx, units, first.Lines[0].Cursor, 1000)
	if err != nil {
		t.Fatal(err)
	}
	all := append(older.Lines, first.Lines...)
	if !slices.IsSortedFunc(all, func(a, b Entry) int { return a.Time.Compare(b.Time) }) {
		t.Fatal("lines out of order")
	}
	seen := map[string]bool{}
	for _, e := range all {
		seen[e.Unit] = true
	}
	if !seen[units[0]] || !seen[units[1]] || len(seen) != 2 {
		t.Errorf("lines from %v, want both units", seen)
	}
	if last := older.Lines[len(older.Lines)-1]; !last.Time.Before(first.Lines[0].Time) {
		t.Errorf("an older line at %v, not before %v", last.Time, first.Lines[0].Time)
	}
}
