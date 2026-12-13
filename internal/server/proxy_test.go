package server

import (
	"net/http/httptest"
	"testing"
)

func TestClientIP(t *testing.T) {
	proxies, err := ParseProxies("127.0.0.1, 172.17.0.0/16")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseProxies("caddy"); err == nil {
		t.Fatal("a name taken for an address")
	}
	for _, c := range []struct{ remote, forwarded, want string }{
		{"203.0.113.9:5000", "", "203.0.113.9"},
		// Not from a proxy: the header is not believed.
		{"203.0.113.9:5000", "10.0.0.1", "203.0.113.9"},
		{"172.17.0.2:5000", "", "172.17.0.2"},
		{"172.17.0.2:5000", "192.168.1.20", "192.168.1.20"},
		// What the visitor wrote before the proxy added the truth.
		{"172.17.0.2:5000", "6.6.6.6, 192.168.1.20", "192.168.1.20"},
		// Two proxies in a row.
		{"127.0.0.1:5000", "198.51.100.7, 172.17.0.2", "198.51.100.7"},
		{"172.17.0.2:5000", "nonsense", "172.17.0.2"},
		{"[::ffff:172.17.0.2]:5000", "192.168.1.20", "192.168.1.20"},
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = c.remote
		if c.forwarded != "" {
			r.Header.Set("X-Forwarded-For", c.forwarded)
		}
		if got := proxies.ClientIP(r); got != c.want {
			t.Errorf("%s with %q: got %s, want %s", c.remote, c.forwarded, got, c.want)
		}
	}
}
