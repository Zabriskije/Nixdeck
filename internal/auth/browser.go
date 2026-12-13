package auth

import "strings"

// Browser names the browser and system a User-Agent header describes, as "Firefox on Linux".
func Browser(userAgent string) string {
	name := "A browser"
	// Order matters: Edge's and Opera's headers also say Chrome, Chrome's also says Safari.
	for _, b := range []struct{ token, name string }{
		{"Edg/", "Edge"},
		{"OPR/", "Opera"},
		{"Firefox/", "Firefox"},
		{"FxiOS/", "Firefox"},
		{"CriOS/", "Chrome"},
		{"Chrome/", "Chrome"},
		{"Safari/", "Safari"},
		{"curl/", "curl"},
	} {
		if strings.Contains(userAgent, b.token) {
			name = b.name
			break
		}
	}
	for _, s := range []struct{ token, name string }{
		{"iPhone", "iOS"},
		{"iPad", "iPadOS"},
		{"Android", "Android"},
		{"Mac OS X", "macOS"},
		{"Windows", "Windows"},
		{"CrOS", "ChromeOS"},
		{"Linux", "Linux"},
	} {
		if strings.Contains(userAgent, s.token) {
			return name + " on " + s.name
		}
	}
	return name
}
