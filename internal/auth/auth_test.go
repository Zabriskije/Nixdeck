package auth

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestHashAndCheck(t *testing.T) {
	h := Hash("hunter2")
	if !strings.HasPrefix(h, "$argon2id$v=19$m=65536,t=3,p=4$") {
		t.Fatalf("hash %q", h)
	}
	if Hash("hunter2") == h {
		t.Fatal("two hashes of the same password match: no salt")
	}
	p, err := ParsePassword(h + "\n")
	if err != nil {
		t.Fatal(err)
	}
	if !p.Check("hunter2") || p.Check("hunter3") || p.Check("") {
		t.Fatal("wrong check")
	}
}

// Hashes made with other settings, as the earlier defaults, keep working: each carries its own.
func TestOtherSettingsStillCheck(t *testing.T) {
	p, err := ParsePassword("$argon2id$v=19$m=19456,t=2,p=1$1wkvsbv8Ke0MF2MOpv2X8A$kI4ZyIw8EOMyTbWOs2ac7xSSDWB7CGBpzqFFwTJiP2w")
	if err != nil || !p.Check("test") || p.Check("Test") {
		t.Fatalf("got %v", err)
	}
}

func TestParsePasswordRefuses(t *testing.T) {
	good := strings.Split(Hash("x"), "$")
	with := func(i int, v string) string {
		parts := append([]string(nil), good...)
		parts[i] = v
		return strings.Join(parts, "$")
	}
	for _, h := range []string{
		"",
		"hunter2",
		"$2b$10$abcdefghijklmnopqrstuuABCDEFGHIJKLMNOPQRSTUVWXYZ01234", // bcrypt
		with(1, "argon2i"),
		with(2, "v=16"),
		with(3, "m=99999999,t=2,p=1"), // would take 95 GiB
		with(3, "m=19456,t=99,p=1"),
		with(3, "m=19456,t=2,p=0"),
		with(4, "!!"),
		with(5, "c2hvcnQ"), // a key too short
	} {
		if _, err := ParsePassword(h); err == nil {
			t.Errorf("%q accepted", h)
		}
	}
}

func newGate(t *testing.T, password, dir string) *Gate {
	t.Helper()
	p, err := ParsePassword(Hash(password))
	if err != nil {
		t.Fatal(err)
	}
	return gateFor(t, p, dir)
}

func gateFor(t *testing.T, p *Password, dir string) *Gate {
	t.Helper()
	g, err := NewGate(p, dir)
	if err != nil {
		t.Fatal(err)
	}
	g.FailDelay = 0
	return g
}

const firefox = "Mozilla/5.0 (X11; Linux x86_64; rv:140.0) Gecko/20100101 Firefox/140.0"

func TestSignInAndOut(t *testing.T) {
	g := newGate(t, "hunter2", "")
	now := time.Unix(1_000_000, 0)
	g.now = func() time.Time { return now }

	if _, _, err := g.SignIn("wrong", firefox, ""); err != ErrWrongPassword {
		t.Fatalf("wrong password: %v", err)
	}
	work, s, err := g.SignIn("hunter2", firefox, "")
	if err != nil || s.Browser != "Firefox on Linux" || !s.LastSeen.Equal(now) {
		t.Fatalf("got %+v %v", s, err)
	}
	home, _, _ := g.SignIn("hunter2", "", "")
	if got, _, ok := g.Check(work, ""); !ok || got.ID != s.ID {
		t.Fatal("own token refused")
	}
	for _, bad := range []string{"", "x", s.ID, s.Token, work + "x"} {
		if _, _, ok := g.Check(bad, ""); ok {
			t.Errorf("%q accepted", bad)
		}
	}
	if len(g.Sessions()) != 2 {
		t.Fatalf("sessions %+v", g.Sessions())
	}

	if found, err := g.SignOut(s.ID); !found || err != nil {
		t.Fatalf("sign out: %v %v", found, err)
	}
	if _, _, ok := g.Check(work, ""); ok {
		t.Fatal("signed out, still in")
	}
	if _, _, ok := g.Check(home, ""); !ok {
		t.Fatal("signing one browser out signed the other out too")
	}
	if found, _ := g.SignOut(s.ID); found {
		t.Fatal("signed out twice")
	}
}

func TestSessionsExpireUnlessUsed(t *testing.T) {
	g := newGate(t, "hunter2", "")
	now := time.Unix(1_000_000, 0)
	g.now = func() time.Time { return now }
	month := Timeouts[DefaultTimeout]
	token, _, _ := g.SignIn("hunter2", "", "")

	now = now.Add(month - time.Minute)
	if _, _, ok := g.Check(token, ""); !ok {
		t.Fatal("ended before its time")
	}
	now = now.Add(month - time.Minute)
	if _, _, ok := g.Check(token, ""); !ok {
		t.Fatal("use did not keep it")
	}
	now = now.Add(month)
	if _, _, ok := g.Check(token, ""); ok || len(g.Sessions()) != 0 {
		t.Fatal("unused for a month, still in")
	}
}

func TestTimeout(t *testing.T) {
	dir := t.TempDir()
	g := newGate(t, "hunter2", dir)
	now := time.Unix(1_000_000, 0)
	g.now = func() time.Time { return now }
	token, s, _ := g.SignIn("hunter2", "", "")

	if g.Timeout() != DefaultTimeout {
		t.Fatalf("default %q", g.Timeout())
	}
	if err := g.SetTimeout("2h"); err != ErrTimeout {
		t.Fatalf("unknown timeout: %v", err)
	}
	if err := g.SetTimeout("1h"); err != nil {
		t.Fatal(err)
	}
	if g := gateFor(t, g.password, dir); g.Timeout() != "1h" {
		t.Fatalf("lost through a restart: %q", g.Timeout())
	}

	_, release := g.Hold(context.Background(), s.ID)
	now = now.Add(3 * time.Hour)
	if _, _, ok := g.Check(token, ""); !ok {
		t.Fatal("ended while in use")
	}
	release()
	now = now.Add(time.Hour - time.Second)
	if _, _, ok := g.Check(token, ""); !ok {
		t.Fatal("ended before its time")
	}
	now = now.Add(2 * time.Hour)
	if _, _, ok := g.Check(token, ""); ok {
		t.Fatal("unused for two hours, still in")
	}
}

func TestTimeoutAccess(t *testing.T) {
	g := newGate(t, "hunter2", "")
	now := time.Unix(1_000_000, 0)
	g.now = func() time.Time { return now }
	if err := g.SetTimeout(TimeoutAccess); err != nil {
		t.Fatal(err)
	}
	if !g.CookieExpires(now).IsZero() {
		t.Fatal("the cookie outlives the browser")
	}
	token, s, _ := g.SignIn("hunter2", "", "")

	// A page open, then reloaded.
	_, release := g.Hold(context.Background(), s.ID)
	now = now.Add(time.Hour)
	release()
	now = now.Add(closeGrace / 2)
	if _, _, ok := g.Check(token, ""); !ok {
		t.Fatal("ended on a reload")
	}
	now = now.Add(closeGrace)
	if _, _, ok := g.Check(token, ""); ok {
		t.Fatal("page closed, still in")
	}
}

func TestSigningOutEndsItsRequests(t *testing.T) {
	g := newGate(t, "hunter2", "")
	_, s, _ := g.SignIn("hunter2", "", "")
	_, other, _ := g.SignIn("hunter2", "", "")
	ctx, release := g.Hold(context.Background(), s.ID)
	defer release()
	otherCtx, releaseOther := g.Hold(context.Background(), other.ID)
	defer releaseOther()

	if _, err := g.SignOut(s.ID); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ctx.Done():
	case <-time.After(time.Second):
		t.Fatal("signed out, its request goes on")
	}
	if otherCtx.Err() != nil {
		t.Fatal("another browser's request ended")
	}
	release()
	if _, release := g.Hold(context.Background(), other.ID); release == nil {
		t.Fatal("no release")
	} else {
		release()
	}
	if otherCtx.Err() != nil {
		t.Fatal("a second request on the same session ended the first")
	}
}

func TestSessionsAreKept(t *testing.T) {
	dir := t.TempDir()
	p, _ := ParsePassword(Hash("hunter2"))
	token, _, err := gateFor(t, p, dir).SignIn("hunter2", firefox, "")
	if err != nil {
		t.Fatal(err)
	}

	if _, _, ok := gateFor(t, p, dir).Check(token, ""); !ok {
		t.Fatal("lost through a restart")
	}
	info, err := os.Stat(filepath.Join(dir, "sessions.json"))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("file %v %v", info, err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "sessions.json"))
	if strings.Contains(string(b), token) {
		t.Fatal("the token itself is in the file")
	}

	// The same password hashed again is a new hash: a new password, as far as anyone can tell.
	if _, _, ok := newGate(t, "hunter2", dir).Check(token, ""); ok {
		t.Fatal("still in with a new password")
	}
}

func TestChooseInTheBrowser(t *testing.T) {
	dir := t.TempDir()
	g := gateFor(t, nil, dir)
	code := g.Code()
	if len(code) != 14 || g.Declared() {
		t.Fatalf("code %q, declared %v", code, g.Declared())
	}
	if _, _, err := g.SignIn("hunter22", firefox, ""); !errors.Is(err, ErrNoPassword) {
		t.Fatalf("sign-in before a password: %v", err)
	}
	if _, _, err := g.Choose("AAAA-AAAA-AAAA", "hunter22", firefox, ""); !errors.Is(err, ErrWrongCode) {
		t.Fatalf("wrong code: %v", err)
	}
	if _, _, err := g.Choose(code, "short", firefox, ""); !errors.Is(err, ErrShortPassword) {
		t.Fatalf("short password: %v", err)
	}
	// Typed without dashes and in lower case, as someone copying it by hand might.
	token, _, err := g.Choose(strings.ToLower(strings.ReplaceAll(code, "-", "")), "hunter22", firefox, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, ok := g.Check(token, ""); !ok || g.Code() != "" {
		t.Fatalf("after choosing: signed in %v, code %q", ok, g.Code())
	}
	if _, _, err := g.Choose(code, "other", firefox, ""); !errors.Is(err, ErrPasswordChosen) {
		t.Fatalf("choosing twice: %v", err)
	}

	info, err := os.Stat(filepath.Join(dir, PasswordFile))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("password file: %v %v", info, err)
	}
	again := gateFor(t, nil, dir)
	if _, _, ok := again.Check(token, ""); !ok || again.Code() != "" {
		t.Fatal("a restart forgot the chosen password")
	}
	if _, _, err := again.SignIn("hunter22", firefox, ""); err != nil {
		t.Fatal(err)
	}
}

func TestChangeInTheBrowser(t *testing.T) {
	dir := t.TempDir()
	g := gateFor(t, nil, dir)
	mine, me, err := g.Choose(g.Code(), "hunter22", firefox, "")
	if err != nil {
		t.Fatal(err)
	}
	other, _, err := g.SignIn("hunter22", firefox, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := g.Change(me.ID, "nope", "swordfish"); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("wrong current password: %v", err)
	}
	if err := g.Change(me.ID, "hunter22", "short"); !errors.Is(err, ErrShortPassword) {
		t.Fatalf("short new password: %v", err)
	}
	if err := g.Change(me.ID, "hunter22", "swordfish"); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := g.Check(mine, ""); !ok {
		t.Error("the browser that changed it was signed out")
	}
	if _, _, ok := g.Check(other, ""); ok {
		t.Error("another browser kept its session")
	}
	if _, _, err := gateFor(t, nil, dir).SignIn("swordfish", firefox, ""); err != nil {
		t.Errorf("the new password after a restart: %v", err)
	}
	if _, _, err := g.SignIn("hunter22", firefox, ""); !errors.Is(err, ErrWrongPassword) {
		t.Errorf("the old password: %v", err)
	}
}

func TestDeclaredWins(t *testing.T) {
	dir := t.TempDir()
	chosen := gateFor(t, nil, dir)
	if _, _, err := chosen.Choose(chosen.Code(), "hunter22", firefox, ""); err != nil {
		t.Fatal(err)
	}
	g := newGate(t, "swordfish", dir)
	if !g.Declared() || g.Code() != "" {
		t.Fatal("not declared")
	}
	if _, _, err := g.SignIn("hunter22", firefox, ""); !errors.Is(err, ErrWrongPassword) {
		t.Errorf("the password chosen in the browser: %v", err)
	}
	token, s, err := g.SignIn("swordfish", firefox, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := g.Change(s.ID, "swordfish", "other"); !errors.Is(err, ErrDeclared) {
		t.Errorf("changing a declared password: %v", err)
	}
	if _, _, ok := g.Check(token, ""); !ok {
		t.Error("signed out")
	}
}

func TestBrowser(t *testing.T) {
	for ua, want := range map[string]string{
		firefox: "Firefox on Linux",
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Safari/605.1.15":                  "Safari on macOS",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0.0.0 Safari/537.36 Edg/130.0.0.0":          "Edge on Windows",
		"Mozilla/5.0 (Linux; Android 14) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0.0.0 Mobile Safari/537.36":                           "Chrome on Android",
		"Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) CriOS/130.0 Mobile/15E148 Safari/604.1": "Chrome on iOS",
		"curl/8.11.0": "curl",
		"":            "A browser",
	} {
		if got := Browser(ua); got != want {
			t.Errorf("%q: got %q, want %q", ua, got, want)
		}
	}
}
