package server

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/zabriskije/sysdeck/internal/auth"
	"github.com/zabriskije/sysdeck/internal/meta"
)

// Cookies are shared by every port of a host: the name keeps ours apart from other apps' there.
var cookieName = strings.ToLower(meta.Name) + "_session"

// open is what answers without a sign-in: the front end needs it to show the login page.
var open = map[string]bool{
	"/api/health":  true,
	"/api/session": true,
	"/api/login":   true,
	"/api/logout":  true,
}

type sessionKey struct{}

// current is the session the request came with, as guard found it.
func current(r *http.Request) (auth.Session, bool) {
	s, ok := r.Context().Value(sessionKey{}).(auth.Session)
	return s, ok
}

// guard finds the request's session and lets an /api/ request through only with one; gate nil
// asks for none.
func guard(gate *auth.Gate, next http.Handler) http.Handler {
	if gate == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie(cookieName); err == nil {
			if s, renewed, ok := gate.Check(c.Value); ok {
				if renewed {
					setCookie(w, r, c.Value, s.Expires())
				}
				r = r.WithContext(context.WithValue(r.Context(), sessionKey{}, s))
			}
		}
		if _, ok := current(r); !ok && strings.HasPrefix(r.URL.Path, "/api/") && !open[r.URL.Path] {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "sign in first"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func session(gate *auth.Gate) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, in := current(r)
		writeJSON(w, http.StatusOK, map[string]bool{"login": gate != nil, "signedIn": gate == nil || in})
	}
}

var errNoLogin = map[string]string{"error": "no login on this machine"}

func login(gate *auth.Gate) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if gate == nil {
			writeJSON(w, http.StatusNotFound, errNoLogin)
			return
		}
		var body struct {
			Password string `json:"password"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "send the password as JSON"})
			return
		}
		token, s, err := gate.SignIn(body.Password, r.UserAgent())
		if errors.Is(err, auth.ErrWrongPassword) {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "wrong password"})
			return
		}
		if err != nil {
			slog.Error("sign-in not saved", "error", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "the sign-in could not be saved"})
			return
		}
		setCookie(w, r, token, s.Expires())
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

// sessionView is a session as the API shows it: without its token's hash.
type sessionView struct {
	ID       string    `json:"id"`
	Browser  string    `json:"browser"`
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
			list = append(list, sessionView{s.ID, s.Browser, s.Created, s.LastSeen, s.ID == me.ID})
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
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "the sign-out could not be saved"})
		case !found:
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "no such session"})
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
