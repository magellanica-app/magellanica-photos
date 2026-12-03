package api

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// clientAddress is who a request counts against in the sign-in limit: the address in the header
// of a trusted proxy, where one is set, and otherwise the other end of the connection, which behind
// a proxy is the proxy. An IPv6 address counts by its /64, which one machine usually has whole.
// fromProxy tells that the header gave the address, so that it stands for one visitor. The address
// is kept in memory only: it is not logged or stored.
func (s *server) clientAddress(r *http.Request) (key string, fromProxy bool) {
	if s.ClientIPHeader != "" {
		// More than one value cannot be the one address the proxy sets.
		if values := r.Header.Values(s.ClientIPHeader); len(values) == 1 {
			if address, err := netip.ParseAddr(strings.TrimSpace(values[0])); err == nil {
				return addressKey(address), true
			}
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	address, err := netip.ParseAddr(host)
	if err != nil {
		return host, false
	}
	return addressKey(address), false
}

func addressKey(address netip.Addr) string {
	address = address.Unmap()
	if address.Is4() {
		return address.String()
	}
	prefix, err := address.Prefix(64)
	if err != nil {
		return address.String()
	}
	return prefix.String()
}
