package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/zabriskije/sysdeck/internal/auth"
)

func gated(t *testing.T) http.Handler {
	t.Helper()
	p, err := auth.ParsePassword(auth.Hash("hunter2"))
	if err != nil {
		t.Fatal(err)
	}
	gate, err := auth.NewGate(p, "")
	if err != nil {
		t.Fatal(err)
	}
	gate.FailDelay = 0
	return New(builtUI, &fakeUnits{}, nil, gate)
}

func request(h http.Handler, method, target, body string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestSignInOpensTheAPI(t *testing.T) {
	h := gated(t)

	for _, path := range []string{"/api/units", "/api/system", "/api/events", "/api/nope"} {
		if rec := request(h, http.MethodGet, path, ""); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s without a sign-in: %d", path, rec.Code)
		}
	}
	if rec := request(h, http.MethodPost, "/api/units/x.service/stop", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("an action without a sign-in: %d", rec.Code)
	}
	for _, path := range []string{"/api/health", "/", "/favicon.svg"} {
		if rec := request(h, http.MethodGet, path, ""); rec.Code != http.StatusOK {
			t.Errorf("%s should need no sign-in: %d", path, rec.Code)
		}
	}
	if rec := request(h, http.MethodGet, "/api/session", ""); !strings.Contains(rec.Body.String(), `{"login":true,"signedIn":false}`) {
		t.Errorf("session: %s", rec.Body.String())
	}

	if rec := request(h, http.MethodPost, "/api/login", `{"password":"nope"}`); rec.Code != http.StatusUnauthorized || len(rec.Result().Cookies()) > 0 {
		t.Fatalf("wrong password: %d %v", rec.Code, rec.Result().Cookies())
	}
	if rec := request(h, http.MethodPost, "/api/login", `hunter2`); rec.Code != http.StatusBadRequest {
		t.Fatalf("not JSON: %d", rec.Code)
	}

	rec := request(h, http.MethodPost, "/api/login", `{"password":"hunter2"}`)
	cookies := rec.Result().Cookies()
	if rec.Code != http.StatusNoContent || len(cookies) != 1 {
		t.Fatalf("right password: %d %v", rec.Code, cookies)
	}
	c := cookies[0]
	if c.Name != "sysdeck_session" || !c.HttpOnly || c.SameSite != http.SameSiteLaxMode || c.Secure {
		t.Fatalf("cookie %+v", c)
	}

	if rec := request(h, http.MethodGet, "/api/units", "", c); rec.Code != http.StatusOK {
		t.Errorf("signed in: %d", rec.Code)
	}
	if rec := request(h, http.MethodGet, "/api/session", "", c); !strings.Contains(rec.Body.String(), `"signedIn":true`) {
		t.Errorf("session: %s", rec.Body.String())
	}
	forged := &http.Cookie{Name: c.Name, Value: c.Value + "x"}
	if rec := request(h, http.MethodGet, "/api/units", "", forged); rec.Code != http.StatusUnauthorized {
		t.Errorf("forged cookie: %d", rec.Code)
	}

	rec = request(h, http.MethodPost, "/api/logout", "", c)
	if out := rec.Result().Cookies(); rec.Code != http.StatusNoContent || len(out) != 1 || out[0].MaxAge >= 0 {
		t.Errorf("logout: %d %v", rec.Code, out)
	}
	if rec := request(h, http.MethodGet, "/api/units", "", c); rec.Code != http.StatusUnauthorized {
		t.Errorf("signed out, the old cookie still opens: %d", rec.Code)
	}
}

func signIn(t *testing.T, h http.Handler, userAgent string) *http.Cookie {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/login", strings.NewReader(`{"password":"hunter2"}`))
	req.Header.Set("User-Agent", userAgent)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("sign in: %d", rec.Code)
	}
	return rec.Result().Cookies()[0]
}

func TestSessions(t *testing.T) {
	h := gated(t)
	work := signIn(t, h, "Mozilla/5.0 (Windows NT 10.0) Firefox/140.0")
	home := signIn(t, h, "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) Version/18.0 Safari/605.1.15")

	rec := request(h, http.MethodGet, "/api/sessions", "", home)
	var list []sessionView
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || len(list) != 2 {
		t.Fatalf("list: %s %v", rec.Body.String(), err)
	}
	if strings.Contains(rec.Body.String(), "token") {
		t.Fatalf("the list shows the tokens' hashes: %s", rec.Body.String())
	}
	var workID string
	for _, s := range list {
		if s.Current != (s.Browser == "Safari on macOS") {
			t.Errorf("current wrong: %+v", s)
		}
		if s.Browser == "Firefox on Windows" {
			workID = s.ID
		}
	}

	// From home, sign the work computer out: home stays in, work is out.
	if rec := request(h, http.MethodDelete, "/api/sessions/"+workID, "", home); rec.Code != http.StatusNoContent || len(rec.Result().Cookies()) > 0 {
		t.Fatalf("end work: %d %v", rec.Code, rec.Result().Cookies())
	}
	if rec := request(h, http.MethodGet, "/api/units", "", work); rec.Code != http.StatusUnauthorized {
		t.Errorf("work still in: %d", rec.Code)
	}
	if rec := request(h, http.MethodGet, "/api/units", "", home); rec.Code != http.StatusOK {
		t.Errorf("home out: %d", rec.Code)
	}
	if rec := request(h, http.MethodDelete, "/api/sessions/"+workID, "", home); rec.Code != http.StatusNotFound {
		t.Errorf("ended twice: %d", rec.Code)
	}
	if rec := request(h, http.MethodDelete, "/api/sessions/x", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("without a sign-in: %d", rec.Code)
	}
}

func TestCookieIsSecureBehindHTTPS(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/login", strings.NewReader(`{"password":"hunter2"}`))
	req.Header.Set("X-Forwarded-Proto", "https")
	rec := httptest.NewRecorder()
	gated(t).ServeHTTP(rec, req)
	if c := rec.Result().Cookies(); len(c) != 1 || !c[0].Secure {
		t.Fatalf("cookie %v", c)
	}
}

func TestNoLogin(t *testing.T) {
	h := New(builtUI, &fakeUnits{}, nil, nil)
	if rec := request(h, http.MethodGet, "/api/session", ""); !strings.Contains(rec.Body.String(), `{"login":false,"signedIn":true}`) {
		t.Errorf("session: %s", rec.Body.String())
	}
	if rec := request(h, http.MethodGet, "/api/units", ""); rec.Code != http.StatusOK {
		t.Errorf("units: %d", rec.Code)
	}
	if rec := request(h, http.MethodPost, "/api/login", `{"password":"x"}`); rec.Code != http.StatusNotFound {
		t.Errorf("login: %d", rec.Code)
	}
}
