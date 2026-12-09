// Package assess turns scanner observations into evidence-backed findings,
// three transparent ProtocolX scores, control mappings and migration advice.
// The scores are custom ProtocolX methodologies, not official regulatory scores.
package assess

import (
	"fmt"
	"strings"
	"time"

	"protocolx/internal/model"
	"protocolx/internal/scanner"
)

// MethodologyVersion identifies the scoring rules.
const MethodologyVersion = "protocolx-scoring/1.0"

// Evaluate fills a.Findings and a.Scores.
func Evaluate(a *scanner.Assessment) {
	e := &evaluator{a: a, now: time.Now().UTC()}
	e.findings()
	a.Findings = e.out
	a.Scores = scanner.Scores{TransportSecurity: e.scoreA(), Modernisation: e.scoreB(), Privacy: e.scoreC()}
}

type evaluator struct {
	a   *scanner.Assessment
	now time.Time
	out []scanner.Finding
}

func (e *evaluator) add(rule, sev, cat, title, obs, method, evidence, expected, actual, impact, biz, rec, verify string, conf model.Confidence, standards ...string) {
	e.out = append(e.out, scanner.Finding{
		ID: fmt.Sprintf("%s-%s-%d", rule, strings.ReplaceAll(e.a.Host, ".", "_"), len(e.out)+1), AssetTarget: e.a.Host,
		Title: title, Observation: obs, TestMethod: method, Evidence: evidence, Expected: expected, Actual: actual,
		SecurityImpact: impact, BusinessImplications: biz, Severity: sev, Confidence: conf, Category: cat,
		Standards: append([]string{}, standards...), Controls: controlsFor(rule), Recommendation: rec, Verification: verify,
		Limitations: "External single-vantage observation; edge (CDN) configuration may differ from origin.", Timestamp: e.now, Rule: rule,
	})
}

func (e *evaluator) findings() {
	a := e.a
	t := a.TLS
	if t == nil || t.Version == "" {
		ev := "no handshake"
		if t != nil {
			ev = t.VerifyError
		}
		e.add("TLS-HANDSHAKE-FAIL", "high", "security", "TLS handshake could not be completed",
			"The scanner could not complete a TLS 1.2/1.3 handshake with the target.", "TLS handshake (Go crypto/tls)", ev,
			"A successful TLS 1.2 or 1.3 handshake", ev, "Clients cannot establish a protected connection.", "Service may be unreachable or insecure for users.",
			"Verify the HTTPS listener, certificate and TLS configuration.", "Re-run the ProtocolX TLS Inspector.", model.ConfidenceMedium, "RFC 8446")
		return
	}
	leaf := scanner.Certificate{}
	if len(t.Chain) > 0 {
		leaf = t.Chain[0]
	}
	if !t.Verified {
		if leaf.DaysRemaining < 0 {
			e.add("CERT-EXPIRED", "high", "security", "Certificate has expired",
				"The leaf certificate's notAfter date is in the past.", "X.509 path validation against system roots", "notAfter="+leaf.NotAfter,
				"A currently valid certificate", "Expired "+fmt.Sprint(-leaf.DaysRemaining)+" days ago", "Browsers block the site; users may be trained to ignore warnings.",
				"Loss of availability and trust.", "Renew the certificate and automate renewal (ACME).", "Certificate Explorer shows daysRemaining > 0.", model.ConfidenceHigh, "RFC 5280")
		} else {
			e.add("CERT-INVALID", "high", "security", "Certificate failed validation",
				"The presented chain did not validate for the requested hostname.", "X.509 path validation with hostname check", t.VerifyError,
				"A chain to a trusted root, valid for "+a.Host, t.VerifyError, "Clients cannot authenticate the server; man-in-the-middle risk.",
				"Users see security warnings; integrations fail.", "Serve a certificate valid for the hostname including all intermediates.", "TLS Inspector reports verified=true.", model.ConfidenceHigh, "RFC 5280", "RFC 6125")
		}
	} else if leaf.DaysRemaining < 30 {
		sev := "low"
		if leaf.DaysRemaining < 14 {
			sev = "medium"
		}
		e.add("CERT-EXPIRING", sev, "security", "Certificate expires soon",
			fmt.Sprintf("The leaf certificate expires in %d days.", leaf.DaysRemaining), "Certificate validity inspection", "notAfter="+leaf.NotAfter,
			"At least 30 days of remaining validity or automated renewal", fmt.Sprintf("%d days", leaf.DaysRemaining),
			"An expired certificate would break HTTPS.", "Potential outage.", "Confirm automated renewal is working.", "Re-scan after renewal.", model.ConfidenceHigh, "RFC 5280")
	}
	if leaf.PublicKeyAlgorithm == "RSA" && leaf.PublicKeyBits != nil && *leaf.PublicKeyBits < 2048 {
		e.add("CERT-WEAK-KEY", "high", "security", "RSA key shorter than 2048 bits",
			"The certificate public key is too short.", "Certificate public key inspection", fmt.Sprintf("RSA-%d", *leaf.PublicKeyBits),
			"RSA ≥ 2048 bits or ECDSA P-256+", fmt.Sprintf("RSA-%d", *leaf.PublicKeyBits), "Key may be factorable.", "Authentication could be forged.",
			"Reissue with RSA-2048+ or ECDSA P-256.", "Certificate Explorer shows key size.", model.ConfidenceHigh, "NIST SP 800-52 Rev. 2")
	}
	if strings.Contains(leaf.SignatureAlgorithm, "SHA1") || strings.Contains(leaf.SignatureAlgorithm, "MD5") {
		e.add("CERT-WEAK-SIG", "high", "security", "Deprecated certificate signature algorithm",
			"The leaf certificate is signed with a deprecated hash.", "Certificate signature algorithm inspection", leaf.SignatureAlgorithm,
			"SHA-256 or stronger", leaf.SignatureAlgorithm, "Signature collisions may allow forgery.", "Clients increasingly reject such certificates.",
			"Reissue with a SHA-256+ signature.", "Certificate Explorer.", model.ConfidenceHigh, "RFC 5280")
	}
	var legacy []string
	tls13 := (*bool)(nil)
	for _, v := range t.SupportedVersions {
		if v.Supported == nil {
			continue
		}
		if (v.Version == "TLS 1.0" || v.Version == "TLS 1.1") && *v.Supported {
			legacy = append(legacy, v.Version)
		}
		if v.Version == "TLS 1.3" {
			tls13 = v.Supported
		}
	}
	if len(legacy) > 0 {
		e.add("TLS-LEGACY-VERSION", "medium", "security", "Obsolete TLS versions accepted",
			"The server completed handshakes using "+strings.Join(legacy, " and ")+".", "Version-pinned TLS handshakes (one per version)", strings.Join(legacy, ", ")+" handshake completed",
			"Only TLS 1.2 and TLS 1.3", "Accepts "+strings.Join(legacy, ", "), "Older protocol versions lack modern protections and are deprecated by RFC 8996.",
			"May conflict with security baselines and payment-card requirements.", "Disable TLS 1.0 and 1.1.", "TLS Inspector shows TLS 1.0/1.1 unsupported.", model.ConfidenceHigh, "RFC 8996", "NIST SP 800-52 Rev. 2")
	}
	if tls13 != nil && !*tls13 {
		e.add("TLS13-MISSING", "medium", "security", "TLS 1.3 not supported",
			"A TLS 1.3-only handshake was refused.", "Version-pinned TLS 1.3 handshake", "TLS 1.3 handshake refused",
			"TLS 1.3 supported", "Not supported", "Misses TLS 1.3's encrypted handshake and simpler, safer cipher suites.",
			"Blocks HTTP/3 (QUIC requires TLS 1.3) and hybrid PQ key exchange.", "Enable TLS 1.3.", "TLS Inspector.", model.ConfidenceHigh, "RFC 8446", "NIST SP 800-52 Rev. 2")
	}
	if t.Version == "TLS 1.2" && (strings.Contains(t.CipherSuite, "CBC") || strings.HasPrefix(t.CipherSuite, "TLS_RSA_")) {
		e.add("TLS-WEAK-CIPHER", "medium", "security", "Non-AEAD or static-RSA cipher suite negotiated",
			"The default handshake negotiated "+t.CipherSuite+".", "Default TLS handshake", t.CipherSuite,
			"ECDHE with an AEAD cipher (AES-GCM or ChaCha20-Poly1305)", t.CipherSuite, "No forward secrecy and/or legacy CBC construction.",
			"Weaker protection of data in transit.", "Prefer ECDHE+AEAD suites and TLS 1.3.", "TLS Inspector cipher suite.", model.ConfidenceHigh, "NIST SP 800-52 Rev. 2")
	}
	h := a.Headers
	if h.Observed {
		if !h.HSTS.Present {
			e.add("HSTS-MISSING", "medium", "security", "HTTP Strict Transport Security not set",
				"No Strict-Transport-Security header was returned.", "HTTPS GET response headers", "header absent",
				"Strict-Transport-Security with max-age ≥ 15552000", "absent", "First visits and typed URLs can be downgraded to HTTP by an active attacker.",
				"Session hijacking risk on hostile networks.", "Send Strict-Transport-Security: max-age=31536000; includeSubDomains.", "HTTP Inspector headers.", model.ConfidenceHigh, "RFC 6797")
		} else if h.HSTS.MaxAge != nil && *h.HSTS.MaxAge < 15552000 {
			e.add("HSTS-SHORT", "low", "security", "HSTS max-age shorter than 180 days",
				"HSTS is set with a short max-age.", "HTTPS GET response headers", fmt.Sprintf("max-age=%d", *h.HSTS.MaxAge),
				"max-age ≥ 15552000 (180 days)", fmt.Sprintf("%d", *h.HSTS.MaxAge), "Protection lapses quickly between visits.", "Reduced downgrade protection.",
				"Increase max-age to one year.", "HTTP Inspector.", model.ConfidenceHigh, "RFC 6797")
		}
		if !h.XContentTypeOptions {
			e.add("HEADER-NOSNIFF-MISSING", "low", "security", "X-Content-Type-Options: nosniff not set",
				"The response lacks X-Content-Type-Options: nosniff.", "HTTPS GET response headers", "absent", "nosniff", "absent",
				"Browsers may MIME-sniff content.", "Minor hardening gap.", "Add X-Content-Type-Options: nosniff.", "HTTP Inspector.", model.ConfidenceMedium)
		}
		if !h.CSP {
			e.add("HEADER-CSP-MISSING", "informational", "security", "No Content-Security-Policy on the probed URL",
				"The probed response had no CSP header (redirects commonly omit it).", "HTTPS GET response headers", "absent", "A CSP appropriate to the application", "absent",
				"Reduced defence-in-depth against injection.", "Context dependent.", "Define a CSP for HTML responses.", "HTTP Inspector on an HTML page.", model.ConfidenceLow)
		}
	}
	if !t.OCSPStapled {
		e.add("OCSP-NOT-STAPLED", "informational", "security", "OCSP response not stapled",
			"The server did not staple an OCSP response.", "TLS handshake", "no stapled response", "Optional: stapled OCSP", "none",
			"Clients may need to contact the CA for revocation status.", "Minor privacy/performance effect.", "Enable OCSP stapling if your CA still provides OCSP.", "TLS Inspector.", model.ConfidenceHigh)
	}
	if a.HTTP.H2.Status != "negotiated" && a.HTTP.H1.Status == "negotiated" {
		e.add("H2-MISSING", "informational", "modernisation", "HTTP/2 not negotiated",
			"ALPN h2 was not selected.", "TLS ALPN offer of h2 only", "negotiated "+deref(a.HTTP.H2.Negotiated),
			"HTTP/2 available", "not negotiated", "Not a vulnerability.", "Lower performance for multiplexed workloads.", "Enable HTTP/2.", "HTTP Inspector.", model.ConfidenceHigh, "RFC 9113")
	}
	switch a.HTTP.H3.State {
	case "failed":
		e.add("H3-ADVERTISED-FAILED", "low", "modernisation", "HTTP/3 advertised but not reachable",
			"HTTP/3 is advertised (Alt-Svc or HTTPS record) but a QUIC connection attempt failed.", "Genuine QUIC connection attempt (quic-go)", a.HTTP.H3.Error,
			"Advertised protocols are reachable", "QUIC attempt failed", "Not a vulnerability; clients fall back to HTTP/2.", "Wasted connection attempts and slower first loads for some users.",
			"Allow UDP/443 end to end or stop advertising h3.", "QUIC Inspector.", model.ConfidenceMedium, "RFC 9114", "RFC 7838")
	case "not_advertised":
		e.add("H3-NOT-AVAILABLE", "informational", "modernisation", "HTTP/3 not available",
			"No HTTP/3 advertisement and no successful QUIC connection.", "Alt-Svc/HTTPS RR inspection and QUIC attempt", "not advertised",
			"Optional: HTTP/3 over QUIC", "unavailable", "Not a vulnerability.", "May miss latency benefits on lossy/mobile networks.", "Consider enabling HTTP/3.", "QUIC Inspector.", model.ConfidenceMedium, "RFC 9114")
	}
	if a.PQ != nil && (a.PQ.State == "hybrid_not_negotiated" || a.PQ.State == "classical_confirmed") {
		e.add("PQ-NOT-NEGOTIATED", "informational", "modernisation", "Hybrid post-quantum key exchange not negotiated",
			"A hybrid ML-KEM key exchange was not negotiated.", "TLS 1.3 handshake offering only hybrid groups", a.PQ.Note,
			"Optional: X25519MLKEM768 or other hybrid group", deref(a.PQ.Negotiated), "Recorded traffic could be decrypted by a future cryptographically relevant quantum computer (harvest-now-decrypt-later).",
			"Long-lived confidential data may warrant earlier migration.", "Enable hybrid groups (e.g. X25519MLKEM768) in the TLS stack.", "TLS Inspector PQ section.", model.ConfidenceHigh, "IETF hybrid ECDHE-MLKEM for TLS 1.3")
	}
	if !a.ECH.ConfigPresent && a.DNS.Error == "" {
		e.add("ECH-NOT-PUBLISHED", "informational", "privacy", "No ECH configuration published",
			"HTTPS/SVCB records do not contain an ECH configuration.", "DNS HTTPS record lookup", "no ech parameter",
			"Optional: ECH configuration published", "absent", "The intended hostname is visible in plaintext SNI to on-path observers.",
			"Not a compliance failure; a privacy enhancement.", "If your provider supports ECH, enable it.", "DNS Security Centre.", model.ConfidenceMedium, "RFC 9849", "RFC 9848")
	}
}

func deref(s *string) string {
	if s == nil {
		return "—"
	}
	return *s
}

type crit struct {
	id, name string
	weight   float64
	frac     *float64 // nil = not assessed
	evidence string
}

func f(v float64) *float64 { return &v }

func score(cs []crit) scanner.Score {
	s := scanner.Score{MethodologyVersion: MethodologyVersion}
	var assessedW, pts float64
	for _, c := range cs {
		cr := scanner.Criterion{ID: c.id, Name: c.name, Weight: c.weight, MaxPoints: c.weight, Evidence: c.evidence}
		if c.frac != nil {
			p := c.weight * *c.frac
			cr.Points, cr.Assessed = &p, true
			assessedW += c.weight
			pts += p
		}
		s.Criteria = append(s.Criteria, cr)
	}
	s.Coverage = assessedW / 100
	switch {
	case s.Coverage >= 0.9:
		s.Confidence = model.ConfidenceHigh
	case s.Coverage >= 0.6:
		s.Confidence = model.ConfidenceMedium
	default:
		s.Confidence = model.ConfidenceLow
	}
	if s.Coverage >= 0.5 && assessedW > 0 {
		v := pts / assessedW * 100
		s.Value = &v
	}
	return s
}

func (e *evaluator) scoreA() scanner.Score {
	t := e.a.TLS
	h := e.a.Headers
	var tlsCfg, cert, crypto, hsts, support *float64
	ev := map[string]string{}
	if t != nil && t.Version != "" {
		known, ok := 0, 0.0
		for _, v := range t.SupportedVersions {
			if v.Supported == nil {
				continue
			}
			known++
			good := (v.Version == "TLS 1.3" || v.Version == "TLS 1.2") == *v.Supported
			if v.Version == "TLS 1.2" && !*v.Supported {
				good = true // TLS 1.3-only is fine
			}
			if good {
				ok++
			}
		}
		if known > 0 {
			tlsCfg = f(ok / float64(known))
			ev["tls"] = fmt.Sprintf("%v of %d tested versions configured as recommended", ok, known)
		}
		c := 0.0
		if t.Verified {
			c = 1
			if len(t.Chain) > 0 && t.Chain[0].DaysRemaining < 14 {
				c = 0.7
			}
		}
		cert = &c
		ev["cert"] = fmt.Sprintf("verified=%v", t.Verified)
		cr := 1.0
		if strings.Contains(t.CipherSuite, "CBC") || strings.HasPrefix(t.CipherSuite, "TLS_RSA_") {
			cr -= 0.5
		}
		if len(t.Chain) > 0 {
			l := t.Chain[0]
			if l.PublicKeyAlgorithm == "RSA" && l.PublicKeyBits != nil && *l.PublicKeyBits < 2048 {
				cr -= 0.5
			}
			if strings.Contains(l.SignatureAlgorithm, "SHA1") {
				cr -= 0.5
			}
		}
		crypto = f(max(cr, 0))
		ev["crypto"] = t.CipherSuite
	} else if t != nil {
		tlsCfg, cert, crypto = f(0), f(0), f(0)
	}
	if h.Observed {
		v := 0.0
		if h.HSTS.Present {
			v = 0.6
			if h.HSTS.MaxAge != nil && *h.HSTS.MaxAge >= 15552000 {
				v = 1
			}
		}
		hsts = &v
		ev["hsts"] = fmt.Sprintf("present=%v", h.HSTS.Present)
		n := 0.0
		for _, b := range []bool{h.XContentTypeOptions, h.XFrameOptions || h.CSP, h.ReferrerPolicy} {
			if b {
				n++
			}
		}
		support = f(n / 3)
		ev["support"] = fmt.Sprintf("%v of 3 supporting headers", n)
	}
	return score([]crit{
		{"tls_config", "TLS configuration", 30, tlsCfg, ev["tls"]},
		{"cert_validation", "Certificate validation", 25, cert, ev["cert"]},
		{"crypto", "Secure cryptographic configuration", 20, crypto, ev["crypto"]},
		{"https_enforcement", "HTTPS enforcement indicators", 15, hsts, ev["hsts"]},
		{"supporting", "Supporting security controls", 10, support, ev["support"]},
	})
}

func (e *evaluator) scoreB() scanner.Score {
	a := e.a
	var http, tlsm, h3, pq *float64
	if a.HTTP.H1.Status != "" {
		v := 0.0
		if a.HTTP.H2.Status == "negotiated" {
			v = 1
		} else if a.HTTP.H1.Status == "negotiated" {
			v = 0.3
		}
		http = &v
	}
	if a.TLS != nil {
		v := 0.0
		if a.TLS.Version == "TLS 1.3" {
			v = 1
		} else if a.TLS.Version == "TLS 1.2" {
			v = 0.5
		}
		tlsm = &v
	}
	switch a.HTTP.H3.State {
	case "negotiated":
		h3 = f(1)
	case "failed":
		h3 = f(0.2)
	case "not_advertised":
		h3 = f(0)
	}
	if a.PQ != nil {
		switch a.PQ.State {
		case "hybrid_confirmed":
			pq = f(1)
		case "hybrid_not_negotiated", "classical_confirmed":
			pq = f(0)
		}
	}
	return score([]crit{
		{"modern_http", "Modern HTTP protocol support", 30, http, "h2=" + a.HTTP.H2.Status},
		{"modern_tls", "Modern TLS capability", 25, tlsm, "negotiated " + tlsVersion(a)},
		{"quic_h3", "QUIC and HTTP/3 interoperability", 25, h3, "h3 state " + a.HTTP.H3.State},
		{"pq_tls", "Hybrid PQ-TLS capability", 20, pq, pqState(a)},
	})
}

func tlsVersion(a *scanner.Assessment) string {
	if a.TLS == nil {
		return "none"
	}
	return a.TLS.Version
}

func pqState(a *scanner.Assessment) string {
	if a.PQ == nil {
		return "not tested"
	}
	return a.PQ.State
}

func (e *evaluator) scoreC() scanner.Score {
	a := e.a
	var echv, tlsp, other *float64
	echEv := "not assessed"
	if a.DNS.Error == "" {
		switch a.ECH.State {
		case "valid":
			echv = f(0.6)
			echEv = "valid ECH configuration published; acceptance cannot be verified by an external scan (remaining 40% requires laboratory verification)"
		case "discovered", "invalid":
			echv = f(0.2)
			echEv = "ECH parameter present but not parseable/valid"
		default:
			echv = f(0)
			echEv = "no ECH configuration published"
		}
	}
	if a.TLS != nil && a.TLS.Version != "" {
		v := 0.0
		if a.TLS.Version == "TLS 1.3" {
			v = 1 // certificate and most handshake messages are encrypted
		}
		tlsp = &v
	}
	if a.Headers.Observed {
		n := 0.0
		if a.Headers.HSTS.Present && a.Headers.HSTS.IncludeSubDomains {
			n += 0.5
		}
		if len(a.DNS.HTTPS) > 0 {
			n += 0.5
		}
		other = &n
	}
	return score([]crit{
		{"ech", "ECH capability and verified negotiation", 35, echv, echEv},
		{"dns_transport", "Observed DNS transport protection", 25, nil, "depends on the client and its resolver, not on the assessed website; not attributed to the target"},
		{"tls_privacy", "TLS privacy configuration", 20, tlsp, "TLS 1.3 encrypts the certificate and most handshake messages"},
		{"metadata", "Other metadata protection indicators", 20, other, "HSTS includeSubDomains and HTTPS RR publication"},
	})
}

// Controls computes the control mapping status for an assessment.
func Controls(a *scanner.Assessment) []ControlStatus {
	byControl := map[string][]scanner.Finding{}
	for _, fd := range a.Findings {
		for _, c := range fd.Controls {
			byControl[c] = append(byControl[c], fd)
		}
	}
	var out []ControlStatus
	for _, fw := range Frameworks {
		for _, c := range fw.Controls {
			cs := ControlStatus{ControlID: c.ID, Framework: fw.Name, Title: c.Title, Findings: []string{}}
			fs := byControl[c.ID]
			relevant := false
			for _, m := range Mappings {
				for _, id := range m.Controls {
					if id == c.ID {
						relevant = true
					}
				}
			}
			worst := ""
			for _, fd := range fs {
				cs.Findings = append(cs.Findings, fd.ID)
				if rank(fd.Severity) > rank(worst) {
					worst = fd.Severity
				}
			}
			switch {
			case !relevant || a.TLS == nil:
				cs.Status = "not_assessed"
			case worst == "high" || worst == "critical" || worst == "medium":
				cs.Status = "gap"
			case worst == "low":
				cs.Status = "partial"
			default:
				cs.Status = "supported" // only informational or no findings among the observable checks
			}
			out = append(out, cs)
		}
	}
	return out
}

func rank(s string) int {
	return map[string]int{"": 0, "informational": 1, "low": 2, "medium": 3, "high": 4, "critical": 5}[s]
}

// Advice item.
type AdviceItem struct {
	Title     string `json:"title"`
	Rationale string `json:"rationale"`
	Effort    string `json:"effort"`
	Priority  int    `json:"priority"`
}

// AdvicePhase groups items.
type AdvicePhase struct {
	Name  string       `json:"name"`
	Items []AdviceItem `json:"items"`
}

// Advice builds a phased migration plan from findings.
func Advice(a *scanner.Assessment) []AdvicePhase {
	effort := map[string]string{"TLS-LEGACY-VERSION": "low", "TLS13-MISSING": "medium", "HSTS-MISSING": "low", "HSTS-SHORT": "low",
		"CERT-INVALID": "low", "CERT-EXPIRED": "low", "CERT-EXPIRING": "low", "TLS-WEAK-CIPHER": "low", "H3-ADVERTISED-FAILED": "medium",
		"H3-NOT-AVAILABLE": "medium", "PQ-NOT-NEGOTIATED": "medium", "ECH-NOT-PUBLISHED": "high", "H2-MISSING": "low",
		"HEADER-NOSNIFF-MISSING": "low", "HEADER-CSP-MISSING": "high", "OCSP-NOT-STAPLED": "low", "CERT-WEAK-KEY": "low", "CERT-WEAK-SIG": "low"}
	phases := []AdvicePhase{{Name: "1. Close security gaps"}, {Name: "2. Harden configuration"}, {Name: "3. Modernise protocols"}, {Name: "4. Improve network privacy"}}
	for _, fd := range a.Findings {
		item := AdviceItem{Title: fd.Recommendation, Rationale: fd.Title + ": " + fd.Observation, Effort: effort[fd.Rule], Priority: 6 - rank(fd.Severity)}
		if item.Effort == "" {
			item.Effort = "medium"
		}
		switch {
		case fd.Category == "security" && rank(fd.Severity) >= 3:
			phases[0].Items = append(phases[0].Items, item)
		case fd.Category == "security":
			phases[1].Items = append(phases[1].Items, item)
		case fd.Category == "modernisation":
			phases[2].Items = append(phases[2].Items, item)
		default:
			phases[3].Items = append(phases[3].Items, item)
		}
	}
	return phases
}
