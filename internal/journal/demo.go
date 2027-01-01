package journal

import (
	"context"
	"fmt"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/zabriskije/nixdeck/internal/systemd"
)

// Demo makes up logs for the demo's services: a line every 20 seconds or so over the past, the
// same ones each time they are read, then a line every second or so while a service runs, and
// systemd's own lines when one starts or stops.
type Demo struct {
	units systemd.Manager
}

func NewDemo(units systemd.Manager) *Demo {
	return &Demo{units: units}
}

// reach is how far back the made-up past goes.
const reach = 7 * 24 * time.Hour

// step is how far apart the made-up past lines are, before their jitter.
const step = 20 * time.Second

// at is the past's line n of unit: always the same.
func at(unit string, n int64) Entry {
	r := rand.New(rand.NewPCG(uint64(len(unit))*7919, uint64(n)))
	t := time.Unix(0, n*int64(step)+r.Int64N(int64(step)))
	return Entry{Time: t, Message: line(r, systemd.DisplayName(unit), t), Cursor: strconv.FormatInt(n, 10)}
}

// past is unit's lines from line n down to since (zero: as far as they go), at most count,
// oldest first.
func past(unit string, n int64, since time.Time, count int) Page {
	if since.IsZero() {
		since = time.Now().Add(-reach)
	}
	var lines []Entry
	for ; len(lines) < count; n-- {
		e := at(unit, n)
		if e.Time.Before(since) {
			slices.Reverse(lines)
			return Page{Lines: nonNil(lines)}
		}
		lines = append(lines, e)
	}
	slices.Reverse(lines)
	return Page{Lines: lines, More: !at(unit, n).Time.Before(since)}
}

func (d *Demo) Follow(ctx context.Context, units []string, since time.Time, last int) (Page, <-chan []Entry, error) {
	if len(units) == 1 {
		return d.follow(ctx, units[0], since, last)
	}
	// Each unit's lines, labelled, its cursors made the group's: "unit:n".
	var pages []Page
	out := make(chan []Entry, 16)
	var wg sync.WaitGroup
	for _, unit := range units {
		page, lines, err := d.follow(ctx, unit, since, last)
		if err != nil {
			return Page{}, nil, err
		}
		pages = append(pages, labelled(unit, page))
		wg.Go(func() {
			for e := range lines {
				select {
				case out <- labelled(unit, Page{Lines: e}).Lines:
				case <-ctx.Done():
					return
				}
			}
		})
	}
	go func() {
		wg.Wait()
		close(out)
	}()
	return merged(pages, last), out, nil
}

// labelled is a unit's page as part of a group's: each line with its unit, and a cursor that
// says which.
func labelled(unit string, p Page) Page {
	lines := make([]Entry, len(p.Lines))
	for i, e := range p.Lines {
		e.Unit, e.Cursor = unit, unit+":"+e.Cursor
		lines[i] = e
	}
	return Page{Lines: lines, More: p.More}
}

// merged is the last n of the pages' lines, in time order.
func merged(pages []Page, n int) Page {
	var all []Entry
	more := false
	for _, p := range pages {
		all = append(all, p.Lines...)
		more = more || p.More
	}
	slices.SortStableFunc(all, func(a, b Entry) int { return a.Time.Compare(b.Time) })
	if len(all) > n {
		all, more = all[len(all)-n:], true
	}
	return Page{Lines: nonNil(all), More: more}
}

func (d *Demo) follow(ctx context.Context, unit string, since time.Time, last int) (Page, <-chan []Entry, error) {
	state, err := d.state(ctx, unit)
	if err != nil {
		return Page{}, nil, err
	}
	name := systemd.DisplayName(unit)
	// A service not running stopped a minute ago.
	end := time.Now()
	if state != "active" {
		end = end.Add(-time.Minute)
	}
	n := end.UnixNano()/int64(step) - 1
	if state != "active" {
		last--
	}
	page := past(unit, n, since, last)
	if state != "active" {
		page.Lines = append(page.Lines, Entry{Time: end, Message: stopped(name, state), Cursor: strconv.FormatInt(n+1, 10)})
	}
	r := rand.New(rand.NewPCG(uint64(time.Now().UnixNano()), 1))
	out := make(chan []Entry, 16)
	go func() {
		defer close(out)
		for {
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Duration(500+r.IntN(2500)) * time.Millisecond):
			}
			now, err := d.state(ctx, unit)
			if err != nil {
				return
			}
			t := time.Now()
			var e []Entry
			switch {
			case now != state && now == "active":
				e = []Entry{{Time: t, Message: "Started Container " + name + "."}}
			case now != state && state == "active":
				e = []Entry{{Time: t, Message: stopped(name, now)}}
			case now == "active":
				e = []Entry{{Time: t, Message: line(r, name, t)}}
			}
			state = now
			if e != nil {
				// New lines sit after the past ones: reading back from them starts at the past.
				e[0].Cursor = strconv.FormatInt(n+1, 10)
				select {
				case out <- e:
				case <-ctx.Done():
					return
				}
			}
		}
	}()
	return page, out, nil
}

func (d *Demo) Before(ctx context.Context, units []string, cursor string, n int) (Page, error) {
	if len(units) == 1 {
		return d.before(ctx, units[0], cursor, n)
	}
	from, pos, ok := strings.Cut(cursor, ":")
	if !ok || !slices.Contains(units, from) {
		return Page{}, fmt.Errorf("not a cursor: %q", cursor)
	}
	line, err := strconv.ParseInt(pos, 10, 64)
	if err != nil {
		return Page{}, fmt.Errorf("not a cursor: %q", cursor)
	}
	// Every unit's lines before that one's time.
	until := at(from, line).Time
	var pages []Page
	for _, unit := range units {
		if _, err := d.state(ctx, unit); err != nil {
			return Page{}, err
		}
		p := past(unit, until.UnixNano()/int64(step), time.Time{}, n+1)
		p.Lines = slices.DeleteFunc(p.Lines, func(e Entry) bool { return !e.Time.Before(until) })
		pages = append(pages, labelled(unit, p))
	}
	return merged(pages, n), nil
}

func (d *Demo) before(ctx context.Context, unit, cursor string, n int) (Page, error) {
	if _, err := d.state(ctx, unit); err != nil {
		return Page{}, err
	}
	at, err := strconv.ParseInt(cursor, 10, 64)
	if err != nil {
		return Page{}, fmt.Errorf("not a cursor: %q", cursor)
	}
	return past(unit, at-1, time.Time{}, n), nil
}

func (d *Demo) state(ctx context.Context, unit string) (string, error) {
	list, err := d.units.Units(ctx)
	if err != nil {
		return "", err
	}
	for _, u := range list {
		if u.Name == unit {
			return u.ActiveState, nil
		}
	}
	return "", systemd.ErrNoUnit
}

func stopped(name, state string) string {
	if state == "failed" {
		return fmt.Sprintf("docker-%s.service: Failed with result 'exit-code'.", name)
	}
	return "Stopped Container " + name + "."
}

// line makes up one line in one of the shapes containers log in: plain, key=value, JSON, with
// colors.
func line(r *rand.Rand, name string, at time.Time) string {
	paths := []string{"/", "/api/health", "/api/v1/items", "/login", "/static/app.js", "/metrics"}
	path := paths[r.IntN(len(paths))]
	ms := 1 + r.IntN(300)
	switch n := r.IntN(100); {
	case n < 4:
		return fmt.Sprintf(`{"level":"error","ts":%d,"logger":"%s","msg":"request failed","path":%q,"error":"context deadline exceeded"}`, at.Unix(), name, path)
	case n < 7:
		return fmt.Sprintf("level=warn msg=\"slow query\" duration=%dms table=items", 500+ms*10)
	case n < 10:
		return fmt.Sprintf("WARN  [%s] cache nearly full: %d%% used", name, 85+r.IntN(14))
	case n < 12:
		return fmt.Sprintf("ERROR [%s] could not reach the database: connection refused", name)
	case n < 14:
		return "\x1b[31mERROR\x1b[0m \x1b[35m[db]\x1b[0m connection reset by peer"
	case n < 17:
		return fmt.Sprintf("\x1b[33mWARN\x1b[0m  \x1b[35m[cache]\x1b[0m evicting %d entries", 10+r.IntN(90))
	case n < 32:
		return fmt.Sprintf("\x1b[32mINFO\x1b[0m  \x1b[2m%s\x1b[0m GET %s \x1b[36m200\x1b[0m in %dms", name, path, ms)
	case n < 42:
		return fmt.Sprintf("\x1b[34mDEBUG\x1b[0m \x1b[35m[cache]\x1b[0m hit %s in %dms", path, 1+ms/50)
	case n < 62:
		return fmt.Sprintf(`{"level":"info","ts":%d,"logger":"http.log.access","msg":"handled request","method":"GET","uri":%q,"status":200,"duration":%.4f}`, at.Unix(), path, float64(ms)/1000)
	case n < 80:
		return fmt.Sprintf("level=info msg=\"request served\" method=GET path=%s status=200 took=%dms", path, ms)
	default:
		return fmt.Sprintf("[%s] GET %s 200 %dms", name, path, ms)
	}
}
