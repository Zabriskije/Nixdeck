package alerts

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/zabriskije/nixdeck/internal/auth"
	"github.com/zabriskije/nixdeck/internal/images"
	"github.com/zabriskije/nixdeck/internal/metrics"
	"github.com/zabriskije/nixdeck/internal/systemd"
)

// Sources are what the alerts watch; a nil one is not there.
type Sources struct {
	Stats interface {
		Info(ctx context.Context) (metrics.Info, error)
		Watch(ctx context.Context) <-chan metrics.Reading
	}
	Updates interface {
		Watch(ctx context.Context) <-chan images.Updates
	}
	SignIns interface {
		WatchSignIns(ctx context.Context) <-chan auth.Session
	}
	Restarts RestartCounter
}

// RestartCounter says how many times each service was restarted by itself, counted since it was
// last started otherwise.
type RestartCounter interface {
	Restarts(ctx context.Context) (map[string]int, error)
}

// cooldown is how long an alert keeps from sending again: a container that fails over and over
// alerts once in it, and so does its recovery.
const cooldown = 10 * time.Minute

// The readings come more often while a page is open, and what alerts must not depend on it: they
// are checked once a minute, the numbers by their mean since the last check. checkEvery is a
// little less, so a reading a minute after another is never early.
const checkEvery = 59 * time.Second

// holdsFor is how many checks in a row find a container failed or unhealthy before it alerts: one
// that comes back by itself does not.
const holdsFor = 3

// mean is a number's over the readings, each counted for the time it covers.
type mean struct{ sum, weight float64 }

func (m *mean) add(v, weight float64) {
	m.sum += v * weight
	m.weight += weight
}

// watcher turns what the sources say into alerts. What holds when it starts is where it starts
// from: it alerts on what changes.
type watcher struct {
	a     *Alerts
	title string
	out   chan<- Message
	now   func() time.Time
	// active holds the problems that hold, sent says which of them alerted, last when each key
	// last alerted.
	active map[string]bool
	sent   map[string]bool
	last   map[string]time.Time
	// above holds since when each threshold is passed, found how many checks in a row found each
	// problem not alerted yet.
	above map[string]time.Time
	found map[string]int
	// read is when the last reading was, checked when the last check; means are the numbers since.
	read, checked time.Time
	means         map[string]*mean
	// restarts reads the counts (nil: not known), counted is the last read, and restarted what was
	// added to each since.
	restarts  func() map[string]int
	counted   map[string]int
	restarted map[string][]restarted
	// updates is the last, nil before the first.
	updates *images.Updates
}

// restarted is how many restarts a check found.
type restarted struct {
	at    time.Time
	times int
}

// Watch alerts through a on what the sources say, until ctx ends.
func Watch(ctx context.Context, a *Alerts, src Sources) {
	out := make(chan Message, 64)
	w := newWatcher(a, hostname(ctx, src), out)
	if src.Restarts != nil {
		w.restarts = func() map[string]int {
			counts, err := src.Restarts.Restarts(ctx)
			if err != nil && ctx.Err() == nil {
				slog.Warn("could not read the containers' restarts", "error", err)
			}
			return counts
		}
	}
	// One at a time, in order, so a recovery never arrives before its problem.
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case m := <-out:
				a.Send(ctx, m)
			}
		}
	}()
	var readings <-chan metrics.Reading
	if src.Stats != nil {
		readings = src.Stats.Watch(ctx)
	}
	var updates <-chan images.Updates
	if src.Updates != nil {
		updates = src.Updates.Watch(ctx)
	}
	var signIns <-chan auth.Session
	if src.SignIns != nil {
		signIns = src.SignIns.WatchSignIns(ctx)
	}
	for {
		select {
		case <-ctx.Done():
			return
		case r := <-readings:
			w.onReading(r)
		case u := <-updates:
			w.onUpdates(u)
		case s := <-signIns:
			w.onSignIn(s)
		}
	}
}

func hostname(ctx context.Context, src Sources) string {
	if src.Stats != nil {
		if info, err := src.Stats.Info(ctx); err == nil && info.Hostname != "" {
			return info.Hostname
		}
	}
	name, _ := os.Hostname()
	return name
}

func newWatcher(a *Alerts, title string, out chan<- Message) *watcher {
	return &watcher{
		a: a, title: title, out: out, now: time.Now,
		active: map[string]bool{}, sent: map[string]bool{}, last: map[string]time.Time{}, above: map[string]time.Time{},
		found: map[string]int{}, means: map[string]*mean{},
		restarts: func() map[string]int { return nil }, counted: map[string]int{}, restarted: map[string][]restarted{},
	}
}

// send alerts unless the key alerted within the cooldown, and says whether it did.
func (w *watcher) send(key, text string, problem bool) bool {
	now := w.now()
	if t, ok := w.last[key]; ok && now.Sub(t) < cooldown {
		return false
	}
	w.last[key] = now
	select {
	case w.out <- Message{Title: w.title, Text: text, Problem: problem}:
	default:
		// The channels fall behind: what does not fit is lost rather than block the watch.
	}
	return true
}

// start marks a problem as holding, alerting when on and it did not hold already.
func (w *watcher) start(key string, on bool, text string) {
	if w.active[key] {
		return
	}
	w.active[key] = true
	w.sent[key] = on && w.send(key, text, true)
}

// end marks it as over, alerting with text (empty: none) when its start alerted.
func (w *watcher) end(key, text string) {
	if !w.active[key] {
		return
	}
	delete(w.active, key)
	if w.sent[key] && text != "" {
		w.send(key+":end", text, false)
	}
	delete(w.sent, key)
}

// onReading counts the reading, and checks once a minute.
func (w *watcher) onReading(r metrics.Reading) {
	// A first reading, or a clock set back, covers no known time.
	weight := r.Time.Sub(w.read).Seconds()
	if w.read.IsZero() || weight <= 0 {
		weight = 1
	}
	w.read = r.Time
	w.count(r.System, weight)
	if since := r.Time.Sub(w.checked); !w.checked.IsZero() && since >= 0 && since < checkEvery {
		return
	}
	w.check(r, w.checked.IsZero())
	w.checked = r.Time
	clear(w.means)
}

// count adds the numbers a reading knows to their means.
func (w *watcher) count(s metrics.System, weight float64) {
	add := func(key string, v float64) {
		if w.means[key] == nil {
			w.means[key] = &mean{}
		}
		w.means[key].add(v, weight)
	}
	known := func(what string) bool { return !slices.Contains(s.Unknown, what) }
	if known("cpu") {
		add("cpu", s.CPU)
	}
	if known("memory") && s.MemoryTotal > 0 {
		add("memory", float64(s.Memory)/float64(s.MemoryTotal)*100)
	}
	if s.Temp != nil {
		add("temp", *s.Temp)
	}
	if known("space") && s.DiskTotal > 0 {
		add("disk", float64(s.DiskUsed)/float64(s.DiskTotal)*100)
	}
}

// check alerts on the containers as r says they are, and on the numbers since the last check.
func (w *watcher) check(r metrics.Reading, first bool) {
	e := w.a.Events()
	muted := w.a.Muted()
	holds := map[string]bool{}
	for unit, state := range r.States {
		if state == "failed" {
			on := e.Failed && !slices.Contains(muted, unit)
			holds["failed:"+unit] = true
			w.mark("failed:"+unit, first, on, fmt.Sprintf("%s failed.", systemd.DisplayName(unit)))
		}
	}
	for unit, h := range r.Health {
		if h.Status == "unhealthy" {
			text := fmt.Sprintf("%s is unhealthy.", systemd.DisplayName(unit))
			if out := strings.TrimSpace(h.Output); out != "" {
				text = fmt.Sprintf("%s is unhealthy: %s", systemd.DisplayName(unit), out)
			}
			holds["unhealthy:"+unit] = true
			w.mark("unhealthy:"+unit, first, e.Unhealthy && !slices.Contains(muted, unit), text)
		}
	}
	maps.DeleteFunc(w.found, func(key string, _ int) bool { return !holds[key] })
	for key := range maps.Clone(w.active) {
		kind, unit, ok := strings.Cut(key, ":")
		if !ok {
			continue
		}
		name := systemd.DisplayName(unit)
		switch {
		case kind == "failed" && r.States[unit] != "failed":
			text := ""
			if _, running := r.Units[unit]; running {
				text = fmt.Sprintf("%s is running again.", name)
			}
			w.end(key, text)
		case kind == "unhealthy" && r.Health[unit].Status != "unhealthy":
			text := ""
			if r.Health[unit].Status == "healthy" {
				text = fmt.Sprintf("%s is healthy again.", name)
			}
			w.end(key, text)
		}
	}
	for unit, n := range w.restarts() {
		w.onRestarts(unit, n, r, e.Restarts, slices.Contains(muted, unit))
	}

	for _, n := range []struct {
		key, label string
		t          Threshold
	}{
		{"cpu", "CPU", e.CPU},
		{"memory", "Memory", e.Memory},
		{"temp", "Temperature", e.Temp},
		{"disk", "Disk space", e.Disk},
	} {
		if m := w.means[n.key]; m != nil {
			w.threshold(n.key, n.label, n.t, m.sum/m.weight, r.Time)
		}
	}
}

// onRestarts alerts when a container's count grew by t's times within its minutes, until it has
// not grown for as long: one that keeps failing at about that pace alerts once.
func (w *watcher) onRestarts(unit string, count int, r metrics.Reading, t Restarts, muted bool) {
	key := "restarts:" + unit
	before, known := w.counted[unit]
	w.counted[unit] = count
	if count < before {
		// Started by the user, an update or a rebuild: a new beginning.
		before = 0
		delete(w.restarted, unit)
		w.end(key, "")
	}
	if known && count > before {
		w.restarted[unit] = append(w.restarted[unit], restarted{r.Time, count - before})
	}
	total := 0
	w.restarted[unit] = slices.DeleteFunc(w.restarted[unit], func(s restarted) bool {
		// Rounded, as the checks are not a minute apart to the second.
		old := r.Time.Sub(s.at).Round(time.Minute) >= time.Duration(t.Minutes)*time.Minute
		if !old {
			total += s.times
		}
		return old
	})
	switch {
	case !t.On, total == 0:
		// Quietly: that long after the last restart, it is no news.
		w.end(key, "")
	case total >= t.Times && r.States[unit] != "failed":
		times := "times"
		if total == 1 {
			times = "time"
		}
		last := minutesText(t.Minutes)
		if t.Minutes == 1 {
			last = "minute"
		}
		w.start(key, !muted, fmt.Sprintf("%s keeps restarting: %d %s in the last %s.", systemd.DisplayName(unit), total, times, last))
	}
}

func minutesText(n int) string {
	if n == 1 {
		return "1 minute"
	}
	return fmt.Sprintf("%d minutes", n)
}

// mark starts a problem found holdsFor checks in a row; one there at the first holds without
// alerting.
func (w *watcher) mark(key string, first, on bool, text string) {
	if first {
		w.active[key] = true
		return
	}
	if w.active[key] {
		return
	}
	w.found[key]++
	if w.found[key] >= holdsFor {
		delete(w.found, key)
		w.start(key, on, text)
	}
}

// threshold alerts when value stays above t for its minutes, and when it goes back under.
func (w *watcher) threshold(key, label string, t Threshold, value float64, at time.Time) {
	unit := "%"
	if key == "temp" {
		unit = " °C"
	}
	limit := float64(t.Above)
	if !t.On || value <= limit {
		delete(w.above, key)
		w.end(key, fmt.Sprintf("%s is back under %d%s: now %.0f%s.", label, t.Above, unit, value, unit))
		return
	}
	since, ok := w.above[key]
	if !ok {
		since = at
		w.above[key] = at
	}
	// Rounded, as the checks are not a minute apart to the second.
	if at.Sub(since).Round(time.Minute) < time.Duration(t.Minutes)*time.Minute {
		return
	}
	text := fmt.Sprintf("%s is above %d%s: now %.0f%s.", label, t.Above, unit, value, unit)
	if t.Minutes > 0 {
		text = fmt.Sprintf("%s has been above %d%s for %s: now %.0f%s.", label, t.Above, unit, minutesText(t.Minutes), value, unit)
	}
	w.start(key, true, text)
}

func (w *watcher) onUpdates(u images.Updates) {
	e := w.a.Events()
	muted := w.a.Muted()
	prev := w.updates
	w.updates = &u
	if prev == nil {
		return
	}
	var found []string
	for _, unit := range slices.Sorted(maps.Keys(u.Units)) {
		s := u.Units[unit]
		if s.Status == prev.Units[unit].Status || slices.Contains(muted, unit) {
			continue
		}
		name := systemd.DisplayName(unit)
		switch s.Status {
		case "available":
			if s.Version != "" {
				name += " (" + s.Version + ")"
			}
			found = append(found, name)
		case "failed":
			if e.UpdateFailed {
				w.send("update-failed:"+unit, fmt.Sprintf("Could not update %s: %s", name, s.Error), true)
			}
		}
	}
	if len(found) > 0 && e.UpdateFound {
		w.send("update-found:"+strings.Join(found, ","), fmt.Sprintf("Updates found: %s.", strings.Join(found, ", ")), false)
	}
}

// onSignIn alerts on each sign-in: each its own key, so none waits out another's cooldown.
func (w *watcher) onSignIn(s auth.Session) {
	if !w.a.Events().SignIn {
		return
	}
	w.send("sign-in:"+s.ID, fmt.Sprintf("New sign-in from %s (%s).", s.IP, s.Browser), false)
}
