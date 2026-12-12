package systemd

import (
	"context"
	"testing"

	"github.com/godbus/dbus/v5"
)

// The cases that need no answer from systemd: the ones that read a unit run in the system tests.
func TestToChange(t *testing.T) {
	path := dbus.ObjectPath("/org/freedesktop/systemd1/unit/sshd_2eservice")
	cases := []struct {
		label  string
		signal dbus.Signal
		want   Change
		ok     bool
	}{
		{"service removed", dbus.Signal{Name: managerIface + ".UnitRemoved", Body: []any{"sshd.service", path}},
			Change{Unit: Unit{Name: "sshd.service"}, Removed: true}, true},
		{"other unit removed", dbus.Signal{Name: managerIface + ".UnitRemoved", Body: []any{"tmp.mount", path}},
			Change{}, false},
		{"reload starts", dbus.Signal{Name: managerIface + ".Reloading", Body: []any{true}}, Change{}, false},
		{"reload done", dbus.Signal{Name: managerIface + ".Reloading", Body: []any{false}}, Change{Reset: true}, true},
		{"other unit changed", dbus.Signal{
			Name: "org.freedesktop.DBus.Properties.PropertiesChanged",
			Path: "/org/freedesktop/systemd1/unit/tmp_2emount",
		}, Change{}, false},
		{"job signal", dbus.Signal{Name: managerIface + ".JobNew"}, Change{}, false},
	}
	for _, c := range cases {
		got, ok := toChange(context.Background(), nil, &c.signal)
		if got != c.want || ok != c.ok {
			t.Errorf("%s: got %+v %v, want %+v %v", c.label, got, ok, c.want, c.ok)
		}
	}
}
