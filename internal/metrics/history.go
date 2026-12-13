package metrics

import (
	"context"
	"encoding/json"
	"math"
	"sync"
	"time"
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
	Load       *float64         `json:"load,omitempty"`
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

// PointOf keeps of s what the history needs.
func PointOf(at time.Time, s Sample) Point {
	p := Point{
		Time:       at,
		System:     rounded(s.System.Usage),
		Temp:       round(s.System.Temp, 10),
		Load:       round(s.System.Load, 100),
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

// Recorder takes a reading from a Source every interval, keeps the points of the last span and
// hands each new reading to its watchers.
type Recorder struct {
	Source
	span time.Duration

	mu       sync.Mutex
	points   []Point
	latest   *Reading
	watchers map[chan Reading]struct{}
}

// NewRecorder starts from past (oldest first, may be nil) and records until ctx ends.
func NewRecorder(ctx context.Context, src Source, interval, span time.Duration, past []Point) *Recorder {
	r := &Recorder{Source: src, span: span, points: past, watchers: map[chan Reading]struct{}{}}
	r.take(ctx)
	go func() {
		tick := time.NewTicker(interval)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				r.take(ctx)
			}
		}
	}()
	return r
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
	r.latest = &reading
	r.points = append(r.points, PointOf(reading.Time, reading.Sample))
	old := 0
	for old < len(r.points) && reading.Time.Sub(r.points[old].Time) > r.span {
		old++
	}
	r.points = append(r.points[:0:0], r.points[old:]...)
	for w := range r.watchers {
		offer(w, reading)
	}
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
	w := make(chan Reading, 1)
	r.mu.Lock()
	if r.latest != nil {
		w <- *r.latest
	}
	r.watchers[w] = struct{}{}
	r.mu.Unlock()
	context.AfterFunc(ctx, func() {
		r.mu.Lock()
		delete(r.watchers, w)
		r.mu.Unlock()
	})
	return w
}

// offer puts reading in w, in place of one still waiting there.
func offer(w chan Reading, reading Reading) {
	select {
	case <-w:
	default:
	}
	w <- reading
}
