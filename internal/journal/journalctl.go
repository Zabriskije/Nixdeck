package journal

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Journalctl reads the system journal through journalctl, which needs the right to: the
// systemd-journal group.
type Journalctl struct{}

func (Journalctl) Follow(ctx context.Context, units []string, since time.Time, last int) (Page, <-chan []Entry, error) {
	// First what is there, to know where it ends; then what comes after it.
	from := func(t time.Time) string { return "--since=@" + strconv.FormatInt(t.Unix(), 10) }
	args := []string{"--lines=" + strconv.Itoa(last)}
	if since.IsZero() {
		// With nothing there, what comes after is what comes from now.
		since = time.Now()
	} else {
		args = append(args, from(since))
	}
	var past []Entry
	err := run(ctx, args, units, func(e Entry) { past = append(past, e) })
	if err != nil {
		return Page{}, nil, err
	}
	after := from(since)
	if len(past) > 0 {
		after = "--after-cursor=" + past[len(past)-1].Cursor
	}
	out := make(chan []Entry, 16)
	go func() {
		defer close(out)
		err := run(ctx, []string{"--follow", "--lines=all", after}, units, func(e Entry) {
			select {
			case out <- []Entry{e}:
			case <-ctx.Done():
			}
		})
		if err != nil && ctx.Err() == nil {
			slog.Warn("follow the journal", "units", units, "error", err)
		}
	}()
	return Page{Lines: nonNil(past), More: len(past) == last}, out, nil
}

func (Journalctl) Before(ctx context.Context, units []string, cursor string, n int) (Page, error) {
	// Backwards from the cursor, which comes first.
	var older []Entry
	more := false
	err := run(ctx, []string{"--cursor=" + cursor, "--reverse", "--lines=" + strconv.Itoa(n+2)}, units, func(e Entry) {
		switch {
		case e.Cursor == cursor:
		case len(older) == n:
			more = true
		default:
			older = append(older, e)
		}
	})
	if err != nil {
		return Page{}, err
	}
	slices.Reverse(older)
	return Page{Lines: nonNil(older), More: more}, nil
}

// nonNil keeps an empty list a list in JSON.
func nonNil(e []Entry) []Entry {
	if e == nil {
		return []Entry{}
	}
	return e
}

// run calls journalctl for units with args and hands over each entry, with its unit when more.
func run(ctx context.Context, args []string, units []string, each func(Entry)) error {
	var match []string
	for _, u := range units {
		match = append(match, "--unit="+u)
	}
	fields := "--output-fields=MESSAGE"
	if len(units) > 1 {
		fields += "," + strings.Join(unitFields, ",")
	}
	args = append(append(match, "--output=json", fields), args...)
	return journalctl(ctx, args, func(line []byte) {
		if e, ok := parse(line); ok {
			if len(units) > 1 {
				e.Unit = unitOf(line, units)
			}
			each(e)
		}
	})
}

// unitFields are where an entry names its unit, as --unit matches them: the unit's own lines,
// systemd's about it, and those of a process acting on it (a container engine).
var unitFields = []string{"_SYSTEMD_UNIT", "UNIT", "OBJECT_SYSTEMD_UNIT"}

// unitOf is the one of units an entry is from, or "" when it does not say.
func unitOf(line []byte, units []string) string {
	var raw map[string]json.RawMessage
	if json.Unmarshal(line, &raw) != nil {
		return ""
	}
	for _, f := range unitFields {
		var v string
		if json.Unmarshal(raw[f], &v) == nil && slices.Contains(units, v) {
			return v
		}
	}
	return ""
}

// journalctl runs journalctl with args and hands over each line it writes.
func journalctl(ctx context.Context, args []string, each func([]byte)) error {
	args = append([]string{"--no-pager", "--quiet"}, args...)
	cmd := exec.CommandContext(ctx, "journalctl", args...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	read := bufio.NewReaderSize(stdout, 64*1024)
	for {
		line, err := read.ReadBytes('\n')
		if len(line) > 0 {
			each(line)
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			_ = cmd.Process.Kill()
			break
		}
	}
	if err := cmd.Wait(); err != nil && ctx.Err() == nil {
		return fmt.Errorf("journalctl: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return nil
}

// parse reads one entry of journalctl's JSON output. A message that is not text comes as its
// bytes.
func parse(line []byte) (Entry, bool) {
	var raw struct {
		Message  json.RawMessage `json:"MESSAGE"`
		Realtime string          `json:"__REALTIME_TIMESTAMP"`
		Cursor   string          `json:"__CURSOR"`
	}
	if json.Unmarshal(line, &raw) != nil {
		return Entry{}, false
	}
	us, err := strconv.ParseInt(raw.Realtime, 10, 64)
	if err != nil {
		return Entry{}, false
	}
	var msg string
	if json.Unmarshal(raw.Message, &msg) != nil {
		var b []byte
		var nums []int
		if json.Unmarshal(raw.Message, &nums) == nil {
			for _, n := range nums {
				b = append(b, byte(n))
			}
		}
		msg = strings.ToValidUTF8(string(b), "�")
	}
	return Entry{Time: time.UnixMicro(us), Message: strings.TrimRight(msg, "\r\n"), Cursor: raw.Cursor}, true
}

// Job is systemd's last start of a unit, as the journal tells it: when it began, and how it
// ended ("" while it runs, "done" when it succeeded, else why not). The journal keeps it after
// systemd lets the unit go, which it does with a stopped one nothing else needs.
type Job struct {
	Started time.Time
	Result  string
}

// What systemd writes when a job starts, and when it ends: well or not.
const (
	jobStarting  = "7d4958e842da4a758f6c1cdc7b36dcc5"
	jobDone      = "39f53479d3a045ac8e11786248231fbf"
	jobFailed    = "be02cf6855d2428ba40df7e9d022f03d"
	jobsReadBack = 20
)

// LastStart finds the unit's last start job among systemd's own lines about it, since the
// machine started: one cut short by a restart never ends. False when there is none.
func (Journalctl) LastStart(ctx context.Context, unit string) (Job, bool, error) {
	var job Job
	found := false
	ended := false
	args := []string{"UNIT=" + unit, "_PID=1", "--boot", "--reverse", "--lines=" + strconv.Itoa(jobsReadBack),
		"--output=json", "--output-fields=MESSAGE_ID,JOB_TYPE,JOB_RESULT"}
	err := journalctl(ctx, args, func(line []byte) {
		if found {
			return
		}
		var raw struct {
			ID       string `json:"MESSAGE_ID"`
			Type     string `json:"JOB_TYPE"`
			Result   string `json:"JOB_RESULT"`
			Realtime string `json:"__REALTIME_TIMESTAMP"`
		}
		if json.Unmarshal(line, &raw) != nil || raw.Type != "start" {
			return
		}
		switch raw.ID {
		case jobDone, jobFailed:
			if !ended {
				job.Result, ended = raw.Result, true
			}
		case jobStarting:
			us, err := strconv.ParseInt(raw.Realtime, 10, 64)
			if err == nil {
				job.Started, found = time.UnixMicro(us), true
			}
		}
	})
	return job, found, err
}
