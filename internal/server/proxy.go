package server

import (
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// Proxies are the addresses of the proxies in front of the app: only from them is the
// X-Forwarded-For header believed, since anyone else could write it.
type Proxies []netip.Prefix

// ParseProxies reads a comma separated list of addresses (127.0.0.1) and networks
// (172.17.0.0/16).
func ParseProxies(list string) (Proxies, error) {
	var p Proxies
	for _, s := range strings.Split(list, ",") {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if prefix, err := netip.ParsePrefix(s); err == nil {
			p = append(p, prefix.Masked())
			continue
		}
		addr, err := netip.ParseAddr(s)
		if err != nil {
			return nil, fmt.Errorf("trusted proxy %q: not an address or a network", s)
		}
		p = append(p, netip.PrefixFrom(addr, addr.BitLen()))
	}
	return p, nil
}

func (p Proxies) trusted(addr netip.Addr) bool {
	addr = addr.Unmap()
	for _, prefix := range p {
		if prefix.Contains(addr) {
			return true
		}
	}
	return false
}

// connection is the address r came from, as written when it is not one.
func connection(r *http.Request) (netip.Addr, string) {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	addr, _ := netip.ParseAddr(host)
	return addr, host
}

// fromProxy says whether r came straight from a trusted proxy, whatever its headers say.
func (p Proxies) fromProxy(r *http.Request) bool {
	addr, _ := connection(r)
	return addr.IsValid() && p.trusted(addr)
}

// ClientIP is the address of whoever made r: the connection's, or, when that is a trusted
// proxy, the nearest one X-Forwarded-For names that is not.
func (p Proxies) ClientIP(r *http.Request) string {
	addr, host := connection(r)
	if !addr.IsValid() {
		return host
	}
	// Each proxy appends who it heard from: read from the end, past the trusted ones.
	hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for i := len(hops) - 1; i >= 0 && p.trusted(addr); i-- {
		next, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
		if err != nil {
			break
		}
		addr = next
	}
	return addr.Unmap().String()
}
