package server

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/zabriskije/nixdeck/internal/auth"
	"github.com/zabriskije/nixdeck/internal/systemd"
)

// newGate asks for the password hunter22.
func newGate(t *testing.T) *auth.Gate {
	t.Helper()
	p, err := auth.ParsePassword(auth.Hash("hunter22"))
	if err != nil {
		t.Fatal(err)
	}
	gate, err := auth.NewGate(p, "")
	if err != nil {
		t.Fatal(err)
	}
	gate.FailDelay = 0
	return gate
}

func gated(t *testing.T) http.Handler {
	t.Helper()
	return New(builtUI, &fakeUnits{}, nil, nil, newGate(t), nil, nil, Nix{}, nil, nil, nil)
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
	if rec := request(h, http.MethodGet, "/api/session", ""); !strings.Contains(rec.Body.String(), `{"auth":"declared","setup":false,"signedIn":false}`) {
		t.Errorf("session: %s", rec.Body.String())
	}

	if rec := request(h, http.MethodPost, "/api/login", `{"password":"nope"}`); rec.Code != http.StatusUnauthorized || len(rec.Result().Cookies()) > 0 {
		t.Fatalf("wrong password: %d %v", rec.Code, rec.Result().Cookies())
	}
	if rec := request(h, http.MethodPost, "/api/login", `hunter2`); rec.Code != http.StatusBadRequest {
		t.Fatalf("not JSON: %d", rec.Code)
	}

	rec := request(h, http.MethodPost, "/api/login", `{"password":"hunter22"}`)
	cookies := rec.Result().Cookies()
	if rec.Code != http.StatusNoContent || len(cookies) != 1 {
		t.Fatalf("right password: %d %v", rec.Code, cookies)
	}
	c := cookies[0]
	if c.Name != "nixdeck_session" || !c.HttpOnly || c.SameSite != http.SameSiteLaxMode || c.Secure {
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
	req := httptest.NewRequest(http.MethodPost, "/api/login", strings.NewReader(`{"password":"hunter22"}`))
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
		if s.IP != "192.0.2.1" {
			t.Errorf("ip: %+v", s)
		}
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

func TestTimeout(t *testing.T) {
	gate, st := newGate(t), openSettings(t, "")
	gate.TimeoutOf = st.SessionTimeout
	h := New(builtUI, &fakeUnits{}, nil, nil, gate, nil, nil, Nix{}, nil, nil, st)
	c := signIn(t, h, "")

	if rec := request(h, http.MethodGet, "/api/sessions/timeout", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("without a sign-in: %d", rec.Code)
	}
	if rec := request(h, http.MethodGet, "/api/sessions/timeout", "", c); rec.Body.String() != `{"timeout":"30d"}`+"\n" {
		t.Errorf("default: %s", rec.Body.String())
	}
	if rec := request(h, http.MethodPut, "/api/sessions/timeout", `{"timeout":"2h"}`, c); rec.Code != http.StatusBadRequest {
		t.Errorf("unknown: %d", rec.Code)
	}
	if rec := request(h, http.MethodPut, "/api/sessions/timeout", `{"timeout":"access"}`, c); rec.Code != http.StatusNoContent {
		t.Fatalf("set: %d %s", rec.Code, rec.Body.String())
	}
	if rec := request(h, http.MethodGet, "/api/sessions/timeout", "", c); rec.Body.String() != `{"timeout":"access"}`+"\n" {
		t.Errorf("after set: %s", rec.Body.String())
	}
	// Signed in now, the cookie goes when the browser closes.
	if c := signIn(t, h, ""); !c.Expires.IsZero() || c.MaxAge != 0 {
		t.Errorf("cookie outlives the browser: %+v", c)
	}
}

func TestCookieIsSecureBehindHTTPS(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/login", strings.NewReader(`{"password":"hunter22"}`))
	req.Header.Set("X-Forwarded-Proto", "https")
	rec := httptest.NewRecorder()
	gated(t).ServeHTTP(rec, req)
	if c := rec.Result().Cookies(); len(c) != 1 || !c[0].Secure {
		t.Fatalf("cookie %v", c)
	}
}

func TestNoLogin(t *testing.T) {
	h := New(builtUI, &fakeUnits{}, nil, nil, nil, nil, nil, Nix{}, nil, nil, nil)
	if rec := request(h, http.MethodGet, "/api/session", ""); !strings.Contains(rec.Body.String(), `{"auth":"none","setup":false,"signedIn":true}`) {
		t.Errorf("session: %s", rec.Body.String())
	}
	if rec := request(h, http.MethodGet, "/api/units", ""); rec.Code != http.StatusOK {
		t.Errorf("units: %d", rec.Code)
	}
	if rec := request(h, http.MethodPost, "/api/login", `{"password":"x"}`); rec.Code != http.StatusNotFound {
		t.Errorf("login: %d", rec.Code)
	}
}

func TestChooseThePasswordInTheBrowser(t *testing.T) {
	gate, err := auth.NewGate(nil, "")
	if err != nil {
		t.Fatal(err)
	}
	gate.FailDelay = 0
	h := New(builtUI, &fakeUnits{}, nil, nil, gate, nil, nil, Nix{}, nil, nil, nil)

	if rec := request(h, http.MethodGet, "/api/session", ""); !strings.Contains(rec.Body.String(), `{"auth":"browser","setup":true,"signedIn":false}`) {
		t.Errorf("session: %s", rec.Body.String())
	}
	if rec := request(h, http.MethodGet, "/api/units", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("units before a password: %d", rec.Code)
	}
	if rec := request(h, http.MethodPost, "/api/login", `{"password":"hunter22"}`); rec.Code != http.StatusConflict {
		t.Errorf("sign-in before a password: %d", rec.Code)
	}
	if rec := request(h, http.MethodPost, "/api/setup", `{"code":"AAAA-AAAA-AAAA","password":"hunter22"}`); rec.Code != http.StatusUnauthorized {
		t.Errorf("wrong code: %d", rec.Code)
	}
	body := `{"code":"` + gate.Code() + `","password":"hunter22"}`
	rec := request(h, http.MethodPost, "/api/setup", body)
	if rec.Code != http.StatusNoContent || len(rec.Result().Cookies()) != 1 {
		t.Fatalf("setup: %d %s", rec.Code, rec.Body.String())
	}
	me := rec.Result().Cookies()[0]
	if rec := request(h, http.MethodGet, "/api/units", "", me); rec.Code != http.StatusOK {
		t.Errorf("units after setup: %d", rec.Code)
	}
	if rec := request(h, http.MethodPost, "/api/setup", body); rec.Code != http.StatusConflict {
		t.Errorf("setup twice: %d", rec.Code)
	}

	other := signIn(t, h, "Mozilla/5.0 (Windows NT 10.0) Firefox/140.0")
	if rec := request(h, http.MethodPost, "/api/password", `{"current":"nope","password":"swordfish"}`, me); rec.Code != http.StatusForbidden {
		t.Errorf("wrong current password: %d", rec.Code)
	}
	if rec := request(h, http.MethodPost, "/api/password", `{"current":"hunter22","password":"swordfish"}`); rec.Code != http.StatusUnauthorized {
		t.Errorf("change without a sign-in: %d", rec.Code)
	}
	if rec := request(h, http.MethodPost, "/api/password", `{"current":"hunter22","password":"swordfish"}`, me); rec.Code != http.StatusNoContent {
		t.Fatalf("change: %d %s", rec.Code, rec.Body.String())
	}
	if rec := request(h, http.MethodGet, "/api/units", "", me); rec.Code != http.StatusOK {
		t.Errorf("this browser after the change: %d", rec.Code)
	}
	if rec := request(h, http.MethodGet, "/api/units", "", other); rec.Code != http.StatusUnauthorized {
		t.Errorf("another browser after the change: %d", rec.Code)
	}
}

func TestDeclaredPasswordStays(t *testing.T) {
	h := gated(t)
	me := signIn(t, h, "")
	if rec := request(h, http.MethodPost, "/api/password", `{"current":"hunter22","password":"swordfish"}`, me); rec.Code != http.StatusConflict {
		t.Errorf("change: %d", rec.Code)
	}
	if rec := request(h, http.MethodPost, "/api/setup", `{"code":"x","password":"swordfish"}`); rec.Code != http.StatusConflict {
		t.Errorf("setup: %d", rec.Code)
	}
}

func TestEventsSayAnotherSignIn(t *testing.T) {
	units := &fakeUnits{units: []systemd.Unit{sshd}, watch: make(chan systemd.Change)}
	h := New(builtUI, units, nil, nil, newGate(t), nil, nil, Nix{}, nil, nil, nil)
	work := signIn(t, h, "Mozilla/5.0 (Windows NT 10.0) Firefox/140.0")
	srv := httptest.NewServer(h)
	defer srv.Close()

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/api/events", nil)
	req.AddCookie(work)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	stream := bufio.NewReader(res.Body)
	if event, _ := readEvent(t, stream); event != "snapshot" {
		t.Fatalf("got %s, want snapshot", event)
	}
	signIn(t, h, "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) Version/18.0 Safari/605.1.15")
	event, data := readEvent(t, stream)
	if event != "signIn" || !strings.Contains(data, `"browser":"Safari on macOS"`) || strings.Contains(data, "token") {
		t.Fatalf("got %s %s, want the other sign-in", event, data)
	}
}

func TestProxySignsIn(t *testing.T) {
	proxies, err := ParseProxies("127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	proxy := &ProxyAuth{Header: "Remote-User", Users: []string{"jago"}, Logout: "https://auth.example/logout"}
	h := New(builtUI, &fakeUnits{}, nil, nil, nil, proxies, proxy, Nix{}, nil, nil, nil)
	ask := func(path, remote, user string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.RemoteAddr = remote
		if user != "" {
			req.Header.Set("Remote-User", user)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	for _, c := range []struct {
		remote, user string
		want         int
	}{
		{"127.0.0.1:5000", "jago", http.StatusOK},
		{"127.0.0.1:5000", "", http.StatusUnauthorized},
		// Not one of the users let in.
		{"127.0.0.1:5000", "eve", http.StatusUnauthorized},
		// Not from the proxy: anyone could write the header.
		{"203.0.113.9:5000", "jago", http.StatusUnauthorized},
	} {
		if rec := ask("/api/units", c.remote, c.user); rec.Code != c.want {
			t.Errorf("%s as %q: %d, want %d", c.remote, c.user, rec.Code, c.want)
		}
	}

	if body := ask("/api/session", "127.0.0.1:5000", "jago").Body.String(); !strings.Contains(body, `{"auth":"proxy","setup":false,"signedIn":true,"user":"jago","logout":"https://auth.example/logout"}`) {
		t.Errorf("session: %s", body)
	}
	if body := ask("/api/session", "203.0.113.9:5000", "jago").Body.String(); !strings.Contains(body, `"signedIn":false`) {
		t.Errorf("session past the proxy: %s", body)
	}
	if rec := ask("/api/sessions", "127.0.0.1:5000", "jago"); rec.Code != http.StatusNotFound {
		t.Errorf("the app's own sessions: %d", rec.Code)
	}
	if rec := ask("/", "127.0.0.1:5000", "jago"); !strings.Contains(rec.Body.String(), `"user":"jago"`) {
		t.Error("the page does not carry the proxy's user")
	}
}
