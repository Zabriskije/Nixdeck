package server

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/zabriskije/nixdeck/internal/auth"
	"github.com/zabriskije/nixdeck/internal/meta"
)

// Cookies are shared by every port of a host: the name keeps ours apart from other apps' there.
var cookieName = strings.ToLower(meta.Name) + "_session"

// open is what answers without a sign-in: the front end needs it to show the login page.
var open = map[string]bool{
	"/api/health":  true,
	"/api/session": true,
	"/api/login":   true,
	"/api/logout":  true,
	"/api/setup":   true,
}

type sessionKey struct{}

// current is the session the request came with, as guard found it.
func current(r *http.Request) (auth.Session, bool) {
	s, ok := r.Context().Value(sessionKey{}).(auth.Session)
	return s, ok
}

// ProxyAuth signs in whoever the proxy in front names, in place of a password.
type ProxyAuth struct {
	// Header names the user, as the proxy sets it after its own sign-in (Remote-User).
	Header string
	// Users are those let in; none, anyone the proxy lets through.
	Users []string
	// Logout is the proxy's page to sign out; empty, it has none.
	Logout string
}

type proxyUserKey struct{}

// proxyUser is who the proxy said made the request, as guard found it.
func proxyUser(r *http.Request) (string, bool) {
	u, ok := r.Context().Value(proxyUserKey{}).(string)
	return u, ok
}

// user is who the proxy says made r: only when r came straight from a trusted proxy, since
// anyone else could write the header.
func (a *ProxyAuth) user(r *http.Request, proxies Proxies) (string, bool) {
	u := strings.TrimSpace(r.Header.Get(a.Header))
	if u == "" || !proxies.fromProxy(r) {
		return "", false
	}
	return u, len(a.Users) == 0 || slices.Contains(a.Users, u)
}

// guard finds who made the request, by its session or through the proxy, and lets an /api/
// request through only when it finds someone; gate and proxy both nil ask for no one.
func guard(gate *auth.Gate, proxy *ProxyAuth, proxies Proxies, next http.Handler) http.Handler {
	if gate == nil && proxy == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		in := false
		if proxy != nil {
			if u, ok := proxy.user(r, proxies); ok {
				r = r.WithContext(context.WithValue(r.Context(), proxyUserKey{}, u))
				in = true
			}
		} else if c, err := r.Cookie(cookieName); err == nil {
			if s, renewed, ok := gate.Check(c.Value, proxies.ClientIP(r)); ok {
				if renewed {
					setCookie(w, r, c.Value, gate.CookieExpires(s.LastSeen))
				}
				ctx, release := gate.Hold(r.Context(), s.ID)
				defer release()
				r = r.WithContext(context.WithValue(ctx, sessionKey{}, s))
				in = true
			}
		}
		if !in && strings.HasPrefix(r.URL.Path, "/api/") && !open[r.URL.Path] {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "sign in first"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

// sessionState tells the front end what to show: how one signs in here, whether a password is
// still to be chosen, and whether this browser is signed in.
type sessionState struct {
	// none, declared (by the configuration), browser (chosen there) or proxy (the one in front).
	Auth string `json:"auth"`
	// Option is the module's option that sets a declared password.
	Option   string `json:"option,omitempty"`
	Setup    bool   `json:"setup"`
	SignedIn bool   `json:"signedIn"`
	// Through the proxy: who signed in, and where to sign out, when it says.
	User   string `json:"user,omitempty"`
	Logout string `json:"logout,omitempty"`
}

func session(gate *auth.Gate, proxy *ProxyAuth) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, stateOf(gate, proxy, r))
	}
}

func stateOf(gate *auth.Gate, proxy *ProxyAuth, r *http.Request) sessionState {
	if proxy != nil {
		u, in := proxyUser(r)
		return sessionState{Auth: "proxy", SignedIn: in, User: u, Logout: proxy.Logout}
	}
	if gate == nil {
		return sessionState{Auth: "none", SignedIn: true}
	}
	_, in := current(r)
	state := sessionState{Auth: "browser", Setup: gate.Code() != "", SignedIn: in}
	if gate.Declared() {
		state.Auth, state.Option = "declared", gate.Option
	}
	return state
}

var errNoLogin = map[string]string{"error": "no login on this machine"}

// authErrors are the answers to a password or code that did not do.
var authErrors = []struct {
	err    error
	status int
}{
	{auth.ErrWrongPassword, http.StatusUnauthorized},
	{auth.ErrWrongCode, http.StatusUnauthorized},
	{auth.ErrNoPassword, http.StatusConflict},
	{auth.ErrPasswordChosen, http.StatusConflict},
	{auth.ErrDeclared, http.StatusConflict},
	{auth.ErrShortPassword, http.StatusBadRequest},
	{auth.ErrTimeout, http.StatusBadRequest},
}

// writeAuthError answers err; what names the change that, when err is none of authErrors, could
// not be saved.
func writeAuthError(w http.ResponseWriter, err error, what string) {
	for _, e := range authErrors {
		if errors.Is(err, e.err) {
			writeJSON(w, e.status, map[string]string{"error": e.err.Error()})
			return
		}
	}
	slog.Error(what+" not saved", "error", err)
	writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Check `journalctl -u nixdeck`"})
}

// readJSON decodes a small JSON body into v, answering 400 when it cannot.
func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	return readJSONUpTo(w, r, v, 4096)
}

// readJSONUpTo decodes a JSON body of at most limit bytes into v, answering 400 when it cannot.
func readJSONUpTo(w http.ResponseWriter, r *http.Request, v any, limit int64) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit)).Decode(v); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "send the fields as JSON"})
		return false
	}
	return true
}

func login(gate *auth.Gate, proxies Proxies) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if gate == nil {
			writeJSON(w, http.StatusNotFound, errNoLogin)
			return
		}
		var body struct {
			Password string `json:"password"`
		}
		if !readJSON(w, r, &body) {
			return
		}
		token, s, err := gate.SignIn(body.Password, r.UserAgent(), proxies.ClientIP(r))
		if err != nil {
			writeAuthError(w, err, "sign-in")
			return
		}
		setCookie(w, r, token, gate.CookieExpires(s.LastSeen))
		w.WriteHeader(http.StatusNoContent)
	}
}

// setup chooses the first password, with the one-time code from the log, and signs in.
func setup(gate *auth.Gate, proxies Proxies) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if gate == nil {
			writeJSON(w, http.StatusNotFound, errNoLogin)
			return
		}
		var body struct {
			Code     string `json:"code"`
			Password string `json:"password"`
		}
		if !readJSON(w, r, &body) {
			return
		}
		token, s, err := gate.Choose(body.Code, body.Password, r.UserAgent(), proxies.ClientIP(r))
		if err != nil {
			writeAuthError(w, err, "password")
			return
		}
		setCookie(w, r, token, gate.CookieExpires(s.LastSeen))
		w.WriteHeader(http.StatusNoContent)
	}
}

// changePassword replaces a password chosen in the browser; the other browsers are signed out.
func changePassword(gate *auth.Gate) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if gate == nil {
			writeJSON(w, http.StatusNotFound, errNoLogin)
			return
		}
		var body struct {
			Current  string `json:"current"`
			Password string `json:"password"`
		}
		if !readJSON(w, r, &body) {
			return
		}
		me, _ := current(r)
		err := gate.Change(me.ID, body.Current, body.Password)
		// Not 401: that means signed out, and this browser is still signed in.
		if errors.Is(err, auth.ErrWrongPassword) {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": err.Error()})
			return
		}
		if err != nil {
			writeAuthError(w, err, "password")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func logout(gate *auth.Gate) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s, ok := current(r); ok {
			if _, err := gate.SignOut(s.ID); err != nil {
				slog.Error("sign-out not saved", "error", err)
			}
		}
		setCookie(w, r, "", time.Time{})
		w.WriteHeader(http.StatusNoContent)
	}
}

type timeoutBody struct {
	Timeout string `json:"timeout"`
}

func getTimeout(gate *auth.Gate) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if gate == nil {
			writeJSON(w, http.StatusNotFound, errNoLogin)
			return
		}
		writeJSON(w, http.StatusOK, timeoutBody{gate.Timeout()})
	}
}

func setTimeout(gate *auth.Gate, st Settings) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if gate == nil || st == nil {
			writeJSON(w, http.StatusNotFound, errNoLogin)
			return
		}
		var body timeoutBody
		if !readJSON(w, r, &body) {
			return
		}
		if err := st.SetSessionTimeout(body.Timeout); errors.Is(err, auth.ErrTimeout) {
			writeAuthError(w, err, "timeout")
			return
		} else if err != nil {
			notKept(w, "the sessions' timeout", err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// sessionView is a session as the API shows it: without its token's hash.
type sessionView struct {
	ID       string    `json:"id"`
	Browser  string    `json:"browser"`
	IP       string    `json:"ip"`
	Created  time.Time `json:"created"`
	LastSeen time.Time `json:"lastSeen"`
	Current  bool      `json:"current"`
}

func listSessions(gate *auth.Gate) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if gate == nil {
			writeJSON(w, http.StatusNotFound, errNoLogin)
			return
		}
		me, _ := current(r)
		list := []sessionView{}
		for _, s := range gate.Sessions() {
			list = append(list, sessionView{s.ID, s.Browser, s.IP, s.Created, s.LastSeen, s.ID == me.ID})
		}
		writeJSON(w, http.StatusOK, list)
	}
}

func endSession(gate *auth.Gate) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if gate == nil {
			writeJSON(w, http.StatusNotFound, errNoLogin)
			return
		}
		id := r.PathValue("id")
		found, err := gate.SignOut(id)
		switch {
		case err != nil:
			slog.Error("sign-out not saved", "error", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Check `journalctl -u nixdeck`"})
		case !found:
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "it is already signed out"})
		default:
			if me, _ := current(r); me.ID == id {
				setCookie(w, r, "", time.Time{})
			}
			w.WriteHeader(http.StatusNoContent)
		}
	}
}

// setCookie gives the browser its session cookie; no token takes it away.
func setCookie(w http.ResponseWriter, r *http.Request, token string, expires time.Time) {
	c := &http.Cookie{
		Name:     cookieName,
		Value:    token,
		Path:     "/",
		Expires:  expires,
		HttpOnly: true,
		// Over HTTPS, directly or through a proxy in front. Trusting the proxy's header costs
		// nothing: a wrong one only keeps the cookie from being stored.
		Secure:   r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https",
		SameSite: http.SameSiteLaxMode,
	}
	if token == "" {
		c.Expires, c.MaxAge = time.Time{}, -1
	}
	http.SetCookie(w, c)
}
