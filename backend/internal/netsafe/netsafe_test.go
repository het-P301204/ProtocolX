package netsafe

import (
	"context"
	"errors"
	"net/netip"
	"testing"
)

func TestIsPublic(t *testing.T) {
	blocked := []string{"127.0.0.1", "10.1.2.3", "172.16.0.1", "192.168.1.1", "169.254.169.254",
		"100.64.0.1", "0.0.0.0", "224.0.0.1", "::1", "fe80::1", "fc00::1", "::ffff:127.0.0.1",
		"::ffff:10.0.0.1", "2001:db8::1", "198.18.0.5", "fd00:ec2::254", "255.255.255.255"}
	for _, s := range blocked {
		if IsPublic(netip.MustParseAddr(s)) {
			t.Errorf("%s must be blocked", s)
		}
	}
	allowed := []string{"1.1.1.1", "8.8.8.8", "2606:4700:4700::1111", "2001:4860:4860::8888"}
	for _, s := range allowed {
		if !IsPublic(netip.MustParseAddr(s)) {
			t.Errorf("%s must be allowed", s)
		}
	}
}

func TestParseTarget(t *testing.T) {
	ok := map[string]string{"example.com": "example.com", "https://Example.COM/path?q=1": "example.com", "https://example.com:8443": "example.com"}
	for in, host := range ok {
		tg, err := ParseTarget(in)
		if err != nil || tg.Host != host {
			t.Errorf("%s: %v %+v", in, err, tg)
		}
	}
	bad := []string{"", "http://example.com", "ftp://x.com", "https://user:pw@example.com", "https://localhost",
		"https://127.0.0.1", "https://[::1]", "https://example.com:22", "https://169.254.169.254/latest",
		"https://foo.internal", "https://a..b", "file:///etc/passwd", "https://intranet", "gopher://x.com"}
	for _, in := range bad {
		if _, err := ParseTarget(in); err == nil {
			t.Errorf("%q must be rejected", in)
		}
	}
}

type fakeResolver map[string][]netip.Addr

func (f fakeResolver) LookupNetIP(_ context.Context, _, host string) ([]netip.Addr, error) {
	return f[host], nil
}

func TestGuardRejectsRebinding(t *testing.T) {
	g := NewGuard()
	g.Resolver = fakeResolver{
		"mixed.example": {netip.MustParseAddr("93.184.216.34"), netip.MustParseAddr("10.0.0.5")},
		"good.example":  {netip.MustParseAddr("93.184.216.34")},
	}
	if _, err := g.Resolve(context.Background(), "mixed.example"); !errors.Is(err, ErrBlocked) {
		t.Fatalf("host with an internal address must be blocked, got %v", err)
	}
	a, err := g.Resolve(context.Background(), "good.example")
	if err != nil || len(a) != 1 {
		t.Fatal(err)
	}
	// pinned: changing DNS does not affect the cached validated address
	g.Resolver = fakeResolver{"good.example": {netip.MustParseAddr("127.0.0.1")}}
	a2, err := g.Resolve(context.Background(), "good.example")
	if err != nil || a2[0] != a[0] {
		t.Fatalf("pin not honoured: %v %v", a2, err)
	}
	if _, err := g.DialContext(context.Background(), "tcp", "good.example:22"); !errors.Is(err, ErrBlocked) {
		t.Fatal("non-allowed port must be blocked")
	}
}

func TestAllowList(t *testing.T) {
	g := NewGuard()
	g.AllowHosts = map[string]bool{"cloudflare.com": true}
	if _, err := g.Resolve(context.Background(), "example.com"); !errors.Is(err, ErrBlocked) {
		t.Fatal("allow-list not enforced")
	}
}

func TestRateLimiter(t *testing.T) {
	r := NewRateLimiter(60, 2)
	if !r.Allow("a") || !r.Allow("a") {
		t.Fatal("burst should allow 2")
	}
	if r.Allow("a") {
		t.Fatal("third immediate request should be limited")
	}
	if !r.Allow("b") {
		t.Fatal("keys are independent")
	}
}
