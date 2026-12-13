package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

// Lifetime is how long a sign-in lasts without being used.
const Lifetime = 30 * 24 * time.Hour

// renewAfter is how stale a session's last use may get before it is written down again: the
// file changes at most this often per browser, not on every request.
const renewAfter = time.Hour

// Session is one signed-in browser.
type Session struct {
	// ID names the session to the user, to sign it out; it opens nothing.
	ID       string    `json:"id"`
	Browser  string    `json:"browser"`
	Created  time.Time `json:"created"`
	LastSeen time.Time `json:"lastSeen"`
	// Token is the hash of what the browser's cookie holds: the file alone lets no one in.
	Token string `json:"token"`
}

// Expires is when the session ends if not used again.
func (s Session) Expires() time.Time { return s.LastSeen.Add(Lifetime) }

// saved is the sessions file: the sessions, and which password they were opened with.
type saved struct {
	Password string    `json:"password"`
	Sessions []Session `json:"sessions"`
}

// Gate signs a browser in with the password, and keeps its session until it signs out, is
// signed out from another, goes unused for Lifetime or the password changes.
type Gate struct {
	password *Password
	// FailDelay is how long a wrong password waits before the answer; attempts go one at a time,
	// so guesses cannot be made faster than this.
	FailDelay time.Duration
	now       func() time.Time

	attempt sync.Mutex
	mu      sync.Mutex
	file    string // empty: sessions last until the app stops
	saved   saved
}

// NewGate returns a gate for password, keeping its sessions in dir (empty: in memory only).
func NewGate(password *Password, dir string) (*Gate, error) {
	g := &Gate{password: password, FailDelay: time.Second, now: time.Now}
	g.saved.Password = fingerprint(password.encoded)
	if dir == "" {
		return g, nil
	}
	g.file = filepath.Join(dir, "sessions.json")
	b, err := os.ReadFile(g.file)
	if errors.Is(err, fs.ErrNotExist) {
		return g, nil
	}
	if err != nil {
		return nil, err
	}
	var s saved
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, err
	}
	// A new password signs every browser out.
	if s.Password == g.saved.Password {
		g.saved.Sessions = s.Sessions
	}
	return g, nil
}

// SignIn checks password and, when right, opens a session for the browser that userAgent
// describes and returns the token for its cookie.
func (g *Gate) SignIn(password, userAgent string) (token string, s Session, err error) {
	g.attempt.Lock()
	defer g.attempt.Unlock()
	if !g.password.Check(password) {
		time.Sleep(g.FailDelay)
		return "", Session{}, ErrWrongPassword
	}
	token = random(32)
	now := g.now().Truncate(time.Second)
	s = Session{ID: random(8), Browser: Browser(userAgent), Created: now, LastSeen: now, Token: fingerprint(token)}

	g.mu.Lock()
	defer g.mu.Unlock()
	g.saved.Sessions = append(g.saved.Sessions, s)
	return token, s, g.save()
}

// ErrWrongPassword is a sign-in with the wrong password.
var ErrWrongPassword = errors.New("wrong password")

// Check returns the session token opens, noting it is in use. renewed tells that its expiry
// moved, so the cookie can follow.
func (g *Gate) Check(token string) (s Session, renewed, ok bool) {
	if token == "" {
		return Session{}, false, false
	}
	hash := fingerprint(token)
	g.mu.Lock()
	defer g.mu.Unlock()
	now := g.now()
	i := slices.IndexFunc(g.saved.Sessions, func(s Session) bool { return s.Token == hash })
	if i < 0 || !now.Before(g.saved.Sessions[i].Expires()) {
		return Session{}, false, false
	}
	if now.Sub(g.saved.Sessions[i].LastSeen) >= renewAfter {
		g.saved.Sessions[i].LastSeen = now.Truncate(time.Second)
		renewed = g.save() == nil
	}
	return g.saved.Sessions[i], renewed, true
}

// Sessions lists the sessions still open, the most recently used first.
func (g *Gate) Sessions() []Session {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := g.now()
	var list []Session
	for _, s := range g.saved.Sessions {
		if now.Before(s.Expires()) {
			list = append(list, s)
		}
	}
	slices.SortFunc(list, func(a, b Session) int { return b.LastSeen.Compare(a.LastSeen) })
	return list
}

// SignOut ends the session with id, reporting whether there was one.
func (g *Gate) SignOut(id string) (bool, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	n := len(g.saved.Sessions)
	g.saved.Sessions = slices.DeleteFunc(g.saved.Sessions, func(s Session) bool { return s.ID == id })
	if len(g.saved.Sessions) == n {
		return false, nil
	}
	return true, g.save()
}

// save writes the sessions down, dropping the expired ones. The caller holds mu.
func (g *Gate) save() error {
	now := g.now()
	g.saved.Sessions = slices.DeleteFunc(g.saved.Sessions, func(s Session) bool { return !now.Before(s.Expires()) })
	if g.file == "" {
		return nil
	}
	b, err := json.MarshalIndent(g.saved, "", "  ")
	if err != nil {
		return err
	}
	// Through a temporary file, so a crash never leaves half a file.
	tmp := g.file + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, g.file)
}

func random(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b) // never fails
	return hex.EncodeToString(b)
}

func fingerprint(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}
