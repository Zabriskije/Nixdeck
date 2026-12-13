package journal

import (
	"context"
	"testing"
	"time"

	"github.com/zabriskije/sysdeck/internal/systemd"
)

func TestDemoFollow(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	units := systemd.NewDemo(ctx, time.Millisecond)
	d := NewDemo(units)
	if _, _, err := d.Follow(ctx, "docker-nope.service", time.Now().Add(-time.Hour), 10); err == nil {
		t.Fatal("followed a service that is not there")
	}
	page, lines, err := d.Follow(ctx, "docker-caddy.service", time.Now().Add(-time.Hour), 10)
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
	since := time.Now().Add(-10 * time.Minute)
	first, _, err := d.Follow(ctx, "docker-caddy.service", since, 10)
	if err != nil {
		t.Fatal(err)
	}
	older, err := d.Before(ctx, "docker-caddy.service", first.Lines[0].Cursor, since, 100)
	if err != nil {
		t.Fatal(err)
	}
	if older.More || len(older.Lines) == 0 {
		t.Fatalf("got %d older lines, more %v: want the rest of the 10 minutes, no more", len(older.Lines), older.More)
	}
	if last := older.Lines[len(older.Lines)-1]; !last.Time.Before(first.Lines[0].Time) || older.Lines[0].Time.Before(since) {
		t.Errorf("older lines from %v to %v, want between %v and %v", older.Lines[0].Time, last.Time, since, first.Lines[0].Time)
	}
	again, _ := d.Before(ctx, "docker-caddy.service", first.Lines[0].Cursor, since, 100)
	if again.Lines[0] != older.Lines[0] {
		t.Error("the past changed between two reads")
	}
}
