package alerts

import (
	"errors"
	"testing"
)

func TestBuild(t *testing.T) {
	cases := []struct {
		service string
		fields  map[string]string
		want    string
	}{
		{"discord", map[string]string{"webhook": "https://discord.com/api/webhooks/123456/abc-DEF_9"}, "discord://abc-DEF_9@123456"},
		{"generic", map[string]string{"url": "https://n8n.lan/webhook/x", "authorization": "Bearer t"}, "generic+https://n8n.lan/webhook/x?%40Authorization=Bearer+t&template=json"},
		{"generic", map[string]string{"url": "http://ha.lan:8123/api/webhook/abc"}, "generic+http://ha.lan:8123/api/webhook/abc?template=json"},
		{"gotify", map[string]string{"server": "gotify.lan/sub", "token": "Abcdefghijklmno"}, "gotify://gotify.lan/sub/Abcdefghijklmno"},
		{"gotify", map[string]string{"server": "http://gotify.lan:8080", "token": "Abcdefghijklmno"}, "gotify://gotify.lan:8080/Abcdefghijklmno?disabletls=yes"},
		{"matrix", map[string]string{"server": "https://matrix.org", "token": "syt_x", "rooms": "!a:matrix.org, #b:matrix.org"}, "matrix://:syt_x@matrix.org/?rooms=%21a%3Amatrix.org%2C%23b%3Amatrix.org"},
		{"ntfy", map[string]string{"server": "https://ntfy.sh", "topic": "my-alerts"}, "ntfy://ntfy.sh/my-alerts"},
		{"ntfy", map[string]string{"server": "http://ntfy.lan", "topic": "a", "token": "tk_1"}, "ntfy://:tk_1@ntfy.lan/a?disabletls=yes"},
		{"signal", map[string]string{"server": "http://localhost:8080", "from": "+391111", "to": "+392222, group.ab/c="}, "signal://localhost:8080/+391111/+392222/group.ab%2Fc=?disabletls=yes"},
		{"slack", map[string]string{"webhook": "https://hooks.slack.com/services/T00000000/B00000000/XXXXXXXXXXXXXXXXXXXXXXXX"}, "slack://hook:T00000000-B00000000-XXXXXXXXXXXXXXXXXXXXXXXX@webhook"},
		{"smtp", map[string]string{"server": "smtp.example.com:587", "username": "me", "password": "p@ss", "from": "a@example.com", "to": "b@example.com, c@example.com"}, "smtp://me:p%40ss@smtp.example.com:587/?fromaddress=a%40example.com&toaddresses=b%40example.com%2Cc%40example.com"},
		{"teams", map[string]string{"webhook": "https://x.environment.api.powerplatform.com/powerautomate/automations/direct/workflows/abc/triggers/manual/paths/invoke?api-version=1&sig=s"}, "teams://?host=https%3A%2F%2Fx.environment.api.powerplatform.com%2Fpowerautomate%2Fautomations%2Fdirect%2Fworkflows%2Fabc%2Ftriggers%2Fmanual%2Fpaths%2Finvoke%3Fapi-version%3D1%26sig%3Ds"},
		{"telegram", map[string]string{"token": "123:ABC-d_e", "chats": "42, @news"}, "telegram://123:ABC-d_e@telegram?chats=42%2C%40news"},
		{"zulip", map[string]string{"server": "https://z.example.com", "email": "bot@z.example.com", "key": "k", "stream": "alerts"}, "zulip://bot%40z.example.com:k@z.example.com/?stream=alerts"},
		{"custom", map[string]string{"url": " pushover://shoutrrr:token@user/ "}, "pushover://shoutrrr:token@user/"},
	}
	for _, c := range cases {
		s, ok := ServiceOf(c.service)
		if !ok {
			t.Fatalf("no service %s", c.service)
		}
		got, err := s.Build(c.fields)
		if err != nil {
			t.Errorf("%s: %v", c.service, err)
			continue
		}
		if got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", c.service, got, c.want)
		}
	}
}

func TestBuildNamesTheField(t *testing.T) {
	cases := []struct {
		service, field string
		fields         map[string]string
	}{
		{"telegram", "chats", map[string]string{"token": "123:abc"}},
		{"telegram", "token", map[string]string{"token": "abc", "chats": "1"}},
		{"discord", "webhook", map[string]string{"webhook": "https://example.com/api/webhooks/1/x"}},
		{"slack", "webhook", map[string]string{"webhook": "https://hooks.slack.com/other"}},
		{"smtp", "server", map[string]string{"server": "smtp.example.com", "from": "a@b.c", "to": "d@e.f"}},
		{"ntfy", "topic", map[string]string{"server": "ntfy.sh", "topic": "no spaces"}},
		{"custom", "url", map[string]string{"url": "nothing://x"}},
	}
	for _, c := range cases {
		s, _ := ServiceOf(c.service)
		_, err := s.Build(c.fields)
		var fe *FieldError
		if !errors.As(err, &fe) || fe.Field != c.field {
			t.Errorf("%s: got %v, want an error on %s", c.service, err, c.field)
		}
	}
}

func TestDescribe(t *testing.T) {
	cases := []struct{ url, label, dest string }{
		{"ntfy://ntfy.sh/topic", "ntfy", "ntfy.sh"},
		{"telegram://1:a@telegram?chats=1", "Telegram", ""},
		{"generic+https://hook.lan/x", "Generic", "hook.lan"},
		{"pushover://shoutrrr:t@u/", "Pushover", "u"},
	}
	for _, c := range cases {
		label, dest := Describe(c.url)
		if label != c.label || dest != c.dest {
			t.Errorf("%s: got %q %q, want %q %q", c.url, label, dest, c.label, c.dest)
		}
	}
}
