package httpx

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// TrustedProxies is the set of peers whose X-Forwarded-For header is
// believed. Empty trusts nobody, and the connection peer is then the client.
type TrustedProxies []netip.Prefix

// privateRanges is what the word "private" expands to: loopback, link-local
// and the RFC 1918 and ULA ranges, the addresses a reverse proxy on the same
// host or network arrives from.
var privateRanges = []string{
	"127.0.0.0/8", "::1/128",
	"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16",
	"169.254.0.0/16", "fe80::/10", "fc00::/7",
}

// ParseTrustedProxies reads a comma-separated list of CIDR ranges or single
// addresses, or the word "private". Empty means no trusted proxies.
func ParseTrustedProxies(raw string) (TrustedProxies, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	if strings.EqualFold(raw, "private") {
		raw = strings.Join(privateRanges, ",")
	}
	var list TrustedProxies
	for part := range strings.SplitSeq(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if p, err := netip.ParsePrefix(part); err == nil {
			list = append(list, p.Masked())
			continue
		}
		a, err := netip.ParseAddr(part)
		if err != nil {
			return nil, fmt.Errorf("%q is not an IP address or CIDR range", part)
		}
		list = append(list, netip.PrefixFrom(a, a.BitLen()))
	}
	if len(list) == 0 {
		return nil, errors.New("no addresses given")
	}
	return list, nil
}

// Trusts reports whether a is one of the trusted proxies.
func (t TrustedProxies) Trusts(a netip.Addr) bool {
	a = a.Unmap()
	for _, p := range t {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

// ClientAddr is the address the request came from as far as the server can
// tell: the connection peer, or, when the peer is a trusted proxy, the
// nearest X-Forwarded-For entry that a trusted proxy did not itself add,
// walking the chain from the right. Anything a client wrote into the header
// sits left of the entries the trusted proxies appended and is never reached.
// The result is a bare IP, so it is safe as a map key and short to display.
func ClientAddr(r *http.Request, trusted TrustedProxies) string {
	peer, ok := parseAddr(r.RemoteAddr)
	if !ok {
		return r.RemoteAddr
	}
	if !trusted.Trusts(peer) {
		return peer.String()
	}
	var chain []string
	for _, h := range r.Header.Values("X-Forwarded-For") {
		chain = append(chain, strings.Split(h, ",")...)
	}
	for i := len(chain) - 1; i >= 0; i-- {
		a, ok := parseAddr(strings.TrimSpace(chain[i]))
		if !ok {
			// A trusted proxy wrote something that is not an address; the
			// chain is not usable past this point.
			return peer.String()
		}
		if !trusted.Trusts(a) {
			return a.String()
		}
		if i == 0 {
			// Every hop is a trusted proxy; the leftmost is the origin.
			return a.String()
		}
	}
	return peer.String()
}

// parseAddr reads an IP with or without a port or brackets.
func parseAddr(s string) (netip.Addr, bool) {
	if a, err := netip.ParseAddr(s); err == nil {
		return a.Unmap(), true
	}
	host, _, err := net.SplitHostPort(s)
	if err != nil {
		return netip.Addr{}, false
	}
	a, err := netip.ParseAddr(host)
	if err != nil {
		return netip.Addr{}, false
	}
	return a.Unmap(), true
}
