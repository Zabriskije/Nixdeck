package systemd

import (
	"testing"

	"github.com/godbus/dbus/v5"
)

func TestUnitName(t *testing.T) {
	cases := []struct {
		path string
		name string
		ok   bool
	}{
		{"/org/freedesktop/systemd1/unit/docker_2dcaddy_2eservice", "docker-caddy.service", true},
		{"/org/freedesktop/systemd1/unit/sshd_2eservice", "sshd.service", true},
		{"/org/freedesktop/systemd1/unit/getty_40tty1_2eservice", "getty@tty1.service", true},
		{"/org/freedesktop/systemd1/unit/broken_2", "", false},
		{"/org/freedesktop/systemd1/unit/bad_zzname", "", false},
		{"/org/freedesktop/systemd1/unit/", "", false},
		{"/org/freedesktop/systemd1/job/42", "", false},
	}
	for _, c := range cases {
		name, ok := unitName(dbus.ObjectPath(c.path))
		if name != c.name || ok != c.ok {
			t.Errorf("%s: got %q %v, want %q %v", c.path, name, ok, c.name, c.ok)
		}
	}
}
