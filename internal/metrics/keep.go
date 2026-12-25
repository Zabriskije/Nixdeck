package metrics

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/zabriskije/sysdeck/internal/atomicfile"
)

// HistoryFile holds the history while the app is stopped, in its state folder.
const HistoryFile = "history.json"

// Save keeps the history in dir, for Restore at the next start.
func (r *Recorder) Save(dir string) error {
	b, err := json.Marshal(r.History())
	if err != nil {
		return err
	}
	return atomicfile.Write(filepath.Join(dir, HistoryFile), b, 0o600)
}

// Restore takes the history Save kept in dir, its points of the last span, and removes the file:
// after a crash, an old one would pass for the last. A history that does not read is only logged,
// the app starts without.
func Restore(dir string, span time.Duration) []Point {
	file := filepath.Join(dir, HistoryFile)
	b, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	var points []Point
	if err == nil {
		err = errors.Join(json.Unmarshal(b, &points), os.Remove(file))
	}
	if err != nil {
		slog.Warn("could not take back the last hour's numbers", "error", err)
	}
	now := time.Now()
	recent := points[:0]
	for _, p := range points {
		// None from the future, if the clock was set back.
		if age := now.Sub(p.Time); age >= 0 && age <= span {
			recent = append(recent, p)
		}
	}
	return recent
}
