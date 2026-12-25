package alerts

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
)

// fakeSender keeps what it is given, failing for the URLs in fail.
type fakeSender struct {
	mu   sync.Mutex
	sent []string
	fail map[string]error
}

func (f *fakeSender) Send(_ context.Context, url string, m Message) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, url+" "+m.Text)
	return f.fail[url]
}

var ntfy = Channel{Name: "Phone", Service: "ntfy", Fields: map[string]string{"server": "ntfy.sh", "topic": "abc", "token": "tk_secret"}}

func TestChannelsKeepTheirSecrets(t *testing.T) {
	a := New(newMemory(), nil, &fakeSender{})
	v, err := a.Add(ntfy)
	if err != nil {
		t.Fatal(err)
	}
	if _, shown := v.Fields["token"]; shown || !slices.Equal(v.Secrets, []string{"token"}) || v.Locked != nil {
		t.Errorf("the view shows the token: %+v", v)
	}
	if v.Destination != "ntfy.sh/abc" || v.Label != "ntfy" {
		t.Errorf("view: %+v", v)
	}

	// An empty secret keeps the one there.
	edit := Channel{ID: v.ID, Name: "Phone", Service: "ntfy", Fields: map[string]string{"server": "ntfy.sh", "topic": "xyz"}}
	if _, err := a.Update(edit); err != nil {
		t.Fatal(err)
	}
	if got, _ := a.target(v.ID); got.url != "ntfy://:tk_secret@ntfy.sh/xyz" {
		t.Errorf("after the change: %+v", got)
	}
}

func TestASecretOfTheUsersFile(t *testing.T) {
	m := newMemory()
	m.kept.Channels = []Channel{{Name: "Phone", Service: "ntfy", Fields: map[string]string{"server": "ntfy.sh", "topic": "abc"}, Files: map[string]SecretFile{"token": {Path: "/run/secrets/ntfy"}}}}
	s := &fakeSender{}
	a := New(m, nil, s)
	v := a.Channels()[0]
	if !slices.Equal(v.Locked, []string{"token"}) {
		t.Errorf("not locked: %+v", v)
	}
	// Not there: the channel says so, without the path, and the rest can still change.
	err := a.Test(t.Context(), v.ID, nil)
	if err == nil || err.Error() != "could not read its `tokenFile`: no such file or directory" {
		t.Errorf("got %v", err)
	}
	edit := Channel{ID: v.ID, Name: "Phone", Service: "ntfy", Fields: map[string]string{"server": "ntfy.sh", "topic": "new", "token": "typed"}}
	if v, err = a.Update(edit); err != nil || v.Fields["topic"] != "new" {
		t.Fatalf("got %+v, %v", v, err)
	}
	// Read at each send: what is typed in its place does not count.
	m.secrets["/run/secrets/ntfy"] = "tk_file"
	if err := a.Test(t.Context(), "", &edit); err != nil {
		t.Fatal(err)
	}
	if len(s.sent) != 1 || !strings.HasPrefix(s.sent[0], "ntfy://:tk_file@ntfy.sh/new ") {
		t.Errorf("sent %v", s.sent)
	}
}

func TestAFailureHoldsWhileTheChannelIsTheSame(t *testing.T) {
	m := newMemory()
	a := New(m, nil, &fakeSender{fail: map[string]error{"ntfy://:tk_secret@ntfy.sh/abc": errors.New("refused")}})
	v, _ := a.Add(ntfy)
	failures := a.WatchFailures(t.Context())
	a.Send(t.Context(), Message{Text: "x failed."})
	if f := <-failures; f != (Failure{ID: v.ID, Name: "Phone", Error: "refused"}) {
		t.Errorf("told %+v", f)
	}
	if got := a.Channels()[0].Error; got != "refused" {
		t.Errorf("error %q", got)
	}
	// Changed in the settings, not through the app.
	m.kept.Channels = []Channel{{Name: "Phone", Service: "ntfy", Fields: map[string]string{"server": "ntfy.sh", "topic": "new"}}}
	if got := a.Channels()[0].Error; got != "" {
		t.Errorf("still failed: %q", got)
	}
}

func TestChannelNames(t *testing.T) {
	a := New(newMemory(), []Declared{{Name: "Nix", URL: "ntfy://ntfy.sh/n"}}, &fakeSender{})
	first, err := a.Add(ntfy)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"phone", "NIX", " "} {
		c := ntfy
		c.Name = name
		var fe *FieldError
		if _, err := a.Add(c); !errors.As(err, &fe) || fe.Field != "name" {
			t.Errorf("%q: got %v", name, err)
		}
	}
	// Its own name is not another's.
	c := ntfy
	c.ID = first.ID
	if _, err := a.Update(c); err != nil {
		t.Errorf("renaming to its own name: %v", err)
	}
	c = ntfy
	c.Name = "Another"
	if _, err := a.Add(c); err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, v := range a.Channels() {
		names = append(names, v.Name)
	}
	if !slices.Equal(names, []string{"Phone", "Another", "Nix"}) {
		t.Errorf("not in order: %v", names)
	}
}

func TestDeclaredChannelsDoNotChange(t *testing.T) {
	a := New(newMemory(), []Declared{{Name: "Nix", URL: "ntfy://ntfy.sh/n"}}, &fakeSender{})
	v := a.Channels()[0]
	if !v.Declared || v.Label != "ntfy" || v.Destination != "ntfy.sh" {
		t.Errorf("declared: %+v", v)
	}
	if err := a.Remove(v.ID); !errors.Is(err, ErrNoChannel) {
		t.Errorf("removed: %v", err)
	}
	if _, err := a.Update(Channel{ID: v.ID, Name: "Nix", Service: "ntfy"}); !errors.Is(err, ErrNoChannel) {
		t.Errorf("updated: %v", err)
	}
}

func TestSendRecordsFailures(t *testing.T) {
	s := &fakeSender{fail: map[string]error{
		"ntfy://ntfy.sh/n":              errors.New("POST https://ntfy.sh/n: refused"),
		"ntfy://:tk_secret@ntfy.sh/abc": errors.New("401 with tk_secret"),
	}}
	a := New(newMemory(), []Declared{{Name: "Nix", URL: "ntfy://ntfy.sh/n"}}, s)
	if _, err := a.Add(ntfy); err != nil {
		t.Fatal(err)
	}
	a.Send(context.Background(), Message{Text: "x failed."})
	if len(s.sent) != 2 {
		t.Fatalf("sent %v", s.sent)
	}
	for _, v := range a.Channels() {
		if v.Error == "" {
			t.Errorf("%s: no error", v.Name)
		}
		if strings.Contains(v.Error, "tk_secret") {
			t.Errorf("%s: the error shows the token: %s", v.Name, v.Error)
		}
	}
	// A test that goes through clears it.
	s.fail = nil
	if err := a.Test(context.Background(), "nix:Nix", nil); err != nil {
		t.Fatal(err)
	}
	if v := a.Channels()[1]; v.Error != "" {
		t.Errorf("still failed: %+v", v)
	}
}

func TestTestADraft(t *testing.T) {
	s := &fakeSender{}
	a := New(newMemory(), nil, s)
	v, _ := a.Add(ntfy)
	// Its secret, left empty, is the kept channel's.
	draft := &Channel{ID: v.ID, Service: "ntfy", Fields: map[string]string{"server": "ntfy.sh", "topic": "new"}}
	if err := a.Test(context.Background(), "", draft); err != nil {
		t.Fatal(err)
	}
	if len(s.sent) != 1 || !strings.HasPrefix(s.sent[0], "ntfy://:tk_secret@ntfy.sh/new ") {
		t.Errorf("sent %v", s.sent)
	}
	var fe *FieldError
	if err := a.Test(context.Background(), "", &Channel{Service: "ntfy", Fields: map[string]string{}}); !errors.As(err, &fe) {
		t.Errorf("an empty draft: %v", err)
	}
}

func TestEventsAreChecked(t *testing.T) {
	a := New(newMemory(), nil, &fakeSender{})
	e := DefaultEvents
	e.CPU.Above = 0
	if err := a.SetEvents(e); !errors.Is(err, ErrEvents) {
		t.Errorf("got %v", err)
	}
	for _, bad := range []func(*Events){
		func(e *Events) { e.Memory.Above = 101 },
		func(e *Events) { e.Temp.Above = 151 },
		func(e *Events) { e.CPU.Minutes = 1000 },
		func(e *Events) { e.Disk.Minutes = 5 },
		func(e *Events) { e.Temp.Above = 101 },
		func(e *Events) { e.Restarts.Times = 0 },
		func(e *Events) { e.Restarts.Minutes = 1000 },
	} {
		e = DefaultEvents
		bad(&e)
		if err := a.SetEvents(e); !errors.Is(err, ErrEvents) {
			t.Errorf("%+v: got %v", e, err)
		}
	}
	e = DefaultEvents
	e.UpdateFound = true
	if err := a.SetEvents(e); err != nil || !a.Events().UpdateFound {
		t.Errorf("got %v", err)
	}
}

func TestRedact(t *testing.T) {
	cases := []struct{ url, err, want string }{
		{"telegram://123:ABCdefGHI@telegram?chats=1", `Post "https://api.telegram.org/bot123:ABCdefGHI/sendMessage": EOF`, `Post "https://api.telegram.org/bot123:…/sendMessage": EOF`},
		{"gotify://g.lan/Abcdefghijklmno", "GET https://g.lan/message?token=Abcdefghijklmno", "GET https://g.lan/message?token=…"},
		{"discord://tok-en_123456@42", "https://discord.com/api/v10/webhooks/42/tok-en_123456 404", "https://discord.com/api/v10/webhooks/42/… 404"},
	}
	for _, c := range cases {
		if got := redact(errors.New(c.err), c.url).Error(); got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", c.url, got, c.want)
		}
	}
}

func TestCustomShowsItsService(t *testing.T) {
	a := New(newMemory(), nil, &fakeSender{})
	v, err := a.Add(Channel{Name: "Push", Service: "custom", Fields: map[string]string{"url": "pushover://shoutrrr:tok@user/"}})
	if err != nil {
		t.Fatal(err)
	}
	if v.Label != "Pushover" || v.Destination != "user" {
		t.Errorf("got %q %q", v.Label, v.Destination)
	}
}
