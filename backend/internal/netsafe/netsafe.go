// Package netsafe validates public assessment targets and provides dialers that
// connect only to the IP addresses that passed validation (DNS-rebinding safe).
package netsafe

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"time"
)

var (
	ErrBlocked = errors.New("destination is not a permitted public address")
	ErrInvalid = errors.New("invalid target")
)

// blocked prefixes: loopback, RFC1918, CGNAT, link-local, multicast, documentation,
// benchmarking, reserved, cloud metadata and their IPv6 equivalents.
var blockedPrefixes = mustPrefixes(
	"0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16",
	"172.16.0.0/12", "192.0.0.0/24", "192.0.2.0/24", "192.88.99.0/24", "192.168.0.0/16",
	"198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "224.0.0.0/4", "240.0.0.0/4",
	"255.255.255.255/32",
	"::/128", "::1/128", "::ffff:0:0/96", "64:ff9b::/96", "64:ff9b:1::/48", "100::/64",
	"2001::/23", "2001:db8::/32", "2002::/16", "fc00::/7", "fe80::/10", "fec0::/10", "ff00::/8",
	"fd00:ec2::254/128",
)

func mustPrefixes(ss ...string) []netip.Prefix {
	out := make([]netip.Prefix, len(ss))
	for i, s := range ss {
		out[i] = netip.MustParsePrefix(s)
	}
	return out
}

// IsPublic reports whether ip is a globally routable unicast address that
// ProtocolX may contact during a public assessment.
func IsPublic(ip netip.Addr) bool {
	if !ip.IsValid() {
		return false
	}
	ip = ip.Unmap()
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsMulticast() || ip.IsUnspecified() || ip.IsInterfaceLocalMulticast() {
		return false
	}
	// 2001::/23 is mostly special purpose but 2001:4860 etc. are outside it.
	for _, p := range blockedPrefixes {
		if p.Contains(ip) {
			return false
		}
	}
	return true
}

// Target is a parsed, validated assessment target.
type Target struct {
	Raw  string
	Host string // ASCII hostname (no port)
	Port string
	Path string
	URL  *url.URL
}

// ParseTarget accepts a bare domain or an https:// URL. Only https and port 443
// (or an explicit port in a small allow-list) are permitted.
func ParseTarget(raw string) (*Target, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > 2048 {
		return nil, fmt.Errorf("%w: empty or too long", ErrInvalid)
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	if u.Scheme != "https" {
		return nil, fmt.Errorf("%w: only https targets are assessed", ErrInvalid)
	}
	if u.User != nil {
		return nil, fmt.Errorf("%w: credentials in URL are not accepted", ErrInvalid)
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if host == "" {
		return nil, fmt.Errorf("%w: missing host", ErrInvalid)
	}
	port := u.Port()
	if port == "" {
		port = "443"
	}
	if port != "443" && port != "8443" {
		return nil, fmt.Errorf("%w: only ports 443 and 8443 are assessed", ErrInvalid)
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		if !IsPublic(ip) {
			return nil, ErrBlocked
		}
	} else if !validHostname(host) {
		return nil, fmt.Errorf("%w: hostname", ErrInvalid)
	}
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") ||
		strings.HasSuffix(host, ".internal") || strings.HasSuffix(host, ".test") || host == "metadata.google.internal" {
		return nil, ErrBlocked
	}
	p := u.EscapedPath()
	if p == "" {
		p = "/"
	}
	u.Fragment = ""
	return &Target{Raw: raw, Host: host, Port: port, Path: p, URL: u}, nil
}

func validHostname(h string) bool {
	if len(h) > 253 || !strings.Contains(h, ".") {
		return false
	}
	for _, label := range strings.Split(h, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, c := range label {
			if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
				return false
			}
		}
	}
	return true
}

// Resolver resolves names; the default uses net.DefaultResolver.
type Resolver interface {
	LookupNetIP(ctx context.Context, network, host string) ([]netip.Addr, error)
}

// Guard resolves and validates hosts and pins the result so later dials
// cannot be redirected to internal addresses by a rebinding DNS server.
type Guard struct {
	Resolver Resolver
	// AllowHosts, if non-empty, restricts targets to these hosts (demo profile).
	AllowHosts map[string]bool
	mu         sync.Mutex
	pins       map[string]pin
}

type pin struct {
	addrs []netip.Addr
	exp   time.Time
}

func NewGuard() *Guard { return &Guard{Resolver: net.DefaultResolver, pins: map[string]pin{}} }

// Resolve returns the validated public addresses for host. Every address must be
// public; if any address is internal the whole host is rejected.
func (g *Guard) Resolve(ctx context.Context, host string) ([]netip.Addr, error) {
	if len(g.AllowHosts) > 0 && !g.AllowHosts[host] {
		return nil, fmt.Errorf("%w: host not in demonstration allow-list", ErrBlocked)
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		if !IsPublic(ip) {
			return nil, ErrBlocked
		}
		return []netip.Addr{ip.Unmap()}, nil
	}
	g.mu.Lock()
	if p, ok := g.pins[host]; ok && time.Now().Before(p.exp) {
		g.mu.Unlock()
		return p.addrs, nil
	}
	g.mu.Unlock()
	addrs, err := g.Resolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return nil, err
	}
	if len(addrs) == 0 {
		return nil, fmt.Errorf("no addresses for %s", host)
	}
	out := make([]netip.Addr, 0, len(addrs))
	for _, a := range addrs {
		a = a.Unmap()
		if !IsPublic(a) {
			return nil, fmt.Errorf("%w: %s resolves to %s", ErrBlocked, host, a)
		}
		out = append(out, a)
	}
	g.mu.Lock()
	g.pins[host] = pin{addrs: out, exp: time.Now().Add(60 * time.Second)}
	g.mu.Unlock()
	return out, nil
}

// DialContext dials host:port using only validated addresses. Suitable for
// http.Transport.DialContext and tls dialing.
func (g *Guard) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	if port != "443" && port != "8443" && port != "853" {
		return nil, fmt.Errorf("%w: port %s", ErrBlocked, port)
	}
	addrs, err := g.Resolve(ctx, host)
	if err != nil {
		return nil, err
	}
	d := net.Dialer{Timeout: 8 * time.Second}
	var lastErr error
	for _, a := range addrs {
		if network == "tcp4" && !a.Is4() || network == "tcp6" && !a.Is6() {
			continue
		}
		c, err := d.DialContext(ctx, network, netip.AddrPortFrom(a, mustPort(port)).String())
		if err == nil {
			return c, nil
		}
		lastErr = err
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("no usable %s address for %s", network, host)
	}
	return nil, lastErr
}

// UDPAddr returns a validated UDP address for QUIC.
func (g *Guard) UDPAddr(ctx context.Context, host, port string) (*net.UDPAddr, error) {
	addrs, err := g.Resolve(ctx, host)
	if err != nil {
		return nil, err
	}
	// prefer IPv4 for UDP reachability from containers
	best := addrs[0]
	for _, a := range addrs {
		if a.Is4() {
			best = a
			break
		}
	}
	return net.UDPAddrFromAddrPort(netip.AddrPortFrom(best, mustPort(port))), nil
}

func mustPort(p string) uint16 {
	var n uint16
	for _, c := range p {
		n = n*10 + uint16(c-'0')
	}
	return n
}
