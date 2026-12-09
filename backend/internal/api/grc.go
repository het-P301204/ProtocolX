package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"

	"protocolx/internal/assess"
	"protocolx/internal/dnsx"
	"protocolx/internal/scanner"
	"protocolx/internal/store"
)

func (s *Server) dnsResolvers(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, dnsx.Public)
}

func (s *Server) dnsQuery(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name      string `json:"name"`
		Type      string `json:"type"`
		Transport string `json:"transport"`
		Resolver  string `json:"resolver"`
		DNSSEC    *bool  `json:"dnssec,omitempty"`
	}
	if !decode(w, r, &in) {
		return
	}
	res, ok := dnsx.Find(dnsx.Public, in.Resolver)
	if !ok {
		writeErr(w, 400, "invalid_input", "resolver must be one of the approved resolvers")
		return
	}
	if s.cfg.Profile == "demo" && !s.guard.AllowHosts[strings.ToLower(strings.TrimSuffix(in.Name, "."))] {
		writeErr(w, 403, "blocked_target", "the demonstration profile only queries its fixed demonstration names")
		return
	}
	dnssec := in.DNSSEC == nil || *in.DNSSEC
	out, err := dnsx.Query(r.Context(), res, in.Name, in.Type, in.Transport, dnssec)
	if err != nil {
		writeErr(w, 400, "invalid_input", err.Error())
		return
	}
	resp := map[string]any{"answers": out.Answers, "rcode": out.Rcode, "ad": out.AD, "durationMs": out.DurationMs, "sizeBytes": out.SizeBytes,
		"transport": out.Transport, "resolver": out.Resolver, "dnssec": out.DNSSEC}
	if out.Answers == nil {
		resp["answers"] = []dnsx.Answer{}
	}
	if strings.EqualFold(in.Type, "HTTPS") || strings.EqualFold(in.Type, "SVCB") {
		recs := dnsx.ParseSVCB(out.Msg)
		var echInfo []map[string]any
		for _, rec := range recs {
			echInfo = append(echInfo, map[string]any{"priority": rec.Priority, "target": rec.Target, "alpn": rec.ALPN, "hasECH": rec.HasECH,
				"echConfigBytes": rec.ECHConfigBytes, "echConfigs": rec.ECHConfigs, "ipv4hint": rec.IPv4Hint, "ipv6hint": rec.IPv6Hint, "port": rec.Port})
		}
		resp["svcb"] = nonNil(echInfo)
		resp["echNote"] = "ECH discovery in DNS is separate from ECH acceptance in TLS; use the ECH Privacy Lab for negotiation evidence."
	}
	writeJSON(w, 200, resp)
}

func (s *Server) dnsCompare(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name     string `json:"name"`
		Type     string `json:"type"`
		Resolver string `json:"resolver"`
	}
	if !decode(w, r, &in) {
		return
	}
	res, ok := dnsx.Find(dnsx.Public, in.Resolver)
	if !ok {
		writeErr(w, 400, "invalid_input", "resolver must be one of the approved resolvers")
		return
	}
	if in.Type == "" {
		in.Type = "A"
	}
	if s.cfg.Profile == "demo" && !s.guard.AllowHosts[strings.ToLower(in.Name)] {
		writeErr(w, 403, "blocked_target", "the demonstration profile only queries its fixed demonstration names")
		return
	}
	writeJSON(w, 200, map[string]any{"results": dnsx.Compare(r.Context(), res, in.Name, in.Type),
		"notes": []string{"Each transport opens a fresh connection, so encrypted transports include their handshake cost.",
			"Resolver caching affects absolute timings; the first query may populate the cache for later ones."}})
}

func (s *Server) controls(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{"frameworks": assess.Frameworks, "mappings": assess.Mappings,
		"disclaimer": "Mappings indicate the potential relevance of technical observations. They are not compliance determinations and do not reproduce standard text."})
}

var domainRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)+$`)

func (s *Server) configGenerate(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Server string `json:"server"`
		HTTP3  bool   `json:"http3"`
		HSTS   bool   `json:"hsts"`
		ECH    bool   `json:"ech"`
		PQ     bool   `json:"pq"`
		Domain string `json:"domain"`
	}
	if !decode(w, r, &in) {
		return
	}
	d := strings.ToLower(strings.TrimSpace(in.Domain))
	if d == "" {
		d = "example.org"
	}
	if !domainRe.MatchString(d) {
		writeErr(w, 400, "invalid_input", "domain must be a hostname")
		return
	}
	var b strings.Builder
	var notes []string
	switch in.Server {
	case "caddy":
		fmt.Fprintf(&b, "{\n")
		if !in.HTTP3 {
			b.WriteString("\tservers {\n\t\tprotocols h1 h2\n\t}\n")
		} else {
			b.WriteString("\tservers {\n\t\tprotocols h1 h2 h3\n\t}\n")
		}
		if in.ECH {
			fmt.Fprintf(&b, "\t# ECH: Caddy generates ECH keys for the outer (public) name and publishes\n\t# HTTPS records through a DNS provider module. Replace the placeholder.\n\tdns <provider-module> <credentials>\n\tech ech.%s\n", d)
			notes = append(notes, "Caddy ECH support needs a DNS provider module to publish the ECH configuration in HTTPS records and a Caddy release with ECH support; verify the directive with `caddy validate` for your version.")
		}
		b.WriteString("}\n\n")
		fmt.Fprintf(&b, "%s {\n\ttls {\n\t\tprotocols tls1.2 tls1.3\n", d)
		if in.PQ {
			b.WriteString("\t\tcurves x25519mlkem768 x25519 secp256r1\n")
			notes = append(notes, "Hybrid X25519MLKEM768 is the default in Caddy builds using Go 1.24+; listing curves only pins the order.")
		}
		b.WriteString("\t}\n")
		if in.HSTS {
			b.WriteString("\theader Strict-Transport-Security \"max-age=31536000; includeSubDomains\"\n")
		}
		b.WriteString("\theader X-Content-Type-Options nosniff\n\theader Referrer-Policy strict-origin-when-cross-origin\n\treverse_proxy localhost:8080\n}\n")
	case "nginx":
		fmt.Fprintf(&b, "server {\n    listen 443 ssl;\n    listen [::]:443 ssl;\n")
		if in.HTTP3 {
			b.WriteString("    listen 443 quic reuseport;\n    listen [::]:443 quic reuseport;\n")
		}
		fmt.Fprintf(&b, "    http2 on;\n    server_name %s;\n\n    ssl_certificate     /etc/ssl/%s/fullchain.pem;\n    ssl_certificate_key /etc/ssl/%s/privkey.pem;\n    ssl_protocols TLSv1.2 TLSv1.3;\n    ssl_prefer_server_ciphers off;\n", d, d, d)
		if in.PQ {
			b.WriteString("    ssl_ecdh_curve X25519MLKEM768:X25519:prime256v1;\n")
			notes = append(notes, "X25519MLKEM768 in nginx requires linking against OpenSSL 3.5+ (or another TLS library exposing the group).")
		}
		if in.HTTP3 {
			b.WriteString("    add_header Alt-Svc 'h3=\":443\"; ma=86400' always;\n")
			notes = append(notes, "Open UDP/443 in every firewall and load balancer; otherwise browsers try HTTP/3 and fall back.")
		}
		if in.HSTS {
			b.WriteString("    add_header Strict-Transport-Security \"max-age=31536000; includeSubDomains\" always;\n")
		}
		b.WriteString("    add_header X-Content-Type-Options nosniff always;\n\n    location / {\n        proxy_pass http://127.0.0.1:8080;\n    }\n}\n")
		if in.ECH {
			notes = append(notes, "Mainline nginx does not ship server-side ECH; terminate ECH at a provider or server that supports it and publish the ECH config in an HTTPS DNS record.")
		}
	default:
		writeErr(w, 400, "invalid_input", "server must be caddy or nginx")
		return
	}
	notes = append(notes, "Generated templates are starting points; test them in staging and re-assess with ProtocolX.")
	writeJSON(w, 200, map[string]any{"config": b.String(), "notes": notes})
}

func (s *Server) observatory(w http.ResponseWriter, r *http.Request) {
	recs, _ := s.st.List(r.Context(), store.Assessments, 2000)
	byVer := map[string]int{}
	var h3, ech, pq, t13 int
	hosts := map[string]bool{}
	demo := false
	for _, rec := range recs {
		var a scanner.Assessment
		if json.Unmarshal(rec.Doc, &a) != nil || hosts[a.Host] {
			continue
		}
		demo = demo || rec.Demo
		hosts[a.Host] = true // latest assessment per host
		if a.HTTP.H3.State == "negotiated" {
			h3++
		}
		if a.ECH.ConfigPresent {
			ech++
		}
		if a.PQ != nil && a.PQ.State == "hybrid_confirmed" {
			pq++
		}
		if a.TLS != nil {
			byVer[a.TLS.Version]++
			if a.TLS.Version == "TLS 1.3" {
				t13++
			}
		}
	}
	n := len(hosts)
	pct := func(x int) any {
		if n == 0 {
			return nil
		}
		return float64(x) / float64(n) * 100
	}
	writeJSON(w, 200, map[string]any{"total": n, "http3Pct": pct(h3), "echPct": pct(ech), "pqPct": pct(pq), "tls13Pct": pct(t13), "byVersion": byVer,
		"demo": demo, "note": "Aggregated only from endpoints assessed on this ProtocolX instance; not a representative Internet survey."})
}

func (s *Server) reports(w http.ResponseWriter, r *http.Request) {
	out := []map[string]any{}
	ass, _ := s.st.List(r.Context(), store.Assessments, 200)
	for _, rec := range ass {
		var a struct {
			ID   string `json:"id"`
			Host string `json:"host"`
		}
		if json.Unmarshal(rec.Doc, &a) == nil {
			out = append(out, map[string]any{"id": a.ID, "kind": "assessment", "target": a.Host, "createdAt": rec.CreatedAt, "demo": rec.Demo,
				"formats": []string{"json", "markdown", "csv", "risklattice"}, "baseUrl": "/api/assessments/" + a.ID + "/export"})
		}
	}
	bs, _ := s.st.List(r.Context(), store.Bench, 200)
	for _, rec := range bs {
		out = append(out, map[string]any{"id": rec.ID, "kind": "benchmark", "target": "lab endpoint", "createdAt": rec.CreatedAt, "demo": rec.Demo,
			"formats": []string{"json", "csv"}, "baseUrl": "/api/bench/" + rec.ID + "/export"})
	}
	ss, _ := s.st.List(r.Context(), store.Sessions, 200)
	for _, rec := range ss {
		out = append(out, map[string]any{"id": rec.ID, "kind": "handshake-trace", "target": "lab endpoint", "createdAt": rec.CreatedAt, "demo": rec.Demo,
			"formats": []string{"json"}, "baseUrl": "/api/sessions/" + rec.ID + "/trace"})
	}
	writeJSON(w, 200, out)
}
