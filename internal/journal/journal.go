// Package journal reads the containers' services' logs: from the system journal (Journalctl), or
// made up, for working on a machine without systemd (NewDemo).
package journal

import (
	"context"
	"encoding/json"
	"time"
)

// Entry is one line of a log, and where it is in the journal, to read on from there.
type Entry struct {
	Time    time.Time `json:"-"`
	Message string    `json:"msg"`
	Cursor  string    `json:"c"`
}

// MarshalJSON writes the time as milliseconds since 1970, as the rest of the API does.
func (e Entry) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		T      int64  `json:"t"`
		Msg    string `json:"msg"`
		Cursor string `json:"c"`
	}{e.Time.UnixMilli(), e.Message, e.Cursor})
}

// Page is some lines in order, and whether there are older ones in the time asked.
type Page struct {
	Lines []Entry `json:"lines"`
	More  bool    `json:"more"`
}

// Reader is what sysdeck needs from the journal.
type Reader interface {
	// Follow gives a unit's entries since a time, at most the last of them, then sends the new
	// ones as they come, until ctx ends or reading fails; then it closes the channel.
	Follow(ctx context.Context, unit string, since time.Time, last int) (Page, <-chan []Entry, error)
	// Before gives at most n of a unit's entries older than the one at cursor, and since a time.
	Before(ctx context.Context, unit, cursor string, since time.Time, n int) (Page, error)
}
