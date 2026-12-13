package journal

import (
	"testing"
	"time"
)

func TestParse(t *testing.T) {
	for _, c := range []struct {
		name, line, msg string
		ok              bool
	}{
		{"text", `{"MESSAGE":"hello\r","__REALTIME_TIMESTAMP":"1797145209072705","__CURSOR":"s=1"}`, "hello", true},
		{"bytes", `{"MESSAGE":[104,105,255],"__REALTIME_TIMESTAMP":"1797145209072705","__CURSOR":"s=1"}`, "hi�", true},
		{"no message", `{"__REALTIME_TIMESTAMP":"1797145209072705","__CURSOR":"s=1"}`, "", true},
		{"no time", `{"MESSAGE":"x"}`, "", false},
		{"not json", `nope`, "", false},
	} {
		e, ok := parse([]byte(c.line))
		if ok != c.ok || e.Message != c.msg {
			t.Errorf("%s: got %q %v, want %q %v", c.name, e.Message, ok, c.msg, c.ok)
		}
		if ok && (e.Cursor != "s=1" || !e.Time.Equal(time.UnixMicro(1797145209072705))) {
			t.Errorf("%s: got time %v cursor %q", c.name, e.Time, e.Cursor)
		}
	}
}
