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

func (Journalctl) Follow(ctx context.Context, unit string, since time.Time, last int) (Page, <-chan []Entry, error) {
	// First what is there, to know where it ends; then what comes after it.
	var past []Entry
	err := run(ctx, []string{"--since=@" + strconv.FormatInt(since.Unix(), 10), "--lines=" + strconv.Itoa(last)}, unit,
		func(e Entry) { past = append(past, e) })
	if err != nil {
		return Page{}, nil, err
	}
	after := "--since=@" + strconv.FormatInt(since.Unix(), 10)
	if len(past) > 0 {
		after = "--after-cursor=" + past[len(past)-1].Cursor
	}
	out := make(chan []Entry, 16)
	go func() {
		defer close(out)
		err := run(ctx, []string{"--follow", "--lines=all", after}, unit, func(e Entry) {
			select {
			case out <- []Entry{e}:
			case <-ctx.Done():
			}
		})
		if err != nil && ctx.Err() == nil {
			slog.Warn("follow the journal", "unit", unit, "error", err)
		}
	}()
	return Page{Lines: nonNil(past), More: len(past) == last}, out, nil
}

func (Journalctl) Before(ctx context.Context, unit, cursor string, since time.Time, n int) (Page, error) {
	// Backwards from the cursor, which comes first; journalctl takes no --since with it.
	var older []Entry
	more := false
	err := run(ctx, []string{"--cursor=" + cursor, "--reverse", "--lines=" + strconv.Itoa(n+2)}, unit, func(e Entry) {
		switch {
		case e.Cursor == cursor:
		case e.Time.Before(since):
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

// run calls journalctl for unit with args and hands over each entry.
func run(ctx context.Context, args []string, unit string, each func(Entry)) error {
	args = append([]string{"--unit=" + unit, "--output=json", "--output-fields=MESSAGE", "--no-pager", "--quiet"}, args...)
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
			if e, ok := parse(line); ok {
				each(e)
			}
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
