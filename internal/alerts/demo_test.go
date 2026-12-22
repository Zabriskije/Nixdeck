package alerts

import "testing"

func TestDemoChannelsOnFirstStartOnly(t *testing.T) {
	for first, want := range map[bool]int{true: len(demoChannels), false: 0} {
		a, err := NewDemo(newMemory(), first, nil)
		if err != nil {
			t.Fatal(err)
		}
		if got := len(a.Channels()); got != want {
			t.Errorf("first start %v: %d channels, want %d", first, got, want)
		}
	}
}

func TestDemoPushoverFails(t *testing.T) {
	a, err := NewDemo(newMemory(), true, nil)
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
