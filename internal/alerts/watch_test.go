package alerts

import (
	"slices"
	"testing"
	"time"

	"github.com/zabriskije/sysdeck/internal/auth"
	"github.com/zabriskije/sysdeck/internal/containers"
	"github.com/zabriskije/sysdeck/internal/images"
	"github.com/zabriskije/sysdeck/internal/metrics"
)

// testWatcher watches with the events given, on a clock the test moves.
func testWatcher(t *testing.T, e Events) (*watcher, chan Message, *time.Time) {
	t.Helper()
	a := New(newMemory(), nil, &fakeSender{})
	if err := a.SetEvents(e); err != nil {
		t.Fatal(err)
	}
	out := make(chan Message, 16)
	w := newWatcher(a, "host", out)
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	w.now = func() time.Time { return now }
	return w, out, &now
}

func texts(out chan Message) []string {
	var got []string
	for {
		select {
		case m := <-out:
			got = append(got, m.Text)
		default:
			return got
		}
	}
}

func reading(at time.Time, states map[string]string, running ...string) metrics.Reading {
	r := metrics.Reading{Time: at}
	r.States = states
	r.Units = map[string]metrics.Usage{}
	for _, u := range running {
		r.Units[u] = metrics.Usage{}
	}
	r.System.MemoryTotal = 100
	r.System.DiskTotal = 100
	return r
}

// minutes hands over n readings a minute apart, moving the clock after each.
func minutes(w *watcher, now *time.Time, n int, states map[string]string, running ...string) {
	for range n {
		w.onReading(reading(*now, states, running...))
		*now = now.Add(time.Minute)
	}
}

func TestFailedAlertsOnceAndRecovers(t *testing.T) {
	w, out, now := testWatcher(t, DefaultEvents)
	const app, db = "docker-app.service", "docker-db.service"
	// What holds at first does not alert.
	minutes(w, now, 1, map[string]string{db: "failed"}, app)
	minutes(w, now, holdsFor-1, map[string]string{app: "failed", db: "failed"})
	if got := texts(out); len(got) != 0 {
		t.Fatalf("too early: %q", got)
	}
	minutes(w, now, 2, map[string]string{app: "failed", db: "failed"})
	minutes(w, now, 1, nil, app)
	if got := texts(out); len(got) != 2 || got[0] != "app failed." || got[1] != "app is running again." {
		t.Fatalf("got %q", got)
	}
	// Failing again within the cooldown keeps quiet, and so does its recovery.
	minutes(w, now, holdsFor, map[string]string{app: "failed"})
	minutes(w, now, 1, nil, app)
	if got := texts(out); len(got) != 0 {
		t.Fatalf("within the cooldown: %q", got)
	}
	*now = now.Add(cooldown)
	minutes(w, now, holdsFor, map[string]string{app: "failed"})
	if got := texts(out); len(got) != 1 {
		t.Fatalf("after the cooldown: %q", got)
	}
}

func TestFailedAndBackDoesNotAlert(t *testing.T) {
	w, out, now := testWatcher(t, DefaultEvents)
	const app = "docker-app.service"
	minutes(w, now, 1, nil, app)
	for range 3 {
		minutes(w, now, holdsFor-1, map[string]string{app: "failed"})
		minutes(w, now, 1, nil, app)
	}
	if got := texts(out); len(got) != 0 {
		t.Fatalf("got %q", got)
	}
}

// With a page open the readings come every 2 seconds: what alerts, and when, is the same.
func TestAnOpenPageDoesNotChangeTheAlerts(t *testing.T) {
	e := DefaultEvents
	e.CPU = Threshold{On: true, Above: 80, Minutes: 5}
	w, out, now := testWatcher(t, e)
	const app = "docker-app.service"
	start := *now
	var when []time.Duration
	for second := 0; second < 7*60; second += 2 {
		*now = start.Add(time.Duration(second) * time.Second)
		states, running := map[string]string{app: "failed"}, []string(nil)
		if second < 30 {
			states, running = nil, []string{app}
		}
		r := reading(*now, states, running...)
		// Busy but for a moment now and then.
		r.System.CPU = 95
		if second%20 == 18 {
			r.System.CPU = 20
		}
		w.onReading(r)
		for range texts(out) {
			when = append(when, now.Sub(start).Round(time.Minute))
		}
	}
	if want := []time.Duration{3 * time.Minute, 5 * time.Minute}; !slices.Equal(when, want) {
		t.Fatalf("alerts after %v, want %v: the container, then the CPU", when, want)
	}
}

func TestRestartsAlertOnceUntilTheyStop(t *testing.T) {
	e := DefaultEvents
	e.Restarts = Restarts{On: true, Times: 3, Minutes: 30}
	w, out, now := testWatcher(t, e)
	const app = "docker-app.service"
	count := 7
	w.restarts = func() map[string]int { return map[string]int{app: count} }
	expect := func(what string, want ...string) {
		t.Helper()
		if got := texts(out); !slices.Equal(got, want) {
			t.Fatalf("%s: got %q, want %q", what, got, want)
		}
	}
	// Those before the app started do not count.
	minutes(w, now, 2, nil, app)
	expect("at first")

	// One every 10 minutes: the third is within 30, and those after it say nothing more.
	for range 2 {
		count++
		minutes(w, now, 10, nil, app)
	}
	expect("two")
	count++
	minutes(w, now, 1, nil, app)
	expect("three", "app keeps restarting: 3 times in the last 30 minutes.")
	for range 6 {
		minutes(w, now, 14, nil, app)
		count++
	}
	minutes(w, now, 1, nil, app)
	expect("slower, but still")
	minutes(w, now, 29, nil, app)
	expect("almost over")
	minutes(w, now, 1, nil, app)
	expect("over")

	// Many at once alert at the next check. The user's own start begins again, quietly.
	count += 12
	minutes(w, now, 1, nil, app)
	expect("many", "app keeps restarting: 12 times in the last 30 minutes.")
	count = 0
	minutes(w, now, 40, nil, app)
	expect("started by the user")
	count = 2
	minutes(w, now, 1, nil, app)
	expect("two since")
}

func TestRestartsThatDoNotAlert(t *testing.T) {
	const app = "docker-app.service"
	for name, c := range map[string]struct {
		on     bool
		muted  []string
		states map[string]string
	}{
		"off":   {on: false},
		"muted": {on: true, muted: []string{app}},
		// Systemd gave up: that it failed says it.
		"failed": {on: true, states: map[string]string{app: "failed"}},
	} {
		e := DefaultEvents
		e.Failed = false
		e.Restarts.On = c.on
		w, out, now := testWatcher(t, e)
		if err := w.a.SetMuted(c.muted, true); err != nil {
			t.Fatal(err)
		}
		count := 0
		w.restarts = func() map[string]int { return map[string]int{app: count} }
		minutes(w, now, 1, nil, app)
		count = 9
		minutes(w, now, 5, c.states)
		if got := texts(out); len(got) != 0 {
			t.Errorf("%s: got %q", name, got)
		}
	}
}

func TestEventOffDoesNotAlert(t *testing.T) {
	e := DefaultEvents
	e.Failed = false
	w, out, now := testWatcher(t, e)
	minutes(w, now, 1, nil)
	minutes(w, now, holdsFor, map[string]string{"docker-app.service": "failed"})
	minutes(w, now, 1, nil, "docker-app.service")
	if got := texts(out); len(got) != 0 {
		t.Fatalf("got %q", got)
	}
}

func TestUnhealthy(t *testing.T) {
	w, out, now := testWatcher(t, DefaultEvents)
	const app = "docker-app.service"
	health := func(n int, h containers.Health) {
		for range n {
			r := reading(*now, nil, app)
			r.Health = map[string]containers.Health{app: h}
			w.onReading(r)
			*now = now.Add(time.Minute)
		}
	}
	health(1, containers.Health{Status: "healthy"})
	health(holdsFor-1, containers.Health{Status: "unhealthy"})
	if got := texts(out); len(got) != 0 {
		t.Fatalf("too early: %q", got)
	}
	health(1, containers.Health{Status: "unhealthy", Output: "curl: refused\n"})
	health(1, containers.Health{Status: "healthy"})
	got := texts(out)
	if len(got) != 2 || got[0] != "app is unhealthy: curl: refused" || got[1] != "app is healthy again." {
		t.Fatalf("got %q", got)
	}
}

func TestThresholdWaitsItsMinutes(t *testing.T) {
	e := DefaultEvents
	e.CPU = Threshold{On: true, Above: 80, Minutes: 5}
	e.Disk = Threshold{On: true, Above: 90}
	w, out, now := testWatcher(t, e)
	at := *now
	busy := func(cpu float64, disk uint64) {
		r := reading(at, nil)
		r.System.CPU = cpu
		r.System.DiskUsed = disk
		w.onReading(r)
		at = at.Add(time.Minute)
	}
	for range 5 {
		busy(95, 10)
	}
	if got := texts(out); len(got) != 0 {
		t.Fatalf("before 5 minutes: %q", got)
	}
	busy(95, 95)
	got := texts(out)
	if len(got) != 2 || got[0] != "CPU has been above 80% for 5 minutes: now 95%." || got[1] != "Disk space is above 90%: now 95%." {
		t.Fatalf("got %q", got)
	}
	busy(20, 95)
	if got := texts(out); len(got) != 1 || got[0] != "CPU is back under 80%: now 20%." {
		t.Fatalf("got %q", got)
	}
	// A dip starts the minutes again.
	busy(95, 95)
	busy(20, 95)
	busy(95, 95)
	if got := texts(out); len(got) != 0 {
		t.Fatalf("after a dip: %q", got)
	}
}

func TestTemperature(t *testing.T) {
	e := DefaultEvents
	e.Temp = Threshold{On: true, Above: 80, Minutes: 1}
	w, out, now := testWatcher(t, e)
	at := *now
	hot := func(temp *float64) {
		r := reading(at, nil)
		r.System.Temp = temp
		w.onReading(r)
		at = at.Add(time.Minute)
	}
	c := func(v float64) *float64 { return &v }
	hot(c(85))
	hot(c(86))
	hot(nil)
	hot(c(60))
	got := texts(out)
	if len(got) != 2 || got[0] != "Temperature has been above 80 °C for 1 minute: now 86 °C." || got[1] != "Temperature is back under 80 °C: now 60 °C." {
		t.Fatalf("got %q", got)
	}
}

func TestUpdates(t *testing.T) {
	e := DefaultEvents
	e.UpdateFound = true
	w, out, _ := testWatcher(t, e)
	w.onUpdates(images.Updates{Units: map[string]images.State{"docker-old.service": {Status: "available"}}})
	w.onUpdates(images.Updates{Units: map[string]images.State{
		"docker-old.service": {Status: "available"},
		"docker-a.service":   {Status: "available", Version: "1.2"},
		"docker-b.service":   {Status: "available"},
	}})
	w.onUpdates(images.Updates{Units: map[string]images.State{
		"docker-a.service": {Status: "failed", Error: "pull denied"},
	}})
	got := texts(out)
	if len(got) != 2 || got[0] != "Updates found: a (1.2), b." || got[1] != "Could not update a: pull denied" {
		t.Fatalf("got %q", got)
	}
}

func TestMutedContainerDoesNotAlert(t *testing.T) {
	e := DefaultEvents
	e.UpdateFound = true
	w, out, now := testWatcher(t, e)
	const muted, other = "docker-muted.service", "docker-other.service"
	if err := w.a.SetMuted([]string{muted}, true); err != nil {
		t.Fatal(err)
	}
	minutes(w, now, 1, nil, muted, other)
	minutes(w, now, holdsFor, map[string]string{muted: "failed", other: "failed"})
	minutes(w, now, 1, nil, muted, other)
	w.onUpdates(images.Updates{Units: map[string]images.State{}})
	w.onUpdates(images.Updates{Units: map[string]images.State{
		muted: {Status: "available"},
		other: {Status: "available"},
	}})
	got := texts(out)
	want := []string{"other failed.", "other is running again.", "Updates found: other."}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestSignInAlertsEachTime(t *testing.T) {
	w, out, _ := testWatcher(t, DefaultEvents)
	w.onSignIn(auth.Session{ID: "a", Browser: "Firefox on macOS", IP: "192.168.1.20"})
	w.onSignIn(auth.Session{ID: "b", Browser: "Safari on iOS", IP: "192.168.1.21"})
	off := DefaultEvents
	off.SignIn = false
	if err := w.a.SetEvents(off); err != nil {
		t.Fatal(err)
	}
	w.onSignIn(auth.Session{ID: "c", Browser: "Chrome on Linux", IP: "192.168.1.22"})
	got := texts(out)
	want := []string{"New sign-in from 192.168.1.20 (Firefox on macOS).", "New sign-in from 192.168.1.21 (Safari on iOS)."}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("got %q, want %q", got, want)
	}
}
