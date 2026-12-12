package systemd

import (
	"strconv"
	"strings"

	"github.com/godbus/dbus/v5"
)

// unitName reads the unit's name back from its object path. systemd writes every byte that is not
// a letter or a digit as _ and two hex digits: docker-caddy.service is docker_2dcaddy_2eservice.
func unitName(path dbus.ObjectPath) (string, bool) {
	escaped, ok := strings.CutPrefix(string(path), string(unitPaths)+"/")
	if !ok || escaped == "" || strings.Contains(escaped, "/") {
		return "", false
	}
	var name strings.Builder
	for i := 0; i < len(escaped); i++ {
		if escaped[i] != '_' {
			name.WriteByte(escaped[i])
			continue
		}
		if i+2 >= len(escaped) {
			return "", false
		}
		b, err := strconv.ParseUint(escaped[i+1:i+3], 16, 8)
		if err != nil {
			return "", false
		}
		name.WriteByte(byte(b))
		i += 2
	}
	return name.String(), true
}
