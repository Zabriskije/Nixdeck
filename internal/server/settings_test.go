package server

import (
	"net/http"
	"strings"
	"testing"

	"github.com/zabriskije/nixdeck/internal/systemd"
)

func TestContainersShown(t *testing.T) {
	st := openSettings(t, "", sshd.Name)
	h := New(builtUI, &fakeUnits{units: []systemd.Unit{sshd}}, nil, nil, nil, nil, nil, Nix{}, nil, nil, st)
	link := "/api/units/" + sshd.Name + "/link"
	for _, c := range []struct {
		method, path, body string
		code               int
		want               string
	}{
		{http.MethodPut, "/api/containers", `{"showPorts":false,"newTab":false}`, http.StatusOK, `{"showPorts":false,"newTab":false,"links":{}}`},
		{http.MethodPut, link, `{"url":"example.com","text":"Go"}`, http.StatusOK, `"links":{"` + sshd.Name + `":{"url":"https://example.com","text":"Go"}}`},
		{http.MethodPut, link, `{"url":"javascript://x"}`, http.StatusBadRequest, `"field":"url"`},
		{http.MethodPut, "/api/units/nope.service/link", `{"url":"example.com"}`, http.StatusNotFound, "no longer exists"},
		{http.MethodDelete, link, "", http.StatusOK, `"links":{}`},
	} {
		rec := send(t, h, c.method, c.path, c.body)
		if rec.Code != c.code || !strings.Contains(rec.Body.String(), c.want) {
			t.Errorf("%s %s %s: %d %s", c.method, c.path, c.body, rec.Code, rec.Body.String())
		}
	}
}
