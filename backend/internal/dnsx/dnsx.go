// Package dnsx performs bounded DNS queries over UDP, TCP, DoT (RFC 7858),
// DoH (RFC 8484) and DoQ (RFC 9250) against a fixed list of approved resolvers,
// and evaluates DNSSEC status using a validating resolver's AD bit.
package dnsx

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/miekg/dns"
	"github.com/quic-go/quic-go"

	"protocolx/internal/ech"
)

// Resolver is an approved resolver. Only these endpoints are ever contacted.
type Resolver struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	UDP        string `json:"udp,omitempty"` // ip:53
	DoT        string `json:"dot,omitempty"` // host:853 (host used for SNI/verification)
	DoTIP      string `json:"-"`
	DoH        string `json:"doh,omitempty"` // https URL
	DoQ        string `json:"doq,omitempty"` // host:853
	DoQIP      string `json:"-"`
	Validating bool   `json:"validating"`
	// Lab resolver settings (controlled in-process server)
	RootCAs *x509.CertPool `json:"-"`
	Lab     bool           `json:"lab,omitempty"`
}

// Public is the default approved resolver list.
var Public = []Resolver{
	{ID: "cloudflare", Name: "Cloudflare 1.1.1.1", UDP: "1.1.1.1:53", DoT: "one.one.one.one:853", DoTIP: "1.1.1.1:853", DoH: "https://cloudflare-dns.com/dns-query", Validating: true},
	{ID: "google", Name: "Google Public DNS", UDP: "8.8.8.8:53", DoT: "dns.google:853", DoTIP: "8.8.8.8:853", DoH: "https://dns.google/dns-query", Validating: true},
	{ID: "quad9", Name: "Quad9", UDP: "9.9.9.9:53", DoT: "dns.quad9.net:853", DoTIP: "9.9.9.9:853", DoH: "https://dns.quad9.net/dns-query", Validating: true},
	{ID: "adguard", Name: "AdGuard DNS (unfiltered)", UDP: "94.140.14.140:53", DoT: "unfiltered.adguard-dns.com:853", DoTIP: "94.140.14.140:853", DoH: "https://unfiltered.adguard-dns.com/dns-query", DoQ: "unfiltered.adguard-dns.com:853", DoQIP: "94.140.14.140:853", Validating: true},
}

// Find returns the resolver with id.
func Find(list []Resolver, id string) (Resolver, bool) {
	for _, r := range list {
		if r.ID == id {
			return r, true
		}
	}
	return Resolver{}, false
}

// Types permitted for queries.
var Types = map[string]uint16{"A": dns.TypeA, "AAAA": dns.TypeAAAA, "CNAME": dns.TypeCNAME, "MX": dns.TypeMX,
	"NS": dns.TypeNS, "TXT": dns.TypeTXT, "CAA": dns.TypeCAA, "HTTPS": dns.TypeHTTPS, "SVCB": dns.TypeSVCB,
	"DS": dns.TypeDS, "DNSKEY": dns.TypeDNSKEY, "RRSIG": dns.TypeRRSIG, "SOA": dns.TypeSOA}

// Answer is one record.
type Answer struct {
	Name string `json:"name"`
	Type string `json:"type"`
	TTL  uint32 `json:"ttl"`
	Data string `json:"data"`
}

// Result mirrors the /api/dns/query response.
type Result struct {
	Answers    []Answer `json:"answers"`
	Rcode      string   `json:"rcode"`
	AD         bool     `json:"ad"`
	DurationMs float64  `json:"durationMs"`
	SizeBytes  int      `json:"sizeBytes"`
	Transport  string   `json:"transport"`
	Resolver   string   `json:"resolver"`
	DNSSEC     string   `json:"dnssec"`
	Msg        *dns.Msg `json:"-"`
	Wire       []byte   `json:"-"` // query bytes as sent (for observer analysis)
}

var ErrTransport = errors.New("transport not offered by resolver")

// Query performs a single DNS query. name must be a hostname; qtype from Types.
func Query(ctx context.Context, r Resolver, name, qtype, transport string, dnssec bool) (*Result, error) {
	t, ok := Types[strings.ToUpper(qtype)]
	if !ok {
		return nil, fmt.Errorf("unsupported record type %q", qtype)
	}
	name = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(name)), ".")
	if !validName(name) {
		return nil, fmt.Errorf("invalid name")
	}
	m := new(dns.Msg)
	m.SetQuestion(dns.Fqdn(name), t)
	m.SetEdns0(1232, dnssec)
	m.RecursionDesired = true
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	start := time.Now()
	resp, size, wire, err := exchange(ctx, r, m, transport)
	if err != nil {
		return nil, err
	}
	res := &Result{Rcode: dns.RcodeToString[resp.Rcode], AD: resp.AuthenticatedData, DurationMs: float64(time.Since(start).Microseconds()) / 1000,
		SizeBytes: size, Transport: transport, Resolver: r.ID, Msg: resp, Wire: wire, DNSSEC: "not_requested"}
	for _, rr := range resp.Answer {
		h := rr.Header()
		data := strings.TrimPrefix(rr.String(), h.String())
		res.Answers = append(res.Answers, Answer{Name: strings.TrimSuffix(h.Name, "."), Type: dns.TypeToString[h.Rrtype], TTL: h.Ttl, Data: strings.TrimSpace(data)})
	}
	if dnssec {
		res.DNSSEC = classify(ctx, r, m, resp, transport)
	}
	return res, nil
}

// classify evaluates DNSSEC using the validating resolver's verdict.
//
//	secure: AD bit set by a validating resolver
//	bogus: SERVFAIL that succeeds with CD (checking disabled) set
//	insecure: NOERROR/NXDOMAIN without AD and without signatures
//	indeterminate: anything else
func classify(ctx context.Context, r Resolver, q, resp *dns.Msg, transport string) string {
	if !r.Validating {
		return "indeterminate"
	}
	if resp.AuthenticatedData && (resp.Rcode == dns.RcodeSuccess || resp.Rcode == dns.RcodeNameError) {
		return "secure"
	}
	if resp.Rcode == dns.RcodeServerFailure {
		cd := q.Copy()
		cd.CheckingDisabled = true
		cd.Id = dns.Id()
		if r2, _, _, err := exchange(ctx, r, cd, transport); err == nil && r2.Rcode == dns.RcodeSuccess {
			return "bogus"
		}
		return "indeterminate"
	}
	hasSig := false
	for _, rr := range append(resp.Answer, resp.Ns...) {
		if rr.Header().Rrtype == dns.TypeRRSIG {
			hasSig = true
		}
	}
	if !hasSig && (resp.Rcode == dns.RcodeSuccess || resp.Rcode == dns.RcodeNameError) {
		return "insecure"
	}
	return "indeterminate"
}

func exchange(ctx context.Context, r Resolver, m *dns.Msg, transport string) (*dns.Msg, int, []byte, error) {
	wire, err := m.Pack()
	if err != nil {
		return nil, 0, nil, err
	}
	tlsConf := func(addr string) *tls.Config {
		host, _, _ := net.SplitHostPort(addr)
		return &tls.Config{ServerName: host, RootCAs: r.RootCAs, MinVersion: tls.VersionTLS12}
	}
	switch transport {
	case "udp", "tcp":
		if r.UDP == "" {
			return nil, 0, nil, ErrTransport
		}
		c := &dns.Client{Net: transport, Timeout: 5 * time.Second, UDPSize: 1232}
		resp, _, err := c.ExchangeContext(ctx, m, r.UDP)
		if err == nil && resp.Truncated && transport == "udp" {
			c.Net = "tcp"
			resp, _, err = c.ExchangeContext(ctx, m, r.UDP)
		}
		return withSize(resp, wire, err)
	case "dot":
		if r.DoT == "" {
			return nil, 0, nil, ErrTransport
		}
		addr := r.DoTIP
		if addr == "" {
			addr = r.DoT
		}
		c := &dns.Client{Net: "tcp-tls", Timeout: 5 * time.Second, TLSConfig: tlsConf(r.DoT)}
		resp, _, err := c.ExchangeContext(ctx, m, addr)
		return withSize(resp, wire, err)
	case "doh":
		if r.DoH == "" {
			return nil, 0, nil, ErrTransport
		}
		req, _ := http.NewRequestWithContext(ctx, "POST", r.DoH, bytes.NewReader(wire))
		req.Header.Set("Content-Type", "application/dns-message")
		req.Header.Set("Accept", "application/dns-message")
		hc := &http.Client{Timeout: 6 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: r.RootCAs, MinVersion: tls.VersionTLS12}, ForceAttemptHTTP2: true},
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		resp, err := hc.Do(req)
		if err != nil {
			return nil, 0, wire, err
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			return nil, 0, wire, fmt.Errorf("DoH status %d", resp.StatusCode)
		}
		body, err := io.ReadAll(io.LimitReader(resp.Body, 65535))
		if err != nil {
			return nil, 0, wire, err
		}
		out := new(dns.Msg)
		if err := out.Unpack(body); err != nil {
			return nil, 0, wire, err
		}
		return out, len(body), wire, nil
	case "doq":
		if r.DoQ == "" {
			return nil, 0, nil, ErrTransport
		}
		return doq(ctx, r, m, tlsConf(r.DoQ))
	}
	return nil, 0, nil, fmt.Errorf("unknown transport %q", transport)
}

func validName(n string) bool {
	if n == "" || len(n) > 253 {
		return false
	}
	for _, l := range strings.Split(n, ".") {
		if l == "" || len(l) > 63 {
			return false
		}
		for _, c := range l {
			if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
				return false
			}
		}
	}
	return true
}

func withSize(resp *dns.Msg, wire []byte, err error) (*dns.Msg, int, []byte, error) {
	if err != nil {
		return nil, 0, wire, err
	}
	b, _ := resp.Pack()
	return resp, len(b), wire, nil
}

// doq implements RFC 9250 §4.2: one query per bidirectional stream, 2-byte
// length prefix, DNS message ID set to 0, ALPN "doq".
func doq(ctx context.Context, r Resolver, m *dns.Msg, tc *tls.Config) (*dns.Msg, int, []byte, error) {
	q := m.Copy()
	q.Id = 0
	wire, err := q.Pack()
	if err != nil {
		return nil, 0, nil, err
	}
	tc.NextProtos = []string{"doq"}
	tc.MinVersion = tls.VersionTLS13
	addr := r.DoQIP
	if addr == "" {
		addr = r.DoQ
	}
	conn, err := quic.DialAddr(ctx, addr, tc, &quic.Config{HandshakeIdleTimeout: 5 * time.Second, MaxIdleTimeout: 10 * time.Second})
	if err != nil {
		return nil, 0, wire, err
	}
	defer conn.CloseWithError(0, "") // DOQ_NO_ERROR
	st, err := conn.OpenStreamSync(ctx)
	if err != nil {
		return nil, 0, wire, err
	}
	buf := make([]byte, 2+len(wire))
	binary.BigEndian.PutUint16(buf, uint16(len(wire)))
	copy(buf[2:], wire)
	if _, err := st.Write(buf); err != nil {
		return nil, 0, wire, err
	}
	st.Close() // FIN: the client sends exactly one query per stream
	var l [2]byte
	if _, err := io.ReadFull(st, l[:]); err != nil {
		return nil, 0, wire, err
	}
	body := make([]byte, binary.BigEndian.Uint16(l[:]))
	if _, err := io.ReadFull(st, body); err != nil {
		return nil, 0, wire, err
	}
	out := new(dns.Msg)
	if err := out.Unpack(body); err != nil {
		return nil, 0, wire, err
	}
	return out, len(body), wire, nil
}

// CompareResult is one transport timing.
type CompareResult struct {
	Transport  string   `json:"transport"`
	DurationMs *float64 `json:"durationMs"`
	OK         bool     `json:"ok"`
	SizeBytes  *int     `json:"sizeBytes"`
	Error      string   `json:"error,omitempty"`
}

// Compare queries the same name over every transport the resolver offers.
// Each measurement includes connection setup (no connection reuse), which is
// documented as a cache-related limitation in the UI.
func Compare(ctx context.Context, r Resolver, name, qtype string) []CompareResult {
	var out []CompareResult
	for _, tr := range []string{"udp", "tcp", "dot", "doh", "doq"} {
		res, err := Query(ctx, r, name, qtype, tr, false)
		cr := CompareResult{Transport: tr}
		if err != nil {
			cr.Error = err.Error()
		} else {
			cr.OK = true
			d, s := res.DurationMs, res.SizeBytes
			cr.DurationMs, cr.SizeBytes = &d, &s
		}
		out = append(out, cr)
	}
	return out
}

// SVCB is a parsed HTTPS/SVCB record (docs/API.md SVCBRecord).
type SVCB struct {
	Priority       uint16       `json:"priority"`
	Target         string       `json:"target"`
	ALPN           []string     `json:"alpn"`
	HasECH         bool         `json:"hasECH"`
	ECHConfigBytes *int         `json:"echConfigBytes"`
	IPv4Hint       []string     `json:"ipv4hint"`
	IPv6Hint       []string     `json:"ipv6hint"`
	Port           *int         `json:"port"`
	Raw            string       `json:"raw"`
	ECHConfigList  []byte       `json:"-"`
	ECHConfigs     []ech.Config `json:"-"`
}

// ParseSVCB extracts HTTPS/SVCB records from a response.
func ParseSVCB(msg *dns.Msg) []SVCB {
	var out []SVCB
	for _, rr := range msg.Answer {
		var s *dns.SVCB
		switch v := rr.(type) {
		case *dns.HTTPS:
			s = &v.SVCB
		case *dns.SVCB:
			s = v
		default:
			continue
		}
		r := SVCB{Priority: s.Priority, Target: s.Target, Raw: rr.String(), ALPN: []string{}, IPv4Hint: []string{}, IPv6Hint: []string{}}
		for _, kv := range s.Value {
			switch v := kv.(type) {
			case *dns.SVCBAlpn:
				r.ALPN = v.Alpn
			case *dns.SVCBECHConfig:
				r.HasECH = true
				n := len(v.ECH)
				r.ECHConfigBytes = &n
				r.ECHConfigList = v.ECH
				r.ECHConfigs, _ = ech.ParseList(v.ECH)
			case *dns.SVCBIPv4Hint:
				for _, ip := range v.Hint {
					r.IPv4Hint = append(r.IPv4Hint, ip.String())
				}
			case *dns.SVCBIPv6Hint:
				for _, ip := range v.Hint {
					r.IPv6Hint = append(r.IPv6Hint, ip.String())
				}
			case *dns.SVCBPort:
				p := int(v.Port)
				r.Port = &p
			}
		}
		out = append(out, r)
	}
	return out
}
