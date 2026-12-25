package systemd

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/godbus/dbus/v5"
)

// The cases that need no answer from systemd: the ones that read a unit run in the system tests.
func TestToChange(t *testing.T) {
	path := dbus.ObjectPath("/org/freedesktop/systemd1/unit/docker_2dcaddy_2eservice")
	known := map[string]bool{"docker-caddy.service": true}
	cases := []struct {
		label  string
		signal dbus.Signal
		want   Change
		ok     bool
	}{
		{"known service let go of", dbus.Signal{Name: managerIface + ".UnitRemoved", Body: []any{"docker-caddy.service", path}},
			Change{}, false},
		{"known service loaded", dbus.Signal{Name: managerIface + ".UnitNew", Body: []any{"docker-caddy.service", path}},
			Change{}, false},
		{"other service new", dbus.Signal{Name: managerIface + ".UnitNew", Body: []any{"sshd.service", path}},
			Change{}, false},
		{"other service changed", dbus.Signal{
			Name: "org.freedesktop.DBus.Properties.PropertiesChanged",
			Path: "/org/freedesktop/systemd1/unit/sshd_2eservice",
		}, Change{}, false},
		{"reload starts", dbus.Signal{Name: managerIface + ".Reloading", Body: []any{true}}, Change{}, false},
		{"reload done", dbus.Signal{Name: managerIface + ".Reloading", Body: []any{false}}, Change{Reset: true}, true},
		{"other unit changed", dbus.Signal{
			Name: "org.freedesktop.DBus.Properties.PropertiesChanged",
			Path: "/org/freedesktop/systemd1/unit/tmp_2emount",
		}, Change{}, false},
		{"job signal", dbus.Signal{Name: managerIface + ".JobNew"}, Change{}, false},
	}
	for _, c := range cases {
		got, ok := toChange(context.Background(), nil, &c.signal, known)
		if !reflect.DeepEqual(got, c.want) || ok != c.ok {
			t.Errorf("%s: got %+v %v, want %+v %v", c.label, got, ok, c.want, c.ok)
		}
	}
}

func TestActError(t *testing.T) {
	for _, c := range []struct {
		dbus string
		want error
	}{
		{"org.freedesktop.DBus.Error.AccessDenied", ErrDenied},
		{"org.freedesktop.DBus.Error.InteractiveAuthorizationRequired", ErrDenied},
		{"org.freedesktop.systemd1.NoSuchUnit", ErrNoUnit},
	} {
		if err := actError(dbus.Error{Name: c.dbus}, "x.service", Stop); !errors.Is(err, c.want) {
			t.Errorf("%s: got %v", c.dbus, err)
		}
	}
	if err := actError(dbus.Error{Name: "org.freedesktop.systemd1.UnitMasked"}, "x.service", Start); err == nil ||
		errors.Is(err, ErrDenied) || errors.Is(err, ErrNoUnit) {
		t.Errorf("other: got %v", err)
	}
	if actError(nil, "x.service", Start) != nil {
		t.Error("nil: not nil")
	}
}

func TestActOnlyOnKnownServices(t *testing.T) {
	b := &Bus{known: map[string]bool{"docker-caddy.service": true}}
	for _, name := range []string{"sshd.service", "systemd-poweroff.service"} {
		if err := b.Act(t.Context(), name, Start); !errors.Is(err, ErrNoUnit) {
			t.Errorf("%s: got %v", name, err)
		}
	}
}
