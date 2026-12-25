package metrics

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"testing/synctest"
	"time"
)

func TestHistoryOutlivesARestart(t *testing.T) {
	dir := t.TempDir()
	temp := 41.5
	now := time.Now()
	full := Sample{
		System: System{Usage: Usage{CPU: 12.34, Memory: 1 << 33, Disk: &IO{In: 1, Out: 2}}, Temp: &temp, Unknown: []string{"space"}},
		Units:  map[string]Usage{"docker-a.service": {CPU: 1.5, Memory: 1 << 20, Net: &IO{In: 3, Out: 4}}},
		States: map[string]string{"docker-b.service": "failed"},
	}
	r := &Recorder{points: []Point{
		PointOf(now.Add(-2*time.Hour), Sample{}),
		PointOf(now.Add(-time.Minute), full),
		PointOf(now.Add(time.Hour), Sample{}),
	}}
	if err := r.Save(dir); err != nil {
		t.Fatal(err)
	}
	got := Restore(dir, time.Hour)
	if len(got) != 1 {
		t.Fatalf("%d points, want only the one of the last hour", len(got))
	}
	want := r.points[1]
	if got[0].Time.UnixMilli() != want.Time.UnixMilli() {
		t.Errorf("at %v, want %v", got[0].Time, want.Time)
	}
	got[0].Time = want.Time
	if !reflect.DeepEqual(got[0], want) {
		t.Errorf("got %+v, want %+v", got[0], want)
	}
	if again := Restore(dir, time.Hour); len(again) != 0 {
		t.Errorf("%d points the second time, want none: the file goes once read", len(again))
	}
}

func TestRestoreWithoutAGoodFile(t *testing.T) {
	dir := t.TempDir()
	if got := Restore(dir, time.Hour); len(got) != 0 {
		t.Errorf("no file: %v", got)
	}
	file := filepath.Join(dir, HistoryFile)
	if err := os.WriteFile(file, []byte("[{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := Restore(dir, time.Hour); len(got) != 0 {
		t.Errorf("a broken file: %v", got)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Errorf("a broken file stays: %v", err)
	}
}

// The first reading after a start has no rates: in the middle of a history it would show as a dip.
func TestRecorderGoesOnFromThePast(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		past := []Point{{Time: time.Now().Add(-time.Minute)}, {Time: time.Now().Add(-30 * time.Second)}}
		r := NewRecorder(t.Context(), &counted{}, Pace{Live: 2 * time.Second, Idle: time.Minute, Keep: 5 * time.Second, Span: time.Hour}, past)
		if n := len(r.History()); n != 2 {
			t.Errorf("%d points at the start, want the 2 of the past", n)
		}
		time.Sleep(2 * time.Second)
		synctest.Wait()
		if n := len(r.History()); n != 3 {
			t.Errorf("%d points after the second reading, want 3", n)
		}
	})
}
