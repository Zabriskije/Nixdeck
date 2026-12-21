package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/zabriskije/sysdeck/internal/watch"
)

// PasswordFile is the file in the state folder that keeps the hash of a password chosen in the
// browser.
const PasswordFile = "password"

// Timeouts are how long a session may go unused before it ends, by the name the API gives
// them. A request in progress, an open page's event stream included, keeps its session in use.
var Timeouts = map[string]time.Duration{
	TimeoutAccess: closeGrace,
	"1h":          time.Hour,
	"6h":          6 * time.Hour,
	"12h":         12 * time.Hour,
	"1d":          24 * time.Hour,
	"1w":          7 * 24 * time.Hour,
	"1m":          30 * 24 * time.Hour,
}

// TimeoutAccess ends a session once its browser has no page open: every visit asks again.
const TimeoutAccess = "access"

// DefaultTimeout is the timeout until one is chosen.
const DefaultTimeout = "1m"

// closeGrace is how long a session outlives its last open page with TimeoutAccess: room for a
// reload.
const closeGrace = 30 * time.Second

// cookieLife is how long a browser keeps its cookie past its last use: the longest timeout, so
// the gate alone decides when a session ends.
const cookieLife = 30 * 24 * time.Hour

// ErrTimeout is a timeout not among Timeouts.
var ErrTimeout = errors.New("no such timeout")

// Session is one signed-in browser.
type Session struct {
	// ID names the session to the user, to sign it out; it opens nothing.
	ID      string `json:"id"`
	Browser string `json:"browser"`
	// IP is the address it was last used from.
	IP       string    `json:"ip"`
	Created  time.Time `json:"created"`
	LastSeen time.Time `json:"lastSeen"`
	// Token is the hash of what the browser's cookie holds: the file alone lets no one in.
	Token string `json:"token"`
}

// saved is the sessions file: the sessions, which password they were opened with, and how long
// they last unused.
type saved struct {
	Password string    `json:"password"`
	Timeout  string    `json:"timeout,omitempty"`
	Sessions []Session `json:"sessions"`
}

// Gate signs a browser in with the password, and keeps its session until it signs out, is
// signed out from another, goes unused for the chosen timeout or the password changes.
//
// The password is declared (set by the configuration, never changed here) or chosen in the
// browser: until it is, the gate holds a one-time code, which the first visit needs to choose it.
type Gate struct {
	// FailDelay is how long a wrong password or code waits before the answer; attempts go one
	// at a time, so guesses cannot be made faster than this.
	FailDelay time.Duration
	now       func() time.Time
	declared  bool

	attempt sync.Mutex
	mu      sync.Mutex
	// nil until chosen in the browser.
	password *Password
	// code is the one-time code while no password is chosen, without its dashes.
	code   string
	chosen string // where a password chosen in the browser is kept; empty: in memory only
	file   string // where the sessions are kept; empty: they last until the app stops
	saved  saved
	// written is when the sessions file was last written: last uses are noted in memory, and in
	// the file only now and then.
	written time.Time
	// held is the requests in progress, by session.
	held map[string]*holding
	// signIns has each session a password opens.
	signIns watch.Feed[Session]
}

// holding is a session's requests in progress, and what ends them with the session.
type holding struct {
	n      int
	ctx    context.Context
	cancel context.CancelFunc
}

// NewGate returns a gate that keeps its sessions, and a password chosen in the browser, in dir
// (empty: in memory only). With declared nil the password is the one chosen in the browser, if
// any yet.
func NewGate(declared *Password, dir string) (*Gate, error) {
	g := &Gate{FailDelay: time.Second, now: time.Now, declared: declared != nil, password: declared, held: map[string]*holding{}}
	if dir != "" {
		g.chosen = filepath.Join(dir, PasswordFile)
		g.file = filepath.Join(dir, "sessions.json")
	}
	if !g.declared && g.chosen != "" {
		b, err := os.ReadFile(g.chosen)
		switch {
		case err == nil:
			p, err := ParsePassword(string(b))
			if err != nil {
				return nil, fmt.Errorf("%s: %w", g.chosen, err)
			}
			g.password = p
		case !errors.Is(err, fs.ErrNotExist):
			return nil, err
		}
	}
	if g.password == nil {
		g.code = newCode()
	} else {
		g.saved.Password = fingerprint(g.password.encoded)
	}
	if g.file == "" {
		return g, nil
	}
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
	if _, ok := Timeouts[s.Timeout]; ok {
		g.saved.Timeout = s.Timeout
	}
	// A new password signs every browser out.
	if g.password != nil && s.Password == g.saved.Password {
		g.saved.Sessions = s.Sessions
	}
	return g, nil
}

// Declared tells that the password comes from the configuration, so it cannot be changed here.
func (g *Gate) Declared() bool { return g.declared }

// Code is the one-time code that choosing the password needs, as ABCD-EFGH-JKMN; empty once
// the password is chosen.
func (g *Gate) Code() string {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.code == "" {
		return ""
	}
	return g.code[0:4] + "-" + g.code[4:8] + "-" + g.code[8:12]
}

var (
	// ErrWrongPassword is a sign-in, or a change, with the wrong password.
	ErrWrongPassword = errors.New("wrong password")
	// ErrNoPassword is a sign-in before a password is chosen.
	ErrNoPassword = errors.New("no password chosen yet")
	// ErrWrongCode is a password chosen with the wrong one-time code.
	ErrWrongCode = errors.New("wrong code")
	// ErrPasswordChosen is a password chosen when there is one already.
	ErrPasswordChosen = errors.New("a password is already set")
	// ErrDeclared is a change to a password the configuration sets.
	ErrDeclared = errors.New("the password is set by the configuration")
	// ErrShortPassword is a password chosen or changed to shorter than MinLength.
	ErrShortPassword = fmt.Errorf("the password needs at least %d characters", MinLength)
)

// MinLength is the fewest characters a new password may have.
const MinLength = 8

// CheckLength refuses a new password shorter than MinLength.
func CheckLength(password string) error {
	if utf8.RuneCountInString(password) < MinLength {
		return ErrShortPassword
	}
	return nil
}

// SignIn checks password and, when right, opens a session for the browser that userAgent
// describes, at ip, and returns the token for its cookie.
func (g *Gate) SignIn(password, userAgent, ip string) (token string, s Session, err error) {
	g.attempt.Lock()
	defer g.attempt.Unlock()
	p := g.current()
	if p == nil {
		return "", Session{}, ErrNoPassword
	}
	if !p.Check(password) {
		time.Sleep(g.FailDelay)
		return "", Session{}, ErrWrongPassword
	}
	g.mu.Lock()
	token, s, err = g.open(userAgent, ip)
	g.mu.Unlock()
	if err == nil {
		g.signIns.Publish(s)
	}
	return token, s, err
}

// WatchSignIns hands over each session the password opens from now on, until ctx ends; not the
// first, which chooses the password.
func (g *Gate) WatchSignIns(ctx context.Context) <-chan Session {
	return g.signIns.Watch(ctx)
}

// Choose sets the first password, with the one-time code, and signs the browser in.
func (g *Gate) Choose(code, password, userAgent, ip string) (token string, s Session, err error) {
	g.attempt.Lock()
	defer g.attempt.Unlock()
	g.mu.Lock()
	want := g.code
	g.mu.Unlock()
	if want == "" {
		return "", Session{}, ErrPasswordChosen
	}
	given := strings.ToUpper(strings.NewReplacer("-", "", " ", "").Replace(code))
	if subtle.ConstantTimeCompare([]byte(given), []byte(want)) != 1 {
		time.Sleep(g.FailDelay)
		return "", Session{}, ErrWrongCode
	}
	p, err := g.keep(password)
	if err != nil {
		return "", Session{}, err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.code = ""
	g.password = p
	g.saved.Password = fingerprint(p.encoded)
	g.saved.Sessions = nil
	return g.open(userAgent, ip)
}

// Change replaces a password chosen in the browser, checking the current one. The browser
// with session id stays signed in; every other one is signed out.
func (g *Gate) Change(id, current, next string) error {
	g.attempt.Lock()
	defer g.attempt.Unlock()
	if g.declared {
		return ErrDeclared
	}
	p := g.current()
	if p == nil {
		return ErrNoPassword
	}
	if !p.Check(current) {
		time.Sleep(g.FailDelay)
		return ErrWrongPassword
	}
	np, err := g.keep(next)
	if err != nil {
		return err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.password = np
	g.saved.Password = fingerprint(np.encoded)
	g.saved.Sessions = slices.DeleteFunc(g.saved.Sessions, func(s Session) bool { return s.ID != id })
	return g.save()
}

func (g *Gate) current() *Password {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.password
}

// keep hashes a password chosen in the browser and writes it down.
func (g *Gate) keep(password string) (*Password, error) {
	if err := CheckLength(password); err != nil {
		return nil, err
	}
	encoded := Hash(password)
	p, err := ParsePassword(encoded)
	if err != nil {
		return nil, err
	}
	if g.chosen != "" {
		if err := writeFile(g.chosen, []byte(encoded+"\n")); err != nil {
			return nil, err
		}
	}
	return p, nil
}

// open starts a session for the browser that userAgent describes, at ip. The caller holds mu.
func (g *Gate) open(userAgent, ip string) (token string, s Session, err error) {
	token = random(32)
	now := g.now().Truncate(time.Second)
	s = Session{ID: random(8), Browser: Browser(userAgent), IP: ip, Created: now, LastSeen: now, Token: fingerprint(token)}
	g.saved.Sessions = append(g.saved.Sessions, s)
	return token, s, g.save()
}

// Timeout is the name of how long a session lasts unused.
func (g *Gate) Timeout() string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.timeout()
}

func (g *Gate) timeout() string {
	if g.saved.Timeout == "" {
		return DefaultTimeout
	}
	return g.saved.Timeout
}

// SetTimeout chooses how long a session lasts unused, one of Timeouts. It applies to the open
// sessions too.
func (g *Gate) SetTimeout(name string) error {
	if _, ok := Timeouts[name]; !ok {
		return ErrTimeout
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.saved.Timeout = name
	return g.save()
}

// alive tells that s has not timed out: in use, or used recently enough. The caller holds mu.
func (g *Gate) alive(s Session, now time.Time) bool {
	return g.held[s.ID] != nil || now.Before(s.LastSeen.Add(Timeouts[g.timeout()]))
}

// CookieExpires is when the browser should drop the cookie of a session used at now: never with
// TimeoutAccess, so it goes when the browser closes.
func (g *Gate) CookieExpires(now time.Time) time.Time {
	if g.Timeout() == TimeoutAccess {
		return time.Time{}
	}
	return now.Add(cookieLife)
}

// Check returns the session token opens and notes it in use, from ip. renewed tells that the
// cookie should be given again, so that the browser keeps it.
func (g *Gate) Check(token, ip string) (s Session, renewed, ok bool) {
	if token == "" {
		return Session{}, false, false
	}
	hash := fingerprint(token)
	g.mu.Lock()
	defer g.mu.Unlock()
	now := g.now()
	i := slices.IndexFunc(g.saved.Sessions, func(s Session) bool { return s.Token == hash })
	if i < 0 || !g.alive(g.saved.Sessions[i], now) {
		return Session{}, false, false
	}
	g.saved.Sessions[i].IP = ip
	renewed = g.touch(i, now)
	return g.saved.Sessions[i], renewed, true
}

// Hold keeps the session with id in use until release is called, for a request that lasts, as
// an open page's event stream does. The returned context, from parent, is canceled when the
// session ends, so the request stops with it.
func (g *Gate) Hold(parent context.Context, id string) (ctx context.Context, release func()) {
	g.mu.Lock()
	defer g.mu.Unlock()
	h := g.held[id]
	if h == nil {
		h = &holding{}
		h.ctx, h.cancel = context.WithCancel(context.Background())
		g.held[id] = h
	}
	h.n++
	ctx, stop := context.WithCancel(parent)
	unhook := context.AfterFunc(h.ctx, stop)
	return ctx, func() {
		unhook()
		stop()
		g.mu.Lock()
		defer g.mu.Unlock()
		if h.n--; h.n == 0 && g.held[id] == h {
			h.cancel()
			delete(g.held, id)
		}
		if i := slices.IndexFunc(g.saved.Sessions, func(s Session) bool { return s.ID == id }); i >= 0 {
			g.touch(i, g.now())
		}
	}
}

// touch notes session i used at now, writing the file down when it is stale enough that a
// restart would end sessions early. It tells whether it wrote. The caller holds mu.
func (g *Gate) touch(i int, now time.Time) bool {
	g.saved.Sessions[i].LastSeen = now.Truncate(time.Second)
	every := min(time.Hour, max(time.Minute, Timeouts[g.timeout()]/12))
	if now.Sub(g.written) < every {
		return false
	}
	return g.save() == nil
}

// Sessions lists the sessions still open, the most recently used first; one in use was last
// seen now.
func (g *Gate) Sessions() []Session {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := g.now()
	var list []Session
	for _, s := range g.saved.Sessions {
		if !g.alive(s, now) {
			continue
		}
		if g.held[s.ID] != nil {
			s.LastSeen = now.Truncate(time.Second)
		}
		list = append(list, s)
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
	g.saved.Sessions = slices.DeleteFunc(g.saved.Sessions, func(s Session) bool { return !g.alive(s, now) })
	for id, h := range g.held {
		if !slices.ContainsFunc(g.saved.Sessions, func(s Session) bool { return s.ID == id }) {
			h.cancel()
			delete(g.held, id)
		}
	}
	g.written = now
	if g.file == "" {
		return nil
	}
	b, err := json.MarshalIndent(g.saved, "", "  ")
	if err != nil {
		return err
	}
	return writeFile(g.file, b)
}

// writeFile writes through a temporary file, so a crash never leaves half a file, readable by
// the app only.
func writeFile(name string, b []byte) error {
	tmp := name + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, name)
}

// codeLetters leaves out what reads alike: 0 and O, 1 and I.
const codeLetters = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

// newCode returns 12 letters, about 60 bits: one guess a second never gets there.
func newCode() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b) // never fails
	for i := range b {
		b[i] = codeLetters[int(b[i])%len(codeLetters)]
	}
	return string(b)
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
