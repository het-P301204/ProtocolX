// Package scanner performs low-impact, SSRF-guarded transport assessments of
// public HTTPS endpoints: DNS (incl. HTTPS/SVCB and ECH discovery), TLS, HTTP/1.1,
// HTTP/2 and a genuine HTTP/3 (QUIC) connection attempt.
package scanner

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/asn1"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/rsa"

	"protocolx/internal/dnsx"
	"protocolx/internal/model"
	"protocolx/internal/netsafe"
	"protocolx/internal/probe"
	"protocolx/internal/tlswire"
)

// Version of the scanner methodology.
const Version = "protocolx-scanner/1.0"

// Scanner holds shared dependencies.
type Scanner struct {
	Guard    *netsafe.Guard
	Resolver dnsx.Resolver
	Roots    *x509.CertPool // nil = system roots
}

// New returns a scanner using Cloudflare as the record resolver.
func New(g *netsafe.Guard) *Scanner {
	r, _ := dnsx.Find(dnsx.Public, "cloudflare")
	return &Scanner{Guard: g, Resolver: r}
}

// Scan runs the full assessment. Network work happens concurrently but each
// check sends at most a handful of packets/requests to the target.
func (s *Scanner) Scan(ctx context.Context, raw string) (*Assessment, error) {
	t, err := netsafe.ParseTarget(raw)
	if err != nil {
		return nil, err
	}
	if _, err := s.Guard.Resolve(ctx, t.Host); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	a := &Assessment{Target: raw, Host: t.Host, StartedAt: time.Now().UTC(), ScannerVersion: Version}
	start := time.Now()
	var wg sync.WaitGroup
	run := func(f func()) { wg.Add(1); go func() { defer wg.Done(); f() }() }
	run(func() { a.DNS = s.dns(ctx, t.Host) })
	run(func() { a.TLS = s.TLS(ctx, t) })
	run(func() { a.PQ = s.PQ(ctx, t) })
	var h1, h2 probe.Sample
	run(func() { h1 = s.httpProbe(ctx, t, "h1") })
	run(func() { h2 = s.httpProbe(ctx, t, "h2") })
	wg.Wait()
	a.HTTP.H1 = toProbe("h1", h1)
	a.HTTP.H2 = toProbe("h2", h2)
	hdrSrc := h2
	if !h2.OK && h2.Header == nil {
		hdrSrc = h1
	}
	if alt := hdrSrc.Header.Get("Alt-Svc"); alt != "" {
		a.AltSvc = &alt
	}
	a.Headers = securityHeaders(hdrSrc.Header)
	advertised := (a.AltSvc != nil && strings.Contains(*a.AltSvc, "h3")) || httpsALPN(a.DNS.HTTPS, "h3")
	a.HTTP.H3 = s.h3Probe(ctx, t, advertised)
	a.ECH = discoverECH(a.DNS)
	a.DurationMs = float64(time.Since(start).Microseconds()) / 1000
	a.Limitations = []string{
		"A CDN or load balancer may terminate the observed connection; origin configuration may differ.",
		"Results reflect one vantage point at one time; geography and configuration changes can alter them.",
		"UDP may be blocked on the scanner's network, which would make HTTP/3 appear unavailable.",
		"External, low-impact checks cannot establish internal or complete compliance.",
	}
	return a, nil
}

func (s *Scanner) dns(ctx context.Context, host string) DNSReport {
	r := DNSReport{Resolver: s.Resolver.Name, A: []string{}, AAAA: []string{}, HTTPS: []dnsx.SVCB{}}
	t0 := time.Now()
	addrs, err := s.Guard.Resolve(ctx, host)
	if err != nil {
		r.Error = err.Error()
	}
	for _, ad := range addrs {
		if ad.Is4() {
			r.A = append(r.A, ad.String())
		} else {
			r.AAAA = append(r.AAAA, ad.String())
		}
	}
	for _, tr := range []string{"udp", "doh"} {
		res, err := dnsx.Query(ctx, s.Resolver, host, "HTTPS", tr, false)
		if err != nil {
			continue
		}
		r.HTTPS = dnsx.ParseSVCB(res.Msg)
		for _, an := range res.Answers {
			if an.Type == "CNAME" {
				c := an.Data
				r.CNAME = &c
			}
		}
		break
	}
	r.DurationMs = model.F(float64(time.Since(t0).Microseconds()) / 1000)
	return r
}

func httpsALPN(recs []dnsx.SVCB, proto string) bool {
	for _, r := range recs {
		for _, a := range r.ALPN {
			if a == proto {
				return true
			}
		}
	}
	return false
}

func discoverECH(d DNSReport) ECHDiscovery {
	e := ECHDiscovery{State: "not_discovered", Note: "No ECH configuration found in HTTPS/SVCB records. DNS discovery is separate from TLS ECH acceptance."}
	for _, r := range d.HTTPS {
		if !r.HasECH {
			continue
		}
		e.ConfigPresent = true
		src := "HTTPS RR (priority " + strconv.Itoa(int(r.Priority)) + ")"
		e.Source = &src
		e.Configs = r.ECHConfigs
		e.State = "discovered"
		if len(r.ECHConfigs) > 0 {
			e.State = "invalid"
			for _, c := range r.ECHConfigs {
				if c.Supported {
					pn := c.PublicName
					e.PublicName = &pn
					e.State = "valid"
				}
			}
		}
		e.Note = "An ECH configuration is published. This does not prove ECH is accepted; acceptance can only be confirmed in a TLS handshake (see the ECH Privacy Lab)."
		break
	}
	return e
}

func (s *Scanner) dialTLS(ctx context.Context, t *netsafe.Target, conf *tls.Config) (*tls.Conn, time.Duration, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	raw, err := s.Guard.DialContext(ctx, "tcp", net.JoinHostPort(t.Host, t.Port))
	if err != nil {
		return nil, 0, err
	}
	c := tls.Client(raw, conf)
	t0 := time.Now()
	if err := c.HandshakeContext(ctx); err != nil {
		raw.Close()
		return nil, 0, err
	}
	return c, time.Since(t0), nil
}

// TLS performs the TLS inspection. Certificate verification is performed in
// VerifyConnection and its result is recorded rather than aborting, so that
// invalid certificates can be reported. No application data is ever sent on
// a connection whose certificate failed verification.
func (s *Scanner) TLS(ctx context.Context, t *netsafe.Target) *TLSReport {
	r := &TLSReport{ServerName: t.Host, ObservedAt: time.Now().UTC(), Confidence: model.ConfidenceHigh,
		Method: "Go crypto/tls client handshake (TLS 1.2–1.3, ALPN h2,http/1.1), single connection per tested version"}
	var verifyErr error
	conf := &tls.Config{ServerName: t.Host, NextProtos: []string{"h2", "http/1.1"}, MinVersion: tls.VersionTLS12,
		InsecureSkipVerify: true, // verification performed below; result recorded
		VerifyConnection: func(cs tls.ConnectionState) error {
			verifyErr = verifyChain(cs, s.Roots, t.Host)
			return nil
		}}
	c, dur, err := s.dialTLS(ctx, t, conf)
	if err != nil {
		r.Confidence = model.ConfidenceLow
		r.Limitations = append(r.Limitations, "TLS handshake failed: "+err.Error())
		r.VerifyError = err.Error()
		return r
	}
	cs := c.ConnectionState()
	r.RemoteAddr = c.RemoteAddr().String()
	c.Close()
	r.Version = tls.VersionName(cs.Version)
	r.CipherSuite = tls.CipherSuiteName(cs.CipherSuite)
	if cs.NegotiatedProtocol != "" {
		r.ALPN = model.S(cs.NegotiatedProtocol)
	}
	if cs.CurveID != 0 {
		g := cs.CurveID.String()
		r.Group = &g
		r.GroupIsHybridPQ = tlswire.IsHybridPQ(g)
	}
	r.HandshakeMs = model.F(float64(dur.Microseconds()) / 1000)
	r.Verified = verifyErr == nil
	if verifyErr != nil {
		r.VerifyError = verifyErr.Error()
	}
	r.OCSPStapled = len(cs.OCSPResponse) > 0
	r.SCTCount = len(cs.SignedCertificateTimestamps)
	for i, cert := range cs.PeerCertificates {
		r.Chain = append(r.Chain, describeCert(cert))
		if i == 0 {
			r.SCTCount += embeddedSCTs(cert)
		}
	}
	r.SupportedVersions = s.versions(ctx, t)
	r.Limitations = append(r.Limitations,
		"Cipher suite and group support beyond what was negotiated is not enumerated (low-impact policy).",
		"Revocation status is not checked; only OCSP stapling presence is reported.")
	return r
}

func verifyChain(cs tls.ConnectionState, roots *x509.CertPool, host string) error {
	if len(cs.PeerCertificates) == 0 {
		return errors.New("no certificate presented")
	}
	inter := x509.NewCertPool()
	for _, c := range cs.PeerCertificates[1:] {
		inter.AddCert(c)
	}
	_, err := cs.PeerCertificates[0].Verify(x509.VerifyOptions{DNSName: host, Roots: roots, Intermediates: inter})
	return err
}

func (s *Scanner) versions(ctx context.Context, t *netsafe.Target) []VersionSupport {
	var out []VersionSupport
	for _, v := range []uint16{tls.VersionTLS13, tls.VersionTLS12, tls.VersionTLS11, tls.VersionTLS10} {
		conf := &tls.Config{ServerName: t.Host, MinVersion: v, MaxVersion: v, InsecureSkipVerify: true,
			VerifyConnection: func(tls.ConnectionState) error { return nil }}
		vs := VersionSupport{Version: tls.VersionName(v)}
		c, _, err := s.dialTLS(ctx, t, conf)
		switch {
		case err == nil:
			got := c.ConnectionState().Version
			c.Close()
			b := got == v
			vs.Supported = &b
			if !b {
				vs.Note = "server negotiated " + tls.VersionName(got) + " instead"
			}
		case isVersionRefusal(err):
			b := false
			vs.Supported = &b
		default:
			vs.Note = "inconclusive: " + err.Error()
		}
		out = append(out, vs)
	}
	return out
}

func isVersionRefusal(err error) bool {
	s := err.Error()
	return strings.Contains(s, "protocol version") || strings.Contains(s, "handshake failure") ||
		strings.Contains(s, "no supported versions") || strings.Contains(s, "unsupported versions") ||
		strings.Contains(s, "insufficient security") || strings.Contains(s, "EOF") || strings.Contains(s, "reset by peer")
}

// PQ tests hybrid post-quantum key establishment with a hybrid-only offer, then
// records the group negotiated by a default (hybrid + classical) offer.
func (s *Scanner) PQ(ctx context.Context, t *netsafe.Target) *PQReport {
	hybrid := []tls.CurveID{tls.X25519MLKEM768, tls.SecP256r1MLKEM768, tls.SecP384r1MLKEM1024}
	r := &PQReport{Offered: []string{"X25519MLKEM768", "SecP256r1MLKEM768", "SecP384r1MLKEM1024"}}
	noVerify := func(tls.ConnectionState) error { return nil }
	c, _, err := s.dialTLS(ctx, t, &tls.Config{ServerName: t.Host, MinVersion: tls.VersionTLS13, CurvePreferences: hybrid,
		InsecureSkipVerify: true, VerifyConnection: noVerify})
	if err == nil {
		cs := c.ConnectionState()
		c.Close()
		g := cs.CurveID.String()
		r.Negotiated = &g
		r.TLSVersion = model.S(tls.VersionName(cs.Version))
		if len(cs.PeerCertificates) > 0 {
			r.CertificateAlgorithm = model.S(cs.PeerCertificates[0].SignatureAlgorithm.String())
		}
		if tlswire.IsHybridPQ(g) {
			r.State = "hybrid_confirmed"
			r.Note = "The server completed a TLS 1.3 handshake using a hybrid ML-KEM key exchange. Authentication still uses the classical certificate signature, so the connection is not end-to-end quantum-safe."
			return r
		}
	}
	c2, _, err2 := s.dialTLS(ctx, t, &tls.Config{ServerName: t.Host, MinVersion: tls.VersionTLS12, InsecureSkipVerify: true, VerifyConnection: noVerify})
	if err2 != nil {
		r.State = "inconclusive"
		r.Note = "No TLS handshake could be completed: " + err2.Error()
		return r
	}
	cs := c2.ConnectionState()
	c2.Close()
	r.TLSVersion = model.S(tls.VersionName(cs.Version))
	if len(cs.PeerCertificates) > 0 {
		r.CertificateAlgorithm = model.S(cs.PeerCertificates[0].SignatureAlgorithm.String())
	}
	if cs.CurveID != 0 {
		g := cs.CurveID.String()
		r.Negotiated = &g
		if tlswire.IsHybridPQ(g) {
			r.State = "hybrid_confirmed"
			return r
		}
		r.State = "hybrid_not_negotiated"
		r.Note = "A hybrid-only offer was refused (" + errString(err) + "); a default offer negotiated the classical group " + g + "."
		return r
	}
	r.State = "classical_confirmed"
	r.Note = "TLS 1.2 or a non-ECDHE exchange was negotiated; hybrid post-quantum key exchange requires TLS 1.3."
	return r
}

func errString(err error) string {
	if err == nil {
		return "no error"
	}
	return err.Error()
}

func (s *Scanner) httpProbe(ctx context.Context, t *netsafe.Target, proto string) probe.Sample {
	c, err := probe.New(probe.Options{Protocol: proto, Guard: s.Guard, RootCAs: s.Roots, StrictALPN: true, Timeout: 12 * time.Second})
	if err != nil {
		return probe.Sample{Error: err.Error()}
	}
	defer c.Close()
	return c.Do(ctx, "GET", t.URL.String(), 256<<10)
}

func toProbe(proto string, s probe.Sample) HTTPProbe {
	p := HTTPProbe{ConnectMs: s.ConnectMs, TLSMs: s.TLSMs, TTFBMs: s.TTFBMs, TotalMs: s.TotalMs, Error: s.Error}
	if s.Negotiated != "" {
		n := s.Negotiated
		p.Negotiated = &n
		sc := s.StatusCode
		p.StatusCode = &sc
	}
	switch {
	case s.Negotiated == "" && s.Error != "":
		p.Status = "failed"
	case probe.NegotiatedMatches(proto, s.Negotiated):
		p.Status = "negotiated"
	default:
		p.Status = "not_negotiated"
	}
	return p
}

func (s *Scanner) h3Probe(ctx context.Context, t *netsafe.Target, advertised bool) HTTP3Probe {
	p := HTTP3Probe{Advertised: advertised}
	smp := s.httpProbe(ctx, t, "h3")
	p.HTTPProbe = toProbe("h3", smp)
	p.HandshakeMs = smp.ConnectMs
	switch {
	case p.HTTPProbe.Status == "negotiated":
		p.State = "negotiated"
		v := "QUIC v1 (RFC 9000)"
		p.QUICVersion = &v
	case advertised:
		p.State = "failed"
		p.Error = "HTTP/3 advertised but the QUIC connection attempt failed under tested conditions: " + smp.Error
	case strings.Contains(smp.Error, "timeout") || strings.Contains(smp.Error, "no recent network activity"):
		p.State = "not_advertised"
		p.Error = "not advertised; a QUIC attempt received no response (UDP may be filtered)"
	default:
		p.State = "not_advertised"
	}
	return p
}

func securityHeaders(h http.Header) SecurityHeaders {
	sh := SecurityHeaders{Raw: map[string]string{}}
	if h == nil {
		return sh
	}
	sh.Observed = true
	for _, k := range []string{"Strict-Transport-Security", "Content-Security-Policy", "X-Content-Type-Options", "X-Frame-Options",
		"Referrer-Policy", "Permissions-Policy", "Server", "Alt-Svc"} {
		if v := h.Get(k); v != "" {
			if len(v) > 300 {
				v = v[:300] + "…"
			}
			sh.Raw[k] = v
		}
	}
	if v := h.Get("Strict-Transport-Security"); v != "" {
		sh.HSTS.Present = true
		for _, part := range strings.Split(v, ";") {
			part = strings.TrimSpace(strings.ToLower(part))
			switch {
			case strings.HasPrefix(part, "max-age="):
				if n, err := strconv.Atoi(strings.Trim(part[8:], `"`)); err == nil {
					sh.HSTS.MaxAge = &n
				}
			case part == "includesubdomains":
				sh.HSTS.IncludeSubDomains = true
			case part == "preload":
				sh.HSTS.Preload = true
			}
		}
	}
	sh.CSP = h.Get("Content-Security-Policy") != ""
	sh.XContentTypeOptions = strings.EqualFold(h.Get("X-Content-Type-Options"), "nosniff")
	sh.XFrameOptions = h.Get("X-Frame-Options") != ""
	sh.ReferrerPolicy = h.Get("Referrer-Policy") != ""
	sh.PermissionsPolicy = h.Get("Permissions-Policy") != ""
	return sh
}

func describeCert(c *x509.Certificate) Certificate {
	sum := sha256.Sum256(c.Raw)
	out := Certificate{Subject: c.Subject.String(), Issuer: c.Issuer.String(), Serial: c.SerialNumber.Text(16),
		NotBefore: c.NotBefore.UTC().Format(time.RFC3339), NotAfter: c.NotAfter.UTC().Format(time.RFC3339),
		DaysRemaining: int(time.Until(c.NotAfter).Hours() / 24), SANs: append([]string{}, c.DNSNames...),
		PublicKeyAlgorithm: c.PublicKeyAlgorithm.String(), SignatureAlgorithm: c.SignatureAlgorithm.String(),
		IsCA: c.IsCA, FingerprintSHA256: hex.EncodeToString(sum[:]),
		PEM: string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: c.Raw})), KeyUsage: []string{}, ExtKeyUsage: []string{}}
	for _, ip := range c.IPAddresses {
		out.SANs = append(out.SANs, ip.String())
	}
	switch k := c.PublicKey.(type) {
	case *rsa.PublicKey:
		n := k.N.BitLen()
		out.PublicKeyBits = &n
	case *ecdsa.PublicKey:
		n := k.Curve.Params().BitSize
		out.PublicKeyBits = &n
	case ed25519.PublicKey:
		n := 256
		out.PublicKeyBits = &n
	}
	if c.BasicConstraintsValid && c.IsCA && (c.MaxPathLen > 0 || c.MaxPathLenZero) {
		pl := c.MaxPathLen
		out.PathLen = &pl
	}
	ku := map[x509.KeyUsage]string{x509.KeyUsageDigitalSignature: "digitalSignature", x509.KeyUsageKeyEncipherment: "keyEncipherment",
		x509.KeyUsageCertSign: "keyCertSign", x509.KeyUsageCRLSign: "cRLSign", x509.KeyUsageKeyAgreement: "keyAgreement",
		x509.KeyUsageContentCommitment: "contentCommitment", x509.KeyUsageDataEncipherment: "dataEncipherment"}
	for bit, name := range ku {
		if c.KeyUsage&bit != 0 {
			out.KeyUsage = append(out.KeyUsage, name)
		}
	}
	for _, e := range c.ExtKeyUsage {
		switch e {
		case x509.ExtKeyUsageServerAuth:
			out.ExtKeyUsage = append(out.ExtKeyUsage, "serverAuth")
		case x509.ExtKeyUsageClientAuth:
			out.ExtKeyUsage = append(out.ExtKeyUsage, "clientAuth")
		default:
			out.ExtKeyUsage = append(out.ExtKeyUsage, fmt.Sprintf("eku-%d", e))
		}
	}
	return out
}

var oidSCTList = asn1.ObjectIdentifier{1, 3, 6, 1, 4, 1, 11129, 2, 4, 2}

// embeddedSCTs counts SCTs embedded in the certificate (RFC 6962 §3.3).
func embeddedSCTs(c *x509.Certificate) int {
	for _, e := range c.Extensions {
		if !e.Id.Equal(oidSCTList) {
			continue
		}
		var octets []byte
		if _, err := asn1.Unmarshal(e.Value, &octets); err != nil || len(octets) < 2 {
			return 0
		}
		list := octets[2:]
		n := 0
		for len(list) >= 2 {
			l := int(list[0])<<8 | int(list[1])
			if 2+l > len(list) {
				break
			}
			list = list[2+l:]
			n++
		}
		return n
	}
	return 0
}

// DescribeChain exposes certificate description for the Certificate Explorer.
func DescribeChain(certs []*x509.Certificate) []Certificate {
	out := make([]Certificate, 0, len(certs))
	for _, c := range certs {
		out = append(out, describeCert(c))
	}
	return out
}
