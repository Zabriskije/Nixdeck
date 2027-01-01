package settings

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/zabriskije/nixdeck/internal/alerts"
	"github.com/zabriskije/nixdeck/internal/auth"
	"github.com/zabriskije/nixdeck/internal/images"
)

var units = []string{"docker-caddy.service", "docker-jellyfin.service", "docker-twin.service", "podman-twin.service"}

var groups = []string{"docker-compose-paperless-root.target", "jellyfin.target"}

// open is the settings with text in the file (empty: no file), looked at only by poll.
func open(t *testing.T, text string) *Store {
	t.Helper()
	dir := t.TempDir()
	o := Options{File: filepath.Join(dir, FileName), Secrets: filepath.Join(dir, "state", "secrets"), Units: units, Groups: groups}
	if text != "" {
		writeFile(t, o.File, text)
	}
	if err := os.Mkdir(filepath.Join(dir, "state"), 0o700); err != nil {
		t.Fatal(err)
	}
	// Its context ended: the tests look at the file themselves.
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	return Open(ctx, o)
}

func writeFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// byHand changes the file as the user would, and has the store take it.
func byHand(t *testing.T, s *Store, text string) {
	t.Helper()
	writeFile(t, s.File, text)
	s.poll()
	s.poll()
}

func TestTheFirstFileSaysEveryDefault(t *testing.T) {
	var tracked []string
	file := filepath.Join(t.TempDir(), FileName)
	s := Open(t.Context(), Options{File: file, Track: func(_ context.Context, path string) error {
		tracked = append(tracked, path)
		return nil
	}})
	text := readFile(t, file)
	want := `
sessions:
  timeout: 30d
containers:
  showPorts: true
  newTab: true
  links: {}
images:
  removeReplaced: true
  removeBuildCache: false
  update: {on: false, at: "05:00"}
  prune: {on: false, at: "05:30"}
alerts:
  events:
    failed: true
    unhealthy: true
    updateFound: false
    updateFailed: true
    signIn: true
    cpu: {on: false, above: 90, minutes: 5}
    memory: {on: false, above: 90, minutes: 5}
    temp: {on: false, above: 80, minutes: 5}
    disk: {on: false, above: 90}
    restarts: {on: true, times: 5, minutes: 60}
  muted: []
  channels: {}
`
	if !strings.HasPrefix(text, "# ") || !strings.HasSuffix(text, want) {
		t.Errorf("the file:\n%s", text)
	}
	if !s.First() || !reflect.DeepEqual(s.now, Default()) || s.State().Problem != nil {
		t.Errorf("settings %+v, state %+v", s.now, s.State())
	}
	if !slices.Equal(tracked, []string{file}) {
		t.Errorf("tracked %v", tracked)
	}
	if info, _ := os.Stat(file); info.Mode().Perm() != 0o644 {
		t.Errorf("mode %v", info.Mode().Perm())
	}

	// There already, it stays as it is.
	writeFile(t, file, "# mine\n")
	if s = Open(t.Context(), Options{File: file}); s.First() || readFile(t, file) != "# mine\n" {
		t.Error("wrote over the user's")
	}
}

func TestWhatTheFileDoesNotSayIsTheDefault(t *testing.T) {
	for _, text := range []string{"# nothing\n", "images:\nalerts:\n  muted:\n  channels:\n", "{}", "null"} {
		if s := open(t, text); s.State().Problem != nil || !reflect.DeepEqual(s.now, Default()) {
			t.Errorf("%q: %+v, %+v", text, s.now, s.State().Problem)
		}
	}
	s := open(t, "images:\n  update: { on: true }\n")
	if want := (images.Schedule{RemoveReplaced: true, Update: images.Daily{On: true, At: "05:00"}, Prune: images.Daily{At: "05:30"}}); s.Schedule() != want {
		t.Errorf("got %+v", s.Schedule())
	}
}

func TestProblems(t *testing.T) {
	const phone = "alerts:\n  channels:\n    Phone:\n"
	for _, c := range []struct {
		text string
		line int
		want string
	}{
		{"images:\n  onn: true\n", 2, "unknown setting `images.onn`"},
		{"images:\n  removeReplaced: yes please\n", 2, "`images.removeReplaced` must be `true` or `false`"},
		{"images:\n  update:\n    at: 24:00\n", 3, "must be a time"},
		{"alerts:\n  events:\n    cpu: { above: 101 }\n", 3, "from 1 to 100"},
		{"alerts:\n  events:\n    disk: { minutes: 5 }\n", 3, "unknown setting"},
		{"images: 3\n", 1, "`images` must contain"},
		{"images: {}\nimages: {}\n", 2, "`images` is set twice"},
		{"alerts:\n  muted: jellyfin\n", 2, "must be a list of containers"},
		{"images: {}\n---\nalerts: {}\n", 2, "only one YAML document"},
		{"images:\n  update: { on: true\nalerts: {}\n", 3, "not valid YAML"},
		{phone + "      chats: 1\n", 3, "has no `service`"},
		{phone + "      service: pigeon\n", 4, "`service` must be one of `discord`"},
		{phone + "      service: ntfy\n      server: ntfy.sh\n", 3, "channel `Phone` needs `topic`"},
		{phone + "      service: telegram\n      chats: 1\n", 3, "needs `tokenFile`"},
		{phone + "      service: telegram\n      chats: 1\n      token: 123:s3cr3t\n", 6, "put it in its own file and set `tokenFile` to that file's path"},
		{phone + "      service: telegram\n      chats: 1\n      123:s3cr3t: x\n", 6, "a setting that does not exist"},
		{phone + "      service: telegram\n      chats: 1\n      tokenFile: s3cr3t\n", 6, "must be an absolute path"},
		{phone + "      service: telegram\n      chats: 1\n      tokenFile: \"s3cr3t\n", 0, "not valid YAML"},
		{phone + "      service: ntfy\n      server: ntfy.sh\n      topic: not a topic\n", 6, "channel `Phone`, `topic`: Use up to 64 letters"},
		{phone + "      service: ntfy\n      server: ntfy.sh\n      topic: a\n    phone: {}\n", 7, "same name"},
	} {
		s := open(t, c.text)
		p := s.State().Problem
		if p == nil {
			t.Errorf("%q: no problem", c.text)
			continue
		}
		if !strings.Contains(p.Text, c.want) || c.line != 0 && p.Line != c.line {
			t.Errorf("%q: line %d: %s", c.text, p.Line, p.Text)
		}
		if strings.Contains(p.Text, "s3cr3t") {
			t.Errorf("%q: the problem shows the secret: %s", c.text, p.Text)
		}
		if !s.State().Defaults || !reflect.DeepEqual(s.now, Default()) {
			t.Errorf("%q: not the defaults", c.text)
		}
	}
}

func TestAChangeKeepsTheRestOfTheFile(t *testing.T) {
	s := open(t, `# Mine
images:
    removeReplaced: true # keep
    # at night
    update: { on: false, at: '04:00' }
alerts:
    # too loud
    muted: [caddy, gone]
# the end
`)
	sc := s.Schedule()
	sc.Update = images.Daily{On: true, At: "02:15"}
	sc.Prune.On = true
	if err := s.SetSchedule(sc); err != nil {
		t.Fatal(err)
	}
	want := `# Mine
images:
  removeReplaced: true # keep
  # at night
  update: {on: true, at: '02:15'}
  prune:
    on: true
alerts:
  # too loud
  muted: [caddy, gone]
# the end
`
	if got := readFile(t, s.File); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	if s.Schedule() != sc {
		t.Errorf("schedule %+v", s.Schedule())
	}
	// The app's own change is no news to the pages.
	s.poll()
	s.poll()
	if v := s.State().Version; v != 0 {
		t.Errorf("version %d", v)
	}
	if info, _ := os.Stat(s.File); info.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", info.Mode().Perm())
	}
}

func TestAChangeInAFileWithOnlyComments(t *testing.T) {
	s := open(t, "# Mine\n")
	e := alerts.DefaultEvents
	e.SignIn = false
	if err := s.SetEvents(e); err != nil {
		t.Fatal(err)
	}
	if got, want := readFile(t, s.File), "# Mine\n\nalerts:\n  events:\n    signIn: false\n"; got != want {
		t.Errorf("got:\n%s", got)
	}
}

func TestAChangeLeavesAnAnchorsOtherUses(t *testing.T) {
	s := open(t, "images:\n  update: &daily { on: false, at: \"04:00\" }\n  prune: *daily\n")
	sc := s.Schedule()
	sc.Prune.On = true
	if err := s.SetSchedule(sc); err != nil {
		t.Fatal(err)
	}
	if got := s.Schedule(); got.Update.On || !got.Prune.On || got.Prune.At != "04:00" {
		t.Errorf("got %+v from:\n%s", got, readFile(t, s.File))
	}
}

func TestByHandAppliesOnceStable(t *testing.T) {
	s := open(t, "")
	schedules := s.WatchSchedule(t.Context())
	<-schedules
	writeFile(t, s.File, "images:\n  removeReplaced: false\n")
	s.poll()
	if s.Schedule() != images.DefaultSchedule {
		t.Error("taken at the first look")
	}
	s.poll()
	if s.Schedule().RemoveReplaced || (<-schedules).RemoveReplaced || s.State().Version != 1 {
		t.Errorf("not taken: %+v, %+v", s.Schedule(), s.State())
	}

	// Gone, the defaults hold, and the app's next change makes it again.
	if err := os.Remove(s.File); err != nil {
		t.Fatal(err)
	}
	s.poll()
	s.poll()
	if s.Schedule() != images.DefaultSchedule || s.State().Version != 2 {
		t.Errorf("without the file: %+v", s.Schedule())
	}
	if err := s.SetMuted([]string{"docker-caddy.service"}, true); err != nil {
		t.Fatal(err)
	}
	if text := readFile(t, s.File); !strings.Contains(text, "muted: [caddy]") || !strings.Contains(text, "removeReplaced: true") {
		t.Errorf("made again:\n%s", text)
	}
}

func TestAChangeByHandNotSeenYetStays(t *testing.T) {
	s := open(t, "")
	sc := s.Schedule()
	sc.Update.On = true
	writeFile(t, s.File, "images:\n  removeReplaced: false\n  update: { at: \"01:00\" }\n")
	if err := s.SetSchedule(sc); err != nil {
		t.Fatal(err)
	}
	if want := (images.Schedule{Update: images.Daily{On: true, At: "01:00"}, Prune: images.Daily{At: "05:30"}}); s.Schedule() != want {
		t.Errorf("got %+v", s.Schedule())
	}
}

func TestNotValidKeepsTheLastAndRefusesChanges(t *testing.T) {
	s := open(t, "images:\n  removeReplaced: false\n")
	const wrong = "images:\n  onn: true\n"
	byHand(t, s, wrong)
	st := s.State()
	if st.Problem == nil || st.Defaults || s.Schedule().RemoveReplaced {
		t.Fatalf("state %+v, schedule %+v", st, s.Schedule())
	}
	var invalid *InvalidError
	for what, err := range map[string]error{
		"schedule": s.SetSchedule(images.DefaultSchedule),
		"events":   s.SetEvents(alerts.DefaultEvents),
		"muted":    s.SetMuted(units[:1], true),
		"add":      s.AddChannel(telegram),
		"change":   s.ChangeChannel("Phone", telegram),
		"remove":   s.RemoveChannel("Phone"),
	} {
		if !errors.As(err, &invalid) || !strings.Contains(err.Error(), "line 2") {
			t.Errorf("%s: %v", what, err)
		}
	}
	if readFile(t, s.File) != wrong {
		t.Error("the file changed")
	}
	if left, _ := os.ReadDir(s.Secrets); len(left) != 0 {
		t.Errorf("secrets left: %v", left)
	}
	byHand(t, s, "images:\n  removeReplaced: true\n")
	if s.State().Problem != nil || !s.Schedule().RemoveReplaced {
		t.Errorf("corrected: %+v", s.State())
	}
}

func TestMutedByContainer(t *testing.T) {
	s := open(t, "alerts:\n  muted: [gone, jellyfin]\n")
	if got := s.Alerts().Muted; !slices.Equal(got, []string{"docker-jellyfin.service"}) {
		t.Errorf("read %v", got)
	}
	muted := s.WatchMuted(t.Context())
	<-muted
	for _, c := range []struct {
		units []string
		muted bool
		file  string
	}{
		{[]string{"docker-caddy.service", "docker-jellyfin.service"}, true, "[gone, jellyfin, caddy]"},
		{[]string{"docker-jellyfin.service"}, false, "[gone, caddy]"},
		// Two have this name: said whole.
		{[]string{"podman-twin.service"}, true, "[gone, caddy, podman-twin.service]"},
	} {
		if err := s.SetMuted(c.units, c.muted); err != nil {
			t.Fatal(err)
		}
		if text := readFile(t, s.File); text != "alerts:\n  muted: "+c.file+"\n" {
			t.Errorf("%+v:\n%s", c, text)
		}
		<-muted
	}
	// Named alone it is both, and one goes back on.
	byHand(t, s, "alerts:\n  muted: [twin]\n")
	if err := s.SetMuted([]string{"docker-twin.service"}, false); err != nil {
		t.Fatal(err)
	}
	if got := s.Alerts().Muted; !slices.Equal(got, []string{"podman-twin.service"}) {
		t.Errorf("left %v", got)
	}
}

var telegram = alerts.Channel{Name: "My phone", Service: "telegram", Fields: map[string]string{"token": "123:s3cr3t", "chats": "12345"}}

func TestChannels(t *testing.T) {
	s := open(t, "alerts:\n  channels: {}\n")
	for _, c := range []alerts.Channel{telegram, {Name: "A", Service: "ntfy", Fields: map[string]string{"server": "ntfy.sh", "topic": "abc"}}} {
		if err := s.AddChannel(c); err != nil {
			t.Fatal(err)
		}
	}
	secret := filepath.Join(s.Secrets, "my-phone-token")
	want := `alerts:
  channels:
    My phone:
      service: telegram
      tokenFile: ` + secret + `
      chats: "12345"
    A:
      service: ntfy
      server: ntfy.sh
      topic: abc
`
	if got := readFile(t, s.File); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	if got := readFile(t, secret); got != "123:s3cr3t\n" {
		t.Errorf("secret %q", got)
	}
	for path, mode := range map[string]os.FileMode{secret: 0o600, s.Secrets: 0o700} {
		if info, _ := os.Stat(path); info.Mode().Perm() != mode {
			t.Errorf("%s is %v", path, info.Mode().Perm())
		}
	}

	// Renamed: same place, comments and secret.
	byHand(t, s, strings.Replace(want, "    My phone:", "    # the bot\n    My phone:", 1))
	renamed := alerts.Channel{Name: "Bot", Service: "telegram", Fields: map[string]string{"chats": "6"}}
	if err := s.ChangeChannel("My phone", renamed); err != nil {
		t.Fatal(err)
	}
	want = strings.NewReplacer("    My phone:", "    # the bot\n    Bot:", `"12345"`, `"6"`).Replace(want)
	if got := readFile(t, s.File); got != want {
		t.Errorf("renamed:\n%s\nwant:\n%s", got, want)
	}

	// A new secret takes the old one's file; another service leaves it.
	renamed.Fields["token"] = "456:n3w"
	if err := s.ChangeChannel("Bot", renamed); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, secret); got != "456:n3w\n" {
		t.Errorf("secret %q", got)
	}
	if err := s.ChangeChannel("Bot", alerts.Channel{Name: "Bot", Service: "gotify", Fields: map[string]string{"server": "https://g.lan", "token": "Abcdefghijklmno"}}); err != nil {
		t.Fatal(err)
	}
	if left, _ := os.ReadDir(s.Secrets); len(left) != 1 || left[0].Name() != "bot-token" {
		t.Errorf("secrets %v", left)
	}
	if err := s.RemoveChannel("Bot"); err != nil {
		t.Fatal(err)
	}
	if left, _ := os.ReadDir(s.Secrets); len(left) != 0 {
		t.Errorf("secrets left: %v", left)
	}
	if err := s.RemoveChannel("Bot"); !errors.Is(err, alerts.ErrNoChannel) {
		t.Errorf("removed twice: %v", err)
	}
}

func TestChannelsAreByName(t *testing.T) {
	const ntfy = ": { service: ntfy, server: ntfy.sh, topic: abc }\n"
	s := open(t, "alerts:\n  channels:\n    Zed"+ntfy+"    bot"+ntfy+"    Any"+ntfy)
	var got []string
	for _, c := range s.Alerts().Channels {
		got = append(got, c.Name)
	}
	if want := []string{"Any", "bot", "Zed"}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestTheUsersSecretStays(t *testing.T) {
	theirs := filepath.Join(t.TempDir(), "telegram")
	writeFile(t, theirs, "123:s3cr3t\n")
	s := open(t, "alerts:\n  channels:\n    Bot:\n      service: telegram\n      chats: 1\n      tokenFile: "+theirs+"\n")
	if c := s.Alerts().Channels[0]; c.Files["token"] != (alerts.SecretFile{Path: theirs}) || s.State().Channels != nil {
		t.Fatalf("%+v, %+v", c, s.State())
	}
	if err := s.ChangeChannel("Bot", alerts.Channel{Name: "Bot", Service: "telegram", Fields: map[string]string{"chats": "2", "token": "typed"}}); err != nil {
		t.Fatal(err)
	}
	if got := s.Alerts().Channels[0]; got.Fields["chats"] != "2" || got.Files["token"].Path != theirs {
		t.Errorf("changed: %+v", got)
	}
	if err := s.RemoveChannel("Bot"); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, theirs); got != "123:s3cr3t\n" {
		t.Errorf("their secret is now %q", got)
	}
}

func TestASecretThatDoesNotReadIsTheChannelsProblem(t *testing.T) {
	theirs := filepath.Join(t.TempDir(), "telegram")
	s := open(t, "alerts:\n  channels:\n    Bot:\n      service: telegram\n      chats: 1\n      tokenFile: "+theirs+"\n")
	states := s.WatchState(t.Context())
	<-states
	st := s.State()
	if st.Problem != nil || len(st.Channels) != 1 || st.Channels[0].Text != "could not read its `tokenFile`: no such file or directory" {
		t.Fatalf("state %+v", st)
	}
	for text, want := range map[string]string{"\n": "it is empty", "s3cr3t": "is not valid for Telegram"} {
		writeFile(t, theirs, text)
		s.poll()
		if st := <-states; len(st.Channels) != 1 || !strings.Contains(st.Channels[0].Text, want) || strings.Contains(st.Channels[0].Text, "s3cr3t") {
			t.Errorf("%q: %+v", text, st)
		}
	}
	// There at last, without a change to the settings.
	writeFile(t, theirs, "123:abc")
	s.poll()
	if st := <-states; st.Channels != nil || st.Version != 0 {
		t.Errorf("state %+v", st)
	}
}

func TestInMemory(t *testing.T) {
	s := Open(t.Context(), Options{Units: units, Groups: groups})
	if err := s.AddChannel(telegram); err != nil {
		t.Fatal(err)
	}
	if !s.First() {
		t.Error("not new")
	}
	v, err := s.Secret(s.Alerts().Channels[0].Files["token"].Path)
	if err != nil || v != "123:s3cr3t" {
		t.Errorf("secret %q, %v", v, err)
	}
	if err := s.RemoveChannel("My phone"); err != nil || len(s.memory) != 1 {
		t.Errorf("left %v, %v", s.memory, err)
	}
}

func TestALinkStaysOne(t *testing.T) {
	dir := t.TempDir()
	target, link := filepath.Join(dir, "target"), filepath.Join(dir, FileName)
	writeFile(t, target, "images: {}\n")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	s := Open(t.Context(), Options{File: link})
	if err := s.SetMuted(nil, true); err != nil {
		t.Fatal(err)
	}
	if to, _ := os.Readlink(link); to != target || !strings.Contains(readFile(t, target), "muted") {
		t.Errorf("the link leads to %q", to)
	}
}

func TestManaged(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "nix.json")
	text := `{"images":{"removeReplaced":false},"alerts":{"channels":{"Phone":{"service":"ntfy","server":"ntfy.sh","topic":"n"}}}}`
	writeFile(t, file, text)
	s := Open(t.Context(), Options{File: file, Managed: true, Secrets: filepath.Join(dir, "secrets"), Units: units, Groups: groups})
	if !s.State().Managed || s.Schedule().RemoveReplaced || s.First() {
		t.Errorf("state %+v, schedule %+v", s.State(), s.Schedule())
	}
	secret := alerts.Channel{Name: "Other", Service: "ntfy", Fields: map[string]string{"server": "ntfy.sh", "topic": "o", "token": "tk"}}
	for what, err := range map[string]error{
		"schedule": s.SetSchedule(images.DefaultSchedule),
		"timeout":  s.SetSessionTimeout("1h"),
		"events":   s.SetEvents(alerts.DefaultEvents),
		"muted":    s.SetMuted(units[:1], true),
		"add":      s.AddChannel(secret),
		"change":   s.ChangeChannel("Phone", secret),
		"remove":   s.RemoveChannel("Phone"),
	} {
		if !errors.Is(err, ErrManaged) {
			t.Errorf("%s: %v", what, err)
		}
	}
	if readFile(t, file) != text {
		t.Error("the file changed")
	}
	if _, err := os.Stat(filepath.Join(dir, "secrets")); err == nil {
		t.Error("a secret was written")
	}
}

func TestManagedFileMissingIsNotMade(t *testing.T) {
	file := filepath.Join(t.TempDir(), "nix.json")
	s := Open(t.Context(), Options{File: file, Managed: true})
	if _, err := os.Stat(file); err == nil || s.State().Problem == nil {
		t.Errorf("made it, or no problem: %+v", s.State())
	}
}

func TestCheck(t *testing.T) {
	for text, want := range map[string]string{
		`{}`: "",
		`{"sessions":{"timeout":"1h"},"alerts":{"muted":["nope"],"channels":{"T":{"service":"telegram","chats":123,"tokenFile":"/not/there"}}}}`: "",
		`{"imagse":{}}`:                 "unknown setting `imagse`",
		`{"sessions":{"timeout":"1m"}}`: "`sessions.timeout` must be one of `access`, `1h`, `6h`, `12h`, `1d`, `1w`, `30d`",
		// Wrong whatever its secret holds.
		`{"alerts":{"channels":{"T":{"service":"telegram","chats":",","tokenFile":"/not/there"}}}}`: "channel `T`, `chats`: Write at least one chat",
	} {
		got := ""
		if p := Check([]byte(text)); p != nil {
			got = p.Text
		}
		if got != want {
			t.Errorf("%s: %q, want %q", text, got, want)
		}
	}
}

func TestSessionTimeout(t *testing.T) {
	s := open(t, "# mine\n")
	if s.SessionTimeout() != auth.DefaultTimeout {
		t.Errorf("default %q", s.SessionTimeout())
	}
	if err := s.SetSessionTimeout("2h"); !errors.Is(err, auth.ErrTimeout) {
		t.Errorf("unknown: %v", err)
	}
	if err := s.SetSessionTimeout("1h"); err != nil || s.SessionTimeout() != "1h" {
		t.Errorf("set: %v, %q", err, s.SessionTimeout())
	}
	byHand(t, s, "sessions: {timeout: access}\n")
	if s.SessionTimeout() != auth.TimeoutAccess {
		t.Errorf("by hand: %q", s.SessionTimeout())
	}
}
