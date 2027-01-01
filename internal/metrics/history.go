package metrics

import (
	"context"
	"encoding/json"
	"math"
	"sync"
	"time"

	"github.com/zabriskije/nixdeck/internal/watch"
)

// Reading is a Sample and when it was taken.
type Reading struct {
	Time time.Time `json:"-"`
	Sample
}

// MarshalJSON writes the time as milliseconds since 1970, as Point does.
func (r Reading) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		T int64 `json:"t"`
		Sample
	}{r.Time.UnixMilli(), r.Sample})
}

// Point is what the history keeps of a Reading: the numbers that move, rounded to what a chart
// shows, so a whole hour of them stays small.
type Point struct {
	Time       time.Time        `json:"-"`
	System     Usage            `json:"system"`
	Temp       *float64         `json:"temp,omitempty"`
	Unknown    []string         `json:"unknown,omitempty"`
	Containers Usage            `json:"containers"`
	Units      map[string]Usage `json:"units,omitempty"`
	// States holds the containers not running then, as Sample does.
	States map[string]string `json:"states,omitempty"`
}

// MarshalJSON writes the time as milliseconds since 1970.
func (p Point) MarshalJSON() ([]byte, error) {
	type point Point
	return json.Marshal(struct {
		T int64 `json:"t"`
		point
	}{p.Time.UnixMilli(), point(p)})
}

// UnmarshalJSON reads what MarshalJSON writes.
func (p *Point) UnmarshalJSON(b []byte) error {
	type point Point
	v := struct {
		T int64 `json:"t"`
		*point
	}{point: (*point)(p)}
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	p.Time = time.UnixMilli(v.T)
	return nil
}

// PointOf keeps of s what the history needs.
func PointOf(at time.Time, s Sample) Point {
	p := Point{
		Time:       at,
		System:     rounded(s.System.Usage),
		Temp:       round(s.System.Temp, 10),
		Unknown:    s.System.Unknown,
		Containers: rounded(s.Containers.Usage),
		Units:      map[string]Usage{},
	}
	if len(s.States) > 0 {
		p.States = s.States
	}
	for name, u := range s.Units {
		p.Units[name] = rounded(u)
	}
	return p
}

// round keeps v to 1/steps.
func round(v *float64, steps float64) *float64 {
	if v == nil {
		return nil
	}
	r := math.Round(*v*steps) / steps
	return &r
}

func rounded(u Usage) Usage {
	io := func(f *IO) *IO {
		if f == nil {
			return nil
		}
		return &IO{In: math.Round(f.In), Out: math.Round(f.Out)}
	}
	return Usage{CPU: math.Round(u.CPU*100) / 100, Memory: u.Memory, Disk: io(u.Disk), Net: io(u.Net)}
}

// Pace is how often a Recorder reads, and what it keeps.
type Pace struct {
	// Live is the time between readings while a page is open (Recorder.Live), Idle otherwise.
	Live, Idle time.Duration
	// Keep is the least time between two points of the history, which goes back Span.
	Keep, Span time.Duration
}

// Recorder takes readings from a Source at its pace, keeps the points of the last span and hands
// each new reading to its watchers.
type Recorder struct {
	Source
	pace Pace

	mu      sync.Mutex
	points  []Point
	reading watch.Latest[Reading]
	// live is how many pages are open; opened says one just did.
	live   int
	opened chan struct{}
}

// NewRecorder starts from past (oldest first, may be nil) and records until ctx ends.
func NewRecorder(ctx context.Context, src Source, pace Pace, past []Point) *Recorder {
	r := &Recorder{Source: src, pace: pace, opened: make(chan struct{}, 1)}
	r.take(ctx)
	// The first reading has no rates yet: after a past it would show as a dip.
	if len(past) > 0 {
		r.points = past
	}
	go r.run(ctx, time.Now())
	return r
}

// run reads at the pace the open pages ask for; taken is when the last reading was.
func (r *Recorder) run(ctx context.Context, taken time.Time) {
	// The second reading comes soon, page open or not: it is the first with rates.
	next := time.NewTimer(r.pace.Live)
	defer next.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-r.opened:
			// At once, unless one was just taken: rates over a shorter time would mean little.
			next.Reset(max(0, r.pace.Live-time.Since(taken)))
		case <-next.C:
			taken = time.Now()
			r.take(ctx)
			next.Reset(r.every())
		}
	}
}

func (r *Recorder) every() time.Duration {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.live > 0 {
		return r.pace.Live
	}
	return r.pace.Idle
}

// take reads the source once; a failed reading leaves a gap.
func (r *Recorder) take(ctx context.Context) {
	s, err := r.Sample(ctx)
	if err != nil {
		return
	}
	r.add(Reading{Time: time.Now(), Sample: s})
}

func (r *Recorder) add(reading Reading) {
	// The wall clock only: the monotonic one stops while the machine sleeps, which would keep
	// points older than the span.
	reading.Time = reading.Time.Round(0)
	r.mu.Lock()
	defer r.mu.Unlock()
	// The last point is always the latest reading: it stays once far enough from the one before
	// (advance in the front end does the same).
	if n := len(r.points); n > 1 && r.points[n-1].Time.Sub(r.points[n-2].Time) < r.pace.Keep {
		r.points = r.points[:n-1]
	}
	r.points = append(r.points, PointOf(reading.Time, reading.Sample))
	old := 0
	for old < len(r.points) && reading.Time.Sub(r.points[old].Time) > r.pace.Span {
		old++
	}
	r.points = append(r.points[:0:0], r.points[old:]...)
	r.reading.Publish(reading)
}

// History is the points of the last span, oldest first.
func (r *Recorder) History() []Point {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]Point(nil), r.points...)
}

// Watch hands over the latest reading at once and then each new one, until ctx ends. A watcher
// that falls behind gets only the newest.
func (r *Recorder) Watch(ctx context.Context) <-chan Reading {
	return r.reading.Watch(ctx)
}

// Live is Watch for an open page: until ctx ends, readings come at the live pace.
func (r *Recorder) Live(ctx context.Context) <-chan Reading {
	r.mu.Lock()
	r.live++
	r.mu.Unlock()
	context.AfterFunc(ctx, func() {
		r.mu.Lock()
		r.live--
		r.mu.Unlock()
	})
	select {
	case r.opened <- struct{}{}:
	default:
	}
	return r.Watch(ctx)
}
