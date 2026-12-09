package assess

import (
	"strings"
	"testing"

	"protocolx/internal/scanner"
)

func b(v bool) *bool { return &v }
func i(v int) *int   { return &v }

func good() *scanner.Assessment {
	g := "X25519MLKEM768"
	return &scanner.Assessment{Host: "example.org",
		DNS: scanner.DNSReport{},
		TLS: &scanner.TLSReport{Version: "TLS 1.3", CipherSuite: "TLS_AES_128_GCM_SHA256", Verified: true, Group: &g, GroupIsHybridPQ: true,
			Chain:             []scanner.Certificate{{DaysRemaining: 80, PublicKeyAlgorithm: "ECDSA", SignatureAlgorithm: "ECDSA-SHA256"}},
			SupportedVersions: []scanner.VersionSupport{{Version: "TLS 1.3", Supported: b(true)}, {Version: "TLS 1.2", Supported: b(true)}, {Version: "TLS 1.1", Supported: b(false)}, {Version: "TLS 1.0", Supported: b(false)}},
			OCSPStapled:       true},
		HTTP: scanner.HTTPSet{H1: scanner.HTTPProbe{Status: "negotiated"}, H2: scanner.HTTPProbe{Status: "negotiated"}, H3: scanner.HTTP3Probe{State: "negotiated"}},
		Headers: scanner.SecurityHeaders{Observed: true, HSTS: scanner.HSTS{Present: true, MaxAge: i(31536000), IncludeSubDomains: true},
			XContentTypeOptions: true, CSP: true, ReferrerPolicy: true},
		ECH: scanner.ECHDiscovery{State: "valid", ConfigPresent: true},
		PQ:  &scanner.PQReport{State: "hybrid_confirmed"},
	}
}

func TestGoodConfigHasNoSecurityFindings(t *testing.T) {
	a := good()
	Evaluate(a)
	for _, f := range a.Findings {
		if f.Category == "security" && f.Severity != "informational" {
			t.Fatalf("unexpected finding %s", f.Rule)
		}
	}
	if v := a.Scores.TransportSecurity.Value; v == nil || *v != 100 {
		t.Fatalf("transport score %v", v)
	}
	if v := a.Scores.Modernisation.Value; v == nil || *v != 100 {
		t.Fatalf("modernisation %v", v)
	}
	p := a.Scores.Privacy
	if p.Coverage != 0.75 || p.Criteria[1].Assessed {
		t.Fatal("DNS transport must be unassessed for an external website")
	}
	if *p.Value >= 100 {
		t.Fatal("unverified ECH acceptance must not earn full points")
	}
}

func TestLegacyAndMissingFeatures(t *testing.T) {
	a := good()
	a.TLS.SupportedVersions[3].Supported = b(true)
	a.Headers.HSTS = scanner.HSTS{}
	a.HTTP.H3 = scanner.HTTP3Probe{State: "not_advertised"}
	a.ECH = scanner.ECHDiscovery{State: "not_discovered"}
	Evaluate(a)
	rules := map[string]scanner.Finding{}
	for _, f := range a.Findings {
		rules[f.Rule] = f
	}
	if rules["TLS-LEGACY-VERSION"].Severity != "medium" || rules["HSTS-MISSING"].Severity != "medium" {
		t.Fatalf("missing expected findings: %v", rules)
	}
	if rules["H3-NOT-AVAILABLE"].Severity != "informational" || rules["ECH-NOT-PUBLISHED"].Severity != "informational" {
		t.Fatal("absence of H3/ECH must be informational, not a vulnerability")
	}
	for _, f := range a.Findings {
		if f.Severity == "critical" {
			t.Fatal("no critical findings expected")
		}
	}
	cs := Controls(a)
	gap := false
	for _, c := range cs {
		if c.ControlID == "SP800-52r2:3.1" && c.Status == "gap" {
			gap = true
		}
	}
	if !gap {
		t.Fatal("legacy TLS should mark SP 800-52 3.1 as gap")
	}
	if md := Markdown(a); !strings.Contains(md, "Obsolete TLS versions") {
		t.Fatal("markdown report missing finding")
	}
}

func TestUnknownNotFavourable(t *testing.T) {
	a := &scanner.Assessment{Host: "x.example", TLS: nil}
	Evaluate(a)
	if a.Scores.TransportSecurity.Value != nil {
		t.Fatal("no evidence must not produce a score")
	}
}
