package alerts

import (
	"path/filepath"
	"testing"
)

func TestDemoChannelsOnFirstStartOnly(t *testing.T) {
	file := filepath.Join(t.TempDir(), "alerts.json")
	a, err := NewDemo(file, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(a.Channels()); got != len(demoChannels) {
		t.Fatalf("channels = %d, want %d", got, len(demoChannels))
	}

	// Removed, they stay removed.
	for _, c := range a.Channels() {
		if err := a.Remove(c.ID); err != nil {
			t.Fatal(err)
		}
	}
	a, err = NewDemo(file, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(a.Channels()); got != 0 {
		t.Fatalf("channels after a restart = %d, want 0", got)
	}
}

func TestDemoPushoverFails(t *testing.T) {
	a, err := NewDemo("", nil)
	if err != nil {
		t.Fatal(err)
	}
	a.Send(t.Context(), Message{Title: "Test"})
	for _, c := range a.Channels() {
		if failed := c.Error != ""; failed != (c.Name == "Pushover") {
			t.Errorf("%s: error = %q", c.Name, c.Error)
		}
	}
}
