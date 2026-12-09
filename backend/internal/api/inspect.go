package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"protocolx/internal/assess"
	"protocolx/internal/jobs"
	"protocolx/internal/model"
	"protocolx/internal/netsafe"
	"protocolx/internal/pki"
	"protocolx/internal/probe"
	"protocolx/internal/qlogx"
	"protocolx/internal/scanner"
	"protocolx/internal/store"
)

type targetReq struct {
	Target   string `json:"target"`
	Method   string `json:"method,omitempty"`
	Protocol string `json:"protocol,omitempty"`
}

func (s *Server) postScan(w http.ResponseWriter, r *http.Request) {
	var in targetReq
	if !decode(w, r, &in) {
		return
	}
	a, err := s.scan.Scan(r.Context(), in.Target)
	if err != nil {
		targetErr(w, err)
		return
	}
	a.ID = jobs.NewID()
	assess.Evaluate(a)
	if err := s.st.Put(r.Context(), store.Assessments, a.ID, false, a); err != nil {
		s.log.Warn("store assessment", "err", err)
	}
	writeJSON(w, 200, a)
}

func (s *Server) loadAssessment(w http.ResponseWriter, r *http.Request) (*scanner.Assessment, bool) {
	var a scanner.Assessment
	if err := s.st.Get(r.Context(), store.Assessments, r.PathValue("id"), &a); err != nil {
		writeErr(w, 404, "not_found", "assessment not found")
		return nil, false
	}
	return &a, true
}

func (s *Server) listAssessments(w http.ResponseWriter, r *http.Request) {
	recs, err := s.st.List(r.Context(), store.Assessments, 500)
	if err != nil {
		writeErr(w, 500, "internal", err.Error())
		return
	}
	out := []map[string]any{}
	for _, rec := range recs {
		var a scanner.Assessment
		if json.Unmarshal(rec.Doc, &a) != nil {
			continue
		}
		counts := map[string]int{}
		for _, f := range a.Findings {
			counts[f.Severity]++
		}
		nonInfo := len(a.Findings) - counts["informational"]
		tlsv := ""
		if a.TLS != nil {
			tlsv = a.TLS.Version
		}
		out = append(out, map[string]any{"id": a.ID, "target": a.Target, "host": a.Host, "startedAt": a.StartedAt,
			"tlsVersion": tlsv, "h2": a.HTTP.H2.Status, "http3": a.HTTP.H3.State, "ech": a.ECH.State, "pq": pqState(a.PQ),
			"findings": nonInfo, "findingCounts": counts, "scores": map[string]any{"transportSecurity": a.Scores.TransportSecurity.Value,
				"modernisation": a.Scores.Modernisation.Value, "privacy": a.Scores.Privacy.Value}, "demo": rec.Demo})
	}
	writeJSON(w, 200, out)
}

func pqState(p *scanner.PQReport) string {
	if p == nil {
		return "unavailable"
	}
	return p.State
}

func (s *Server) getAssessment(w http.ResponseWriter, r *http.Request) {
	if a, ok := s.loadAssessment(w, r); ok {
		writeJSON(w, 200, a)
	}
}

func (s *Server) exportAssessment(w http.ResponseWriter, r *http.Request) {
	a, ok := s.loadAssessment(w, r)
	if !ok {
		return
	}
	name := "protocolx-" + strings.ReplaceAll(a.Host, ".", "_")
	switch r.URL.Query().Get("format") {
	case "risklattice":
		w.Header().Set("Content-Disposition", `attachment; filename="`+name+`-grc.json"`)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(assess.JSON(assess.ToRiskLattice(a)))
	case "markdown":
		w.Header().Set("Content-Disposition", `attachment; filename="`+name+`.md"`)
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		_, _ = w.Write([]byte(assess.Markdown(a)))
	case "csv":
		w.Header().Set("Content-Disposition", `attachment; filename="`+name+`-findings.csv"`)
		w.Header().Set("Content-Type", "text/csv")
		_, _ = w.Write(assess.CSV(a))
	default:
		w.Header().Set("Content-Disposition", `attachment; filename="`+name+`.json"`)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(assess.JSON(a))
	}
}

func (s *Server) assessmentControls(w http.ResponseWriter, r *http.Request) {
	if a, ok := s.loadAssessment(w, r); ok {
		writeJSON(w, 200, assess.Controls(a))
	}
}

func (s *Server) assessmentAdvice(w http.ResponseWriter, r *http.Request) {
	if a, ok := s.loadAssessment(w, r); ok {
		writeJSON(w, 200, map[string]any{"phases": assess.Advice(a)})
	}
}

// parse resolves a public target (or reports lab:* targets).
func (s *Server) parse(w http.ResponseWriter, raw string) (*netsafe.Target, bool) {
	t, err := netsafe.ParseTarget(raw)
	if err != nil {
		targetErr(w, err)
		return nil, false
	}
	return t, true
}

func isLab(t string) bool { return strings.HasPrefix(strings.TrimSpace(t), "lab:") }

func (s *Server) inspectTLS(w http.ResponseWriter, r *http.Request) {
	var in targetReq
	if !decode(w, r, &in) {
		return
	}
	t, ok := s.parse(w, in.Target)
	if !ok {
		return
	}
	if _, err := s.guard.Resolve(r.Context(), t.Host); err != nil {
		targetErr(w, err)
		return
	}
	writeJSON(w, 200, s.scan.TLS(r.Context(), t))
}

func (s *Server) inspectCerts(w http.ResponseWriter, r *http.Request) {
	var in targetReq
	if !decode(w, r, &in) {
		return
	}
	t, ok := s.parse(w, in.Target)
	if !ok {
		return
	}
	if _, err := s.guard.Resolve(r.Context(), t.Host); err != nil {
		targetErr(w, err)
		return
	}
	rep := s.scan.TLS(r.Context(), t)
	writeJSON(w, 200, map[string]any{"chain": rep.Chain, "verified": rep.Verified, "verifyError": rep.VerifyError,
		"ocspStapled": rep.OCSPStapled, "sctCount": rep.SCTCount,
		"limitations": []string{"Revocation (CRL/OCSP) is not checked; only stapling presence is reported.", "SCT count includes TLS-extension and embedded SCTs; SCT signatures are not verified."}})
}

func (s *Server) inspectPQ(w http.ResponseWriter, r *http.Request) {
	var in targetReq
	if !decode(w, r, &in) {
		return
	}
	t, ok := s.parse(w, in.Target)
	if !ok {
		return
	}
	if _, err := s.guard.Resolve(r.Context(), t.Host); err != nil {
		targetErr(w, err)
		return
	}
	writeJSON(w, 200, s.scan.PQ(r.Context(), t))
}

var sensitive = map[string]bool{"set-cookie": true, "authorization": true, "cookie": true, "proxy-authorization": true, "x-api-key": true, "x-amz-security-token": true}

func redactHeaders(h http.Header) map[string]string {
	out := map[string]string{}
	for k, v := range h {
		lk := strings.ToLower(k)
		val := strings.Join(v, ", ")
		if sensitive[lk] {
			val = "[redacted]"
		}
		if len(val) > 500 {
			val = val[:500] + "…"
		}
		out[k] = val
	}
	return out
}

func redactURL(u *url.URL) string {
	c := *u
	q := c.Query()
	for k := range q {
		lk := strings.ToLower(k)
		if strings.Contains(lk, "token") || strings.Contains(lk, "key") || strings.Contains(lk, "secret") || strings.Contains(lk, "session") || strings.Contains(lk, "password") || lk == "sig" || lk == "signature" {
			q.Set(k, "[redacted]")
		}
	}
	c.RawQuery = q.Encode()
	return c.String()
}

func (s *Server) inspectHTTP(w http.ResponseWriter, r *http.Request) {
	var in targetReq
	if !decode(w, r, &in) {
		return
	}
	method := strings.ToUpper(in.Method)
	if method == "" {
		method = "GET"
	}
	if method != "GET" && method != "HEAD" {
		writeErr(w, 400, "invalid_input", "only GET and HEAD are permitted")
		return
	}
	proto := in.Protocol
	if proto == "" || proto == "auto" {
		proto = "h2"
	}
	if proto != "h1" && proto != "h2" && proto != "h3" {
		writeErr(w, 400, "invalid_input", "protocol must be auto, h1, h2 or h3")
		return
	}
	var opts probe.Options
	var cur string
	if isLab(in.Target) {
		if s.bench == nil {
			writeErr(w, 409, "capability_unavailable", "lab endpoint disabled")
			return
		}
		opts = probe.Options{RootCAs: s.pki.Pool, ServerName: pki.LabHost, DialAddr: s.bench.TCPAddr}
		cur = s.bench.URL(pki.LabHost) + "/payload?bytes=2048"
	} else {
		t, ok := s.parse(w, in.Target)
		if !ok {
			return
		}
		opts = probe.Options{Guard: s.guard}
		cur = t.URL.String()
	}
	opts.Protocol, opts.Reuse = proto, true
	c, err := probe.New(opts)
	if err != nil {
		writeErr(w, 400, "invalid_input", err.Error())
		return
	}
	defer c.Close()
	var redirects []map[string]any
	var smp probe.Sample
	for hop := 0; hop < 6; hop++ {
		smp = c.Do(r.Context(), method, cur, 2<<20)
		if smp.StatusCode < 300 || smp.StatusCode >= 400 || smp.Header.Get("Location") == "" || isLab(in.Target) {
			break
		}
		base, _ := url.Parse(cur)
		next, err := base.Parse(smp.Header.Get("Location"))
		if err != nil {
			break
		}
		nt, err := netsafe.ParseTarget(next.String()) // every redirect hop is re-validated
		if err != nil {
			redirects = append(redirects, map[string]any{"from": redactURL(base), "to": next.String(), "status": smp.StatusCode, "blocked": err.Error()})
			break
		}
		redirects = append(redirects, map[string]any{"from": redactURL(base), "to": redactURL(nt.URL), "status": smp.StatusCode})
		cur = nt.URL.String()
	}
	u, _ := url.Parse(cur)
	var protoOut *string
	if smp.Negotiated != "" {
		protoOut = &smp.Negotiated
	}
	var code *int
	if smp.StatusCode != 0 {
		code = &smp.StatusCode
	}
	var alt *string
	if a := smp.Header.Get("Alt-Svc"); a != "" {
		alt = &a
	}
	var compressed *string
	if ce := smp.Header.Get("Content-Encoding"); ce != "" {
		compressed = &ce
	}
	var size *int64
	if smp.Negotiated != "" {
		size = &smp.Bytes
	}
	writeJSON(w, 200, map[string]any{"url": redactURL(u), "protocol": protoOut, "requestedProtocol": proto, "method": method,
		"statusCode": code, "responseHeaders": redactHeaders(smp.Header), "sizeBytes": size, "compressed": compressed,
		"reused": smp.Reused, "redirects": nonNil(redirects), "altSvc": alt, "error": smp.Error,
		"requestHeaders": map[string]string{"User-Agent": "ProtocolX/1 (+open-source protocol laboratory)", "Accept-Encoding": "(none: compression disabled for accurate sizes)"},
		"timing":         map[string]any{"dnsMs": nil, "connectMs": smp.ConnectMs, "tlsMs": smp.TLSMs, "ttfbMs": smp.TTFBMs, "totalMs": smp.TotalMs}})
}

func (s *Server) inspectQUIC(w http.ResponseWriter, r *http.Request) {
	var in targetReq
	if !decode(w, r, &in) {
		return
	}
	ql := qlogx.NewCollector()
	opts := probe.Options{Protocol: "h3", Qlog: ql, Timeout: 10 * time.Second}
	var u, target string
	if isLab(in.Target) {
		if s.bench == nil {
			writeErr(w, 409, "capability_unavailable", "lab endpoint disabled")
			return
		}
		opts.RootCAs, opts.ServerName, opts.DialAddr = s.pki.Pool, pki.LabHost, s.bench.TCPAddr
		u, target = s.bench.URL(pki.LabHost)+"/payload?bytes=4096", "lab:h3"
	} else {
		t, ok := s.parse(w, in.Target)
		if !ok {
			return
		}
		if _, err := s.guard.Resolve(r.Context(), t.Host); err != nil {
			targetErr(w, err)
			return
		}
		opts.Guard = s.guard
		u, target = t.URL.String(), t.Host
	}
	c, err := probe.New(opts)
	if err != nil {
		writeErr(w, 400, "invalid_input", err.Error())
		return
	}
	smp := c.Do(r.Context(), "GET", u, 256<<10)
	c.Close()
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	out := map[string]any{"target": target, "attempted": true, "negotiated": smp.Negotiated == "HTTP/3.0", "version": nil, "alpn": nil,
		"handshakeMs": smp.ConnectMs, "events": []model.ProtocolEvent{}, "transportParameters": nil, "packetsSent": nil,
		"packetsReceived": nil, "packetsLost": nil, "minRttMs": nil, "smoothedRttMs": nil, "closeReason": nil, "error": smp.Error,
		"limitations": []string{"Values come from the ProtocolX client's own qlog (endpoint telemetry), not from passive observation.",
			"Server-side transport state, congestion control and stream scheduling of the target are not visible.",
			"One connection from one vantage point; UDP filtering on the scanner network can cause failure."}}
	for _, tr := range ql.Wait(ctx) {
		evs, sum, err := qlogx.Parse(tr.Data, "client")
		if err != nil {
			continue
		}
		if len(evs) > 600 {
			evs = evs[:600]
		}
		out["events"] = evs
		if sum.Version != "" {
			out["version"] = sum.Version
		}
		if sum.ALPN != "" {
			out["alpn"] = sum.ALPN
		}
		out["transportParameters"] = sum.TransportParameters
		out["packetsSent"], out["packetsReceived"], out["packetsLost"] = sum.PacketsSent, sum.PacketsReceived, sum.PacketsLost
		out["minRttMs"], out["smoothedRttMs"] = sum.MinRTTMs, sum.SmoothedRTTMs
		out["retry"], out["versionNegotiation"] = sum.Retry, sum.VersionNegotiation
		if sum.CloseReason != "" {
			out["closeReason"] = sum.CloseReason
		}
		break
	}
	writeJSON(w, 200, out)
}

func (s *Server) inspectFallback(w http.ResponseWriter, r *http.Request) {
	var in targetReq
	if !decode(w, r, &in) {
		return
	}
	t, ok := s.parse(w, in.Target)
	if !ok {
		return
	}
	if _, err := s.guard.Resolve(r.Context(), t.Host); err != nil {
		targetErr(w, err)
		return
	}
	do := func(p string) probe.Sample {
		c, err := probe.New(probe.Options{Protocol: p, Guard: s.guard, StrictALPN: true, Timeout: 10 * time.Second})
		if err != nil {
			return probe.Sample{Error: err.Error()}
		}
		defer c.Close()
		return c.Do(r.Context(), "GET", t.URL.String(), 64<<10)
	}
	h2 := do("h2")
	alt := h2.Header.Get("Alt-Svc")
	advertised := strings.Contains(alt, "h3")
	h3 := do("h3")
	h1 := do("h1")
	step := func(req string, offered *string, attempted string, smp probe.Sample, evidence string) map[string]any {
		var neg *string
		res := "failed"
		var reason *string
		if smp.Negotiated != "" {
			n := smp.Negotiated
			neg = &n
			res = "success"
			if !probe.NegotiatedMatches(attempted, n) {
				res = "fallback"
			}
		}
		if smp.Error != "" {
			e := smp.Error
			reason = &e
		}
		return map[string]any{"requested": req, "offered": offered, "attempted": attempted, "negotiated": neg, "result": res, "reason": reason, "evidence": evidence}
	}
	var offered *string
	if alt != "" {
		offered = &alt
	}
	h2alpn, h1alpn := "ALPN h2", "ALPN http/1.1"
	steps := []map[string]any{
		step("HTTP/3", offered, "h3", h3, "genuine QUIC connection attempt to UDP/"+t.Port),
		step("HTTP/2", &h2alpn, "h2", h2, "TLS ALPN offer of h2 only"),
		step("HTTP/1.1", &h1alpn, "h1", h1, "TLS ALPN offer of http/1.1 only"),
	}
	summary := ""
	var tips []string
	switch {
	case h3.OK:
		summary = "HTTP/3 negotiated directly; no fallback needed."
	case advertised && h2.OK:
		summary = "HTTP/3 is advertised but the QUIC attempt failed; a browser would fall back to HTTP/2. This is a compatibility fallback, not evidence of a downgrade attack."
		tips = append(tips, "Check that UDP/"+t.Port+" is allowed end to end (firewalls, load balancers).", "Confirm the advertised Alt-Svc port matches a listening QUIC endpoint.", "Re-test from another network: the scanner's network may block UDP.")
	case !advertised && h2.OK:
		summary = "HTTP/3 is not advertised; clients use HTTP/2."
		tips = append(tips, "Enable HTTP/3 and advertise it with Alt-Svc and/or an HTTPS DNS record if desired.")
	case h1.OK:
		summary = "Only HTTP/1.1 was negotiated."
		tips = append(tips, "Enable HTTP/2 (ALPN h2) on the TLS terminator.")
	default:
		summary = "No protocol could be negotiated from this vantage point."
		tips = append(tips, "Verify the HTTPS listener and certificate with the TLS Inspector.")
	}
	writeJSON(w, 200, map[string]any{"target": t.Host, "steps": steps, "summary": summary, "troubleshooting": tipsOrEmpty(tips), "advertised": advertised})
}

func tipsOrEmpty(t []string) []string {
	if t == nil {
		return []string{}
	}
	return t
}

var _ = fmt.Sprint
