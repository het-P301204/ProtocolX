package api

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"sync"
	"time"

	"protocolx/internal/dnsx"
	"protocolx/internal/jobs"
	"protocolx/internal/model"
	"protocolx/internal/pki"
	"protocolx/internal/probe"
	"protocolx/internal/scanner"
	"protocolx/internal/store"
)

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	db := s.st.Kind()
	if db == "postgres" {
		if err := s.st.Ping(r.Context()); err != nil {
			db = "down"
		} else {
			db = "up"
		}
	}
	writeJSON(w, 200, map[string]any{"status": "ok", "version": Version, "profile": s.cfg.Profile, "db": db,
		"uptimeSec": int(time.Since(s.started).Seconds())})
}

func capItem(id, name string, st model.CapabilityStatus, detail, req string) model.Capability {
	return model.Capability{ID: id, Name: name, Status: st, Detail: detail, Requirement: req, CheckedAt: time.Now().UTC()}
}

var (
	startupMu   sync.Mutex
	startupOnce = map[string]model.Capability{}
)

func (s *Server) refreshCaps(ctx context.Context) []model.Capability {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	var items []model.Capability
	items = append(items, capItem("api", "API", model.CapAvailable, "protocolx-api "+Version+" ("+s.cfg.Profile+" profile)", ""))
	switch s.st.Kind() {
	case "postgres":
		if err := s.st.Ping(ctx); err != nil {
			items = append(items, capItem("database", "Database", model.CapUnavailable, "PostgreSQL unreachable: "+err.Error(), "Check PX_DATABASE_URL"))
		} else {
			items = append(items, capItem("database", "Database", model.CapAvailable, "PostgreSQL connected", ""))
		}
	default:
		items = append(items, capItem("database", "Database", model.CapDegraded, "In-memory store: results are lost on restart", "Set PX_DATABASE_URL to use PostgreSQL"))
	}
	if s.bench != nil {
		c, _ := probe.New(probe.Options{Protocol: "h3", RootCAs: s.pki.Pool, ServerName: pki.LabHost, DialAddr: s.bench.TCPAddr})
		smp := c.Do(ctx, "GET", s.bench.URL(pki.LabHost)+"/echo-proto", 1024)
		c.Close()
		if smp.OK {
			items = append(items, capItem("quic", "QUIC", model.CapAvailable, "quic-go loopback handshake completed ("+fmtMs(smp.ConnectMs)+")", ""),
				capItem("http3", "HTTP/3", model.CapAvailable, "HTTP/3 request over QUIC to the local lab endpoint negotiated "+smp.Negotiated, ""))
		} else {
			items = append(items, capItem("quic", "QUIC", model.CapUnavailable, "loopback QUIC handshake failed: "+smp.Error, "UDP sockets must be permitted"),
				capItem("http3", "HTTP/3", model.CapUnavailable, "depends on QUIC", ""))
		}
		conn, err := tls.Dial("tcp", s.bench.TCPAddr, &tls.Config{ServerName: pki.LabHost, RootCAs: s.pki.Pool, CurvePreferences: []tls.CurveID{tls.X25519MLKEM768}})
		if err == nil && conn.ConnectionState().CurveID == tls.X25519MLKEM768 {
			items = append(items, capItem("pq_tls", "Hybrid PQ-TLS", model.CapAvailable, "X25519MLKEM768 negotiated on loopback (Go crypto/tls); also SecP256r1MLKEM768, SecP384r1MLKEM1024", ""))
		} else {
			items = append(items, capItem("pq_tls", "Hybrid PQ-TLS", model.CapUnavailable, fmt.Sprint("hybrid handshake failed: ", err), "Go 1.26+"))
		}
		if conn != nil {
			conn.Close()
		}
	} else {
		items = append(items, capItem("quic", "QUIC", model.CapUnavailable, "local lab endpoints are disabled in the demo profile", ""),
			capItem("http3", "HTTP/3", model.CapUnavailable, "local lab endpoints are disabled in the demo profile", ""),
			capItem("pq_tls", "Hybrid PQ-TLS", model.CapUnknown, "not probed in the demo profile", ""))
	}
	if s.echLab != nil {
		if res, err := s.echLab.Run(ctx, "ech", ""); err == nil && res.ECHAccepted {
			items = append(items, capItem("ech", "Encrypted Client Hello", model.CapAvailable, "ECH accepted by the lab server and verified via ConnectionState.ECHAccepted on both endpoints", ""))
		} else {
			items = append(items, capItem("ech", "Encrypted Client Hello", model.CapUnavailable, fmt.Sprint("lab ECH handshake not accepted: ", err), "Go 1.24+ crypto/tls"))
		}
	} else {
		items = append(items, capItem("ech", "Encrypted Client Hello", model.CapUnavailable, "ECH lab disabled in the demo profile", ""))
	}
	startupMu.Lock()
	if c, ok := startupOnce["udp"]; ok {
		items = append(items, c, startupOnce["doq"])
	} else {
		r, _ := dnsx.Find(dnsx.Public, "cloudflare")
		var udp model.Capability
		if _, err := dnsx.Query(ctx, r, "example.com", "A", "udp", false); err == nil {
			udp = capItem("udp", "Outbound UDP", model.CapAvailable, "UDP DNS query to 1.1.1.1 succeeded; public HTTP/3 scanning can reach UDP/443", "")
		} else {
			udp = capItem("udp", "Outbound UDP", model.CapUnavailable, "UDP query to 1.1.1.1 failed: "+err.Error(), "Allow outbound UDP for HTTP/3 assessments")
		}
		ag, _ := dnsx.Find(dnsx.Public, "adguard")
		var doq model.Capability
		if _, err := dnsx.Query(ctx, ag, "example.com", "A", "doq", false); err == nil {
			doq = capItem("doq", "DNS over QUIC", model.CapAvailable, "RFC 9250 query to an approved DoQ resolver succeeded", "")
		} else {
			doq = capItem("doq", "DNS over QUIC", model.CapDegraded, "DoQ client implemented, but the test query failed: "+err.Error(), "Outbound UDP/853")
		}
		startupOnce["udp"], startupOnce["doq"] = udp, doq
		items = append(items, udp, doq)
	}
	startupMu.Unlock()
	items = append(items, capItem("dnssec", "DNSSEC status", model.CapAvailable, "Evaluated via the AD bit of approved validating resolvers (not local validation)", ""))
	if s.wt != nil {
		items = append(items, capItem("webtransport", "WebTransport", model.CapAvailable, "WebTransport over HTTP/3 echo endpoint at "+s.wt.URL, "Browser with WebTransport support"))
	} else {
		items = append(items, capItem("webtransport", "WebTransport", model.CapUnavailable, "endpoint not running", "Set PX_WT_ADDR and expose the UDP port"))
	}
	labIDs := []string{"netns", "netem", "pcap", "tcp_cc", "lab_binaries"}
	if s.lab != nil {
		lc, err := s.lab.Capabilities(ctx)
		if err != nil {
			items = append(items, capItem("lab_worker", "Laboratory worker", model.CapUnavailable, "worker unreachable: "+err.Error(), "Start the 'lab' compose profile"))
			for _, id := range labIDs {
				items = append(items, capItem(id, id, model.CapUnknown, "lab worker unreachable", ""))
			}
		} else {
			hasWorker := false
			for _, c := range lc {
				if c.ID == "lab_worker" {
					hasWorker = true
				}
			}
			if !hasWorker {
				items = append(items, capItem("lab_worker", "Laboratory worker", model.CapAvailable, "reachable at "+s.lab.URL, ""))
			}
			items = append(items, lc...)
		}
	} else {
		req := "Full Laboratory profile on Linux (docker compose --profile lab up); see docs/LAB.md"
		items = append(items, capItem("lab_worker", "Laboratory worker", model.CapUnavailable, "not configured in the "+s.cfg.Profile+" profile", req))
		names := map[string]string{"netns": "Network namespaces", "netem": "Traffic control (tc netem)", "pcap": "Packet capture", "tcp_cc": "TCP congestion control selection", "lab_binaries": "Lab binaries"}
		for _, id := range labIDs {
			items = append(items, capItem(id, names[id], model.CapUnavailable, "requires the laboratory worker", req))
		}
	}
	s.capsMu.Lock()
	s.caps, s.capsAt = items, time.Now()
	s.capsMu.Unlock()
	return items
}

func fmtMs(v *float64) string {
	if v == nil {
		return "—"
	}
	return fmt.Sprintf("%.1f ms", *v)
}

func (s *Server) currentCaps(ctx context.Context) []model.Capability {
	s.capsMu.Lock()
	caps, at := s.caps, s.capsAt
	s.capsMu.Unlock()
	if caps == nil || time.Since(at) > 60*time.Second {
		return s.refreshCaps(ctx)
	}
	return caps
}

func (s *Server) capStatus(ctx context.Context, id string) model.CapabilityStatus {
	for _, c := range s.currentCaps(ctx) {
		if c.ID == id {
			return c.Status
		}
	}
	return model.CapUnknown
}

func (s *Server) capabilities(w http.ResponseWriter, r *http.Request) {
	caps := s.currentCaps(r.Context())
	lw := map[string]any{"reachable": false, "workers": 0}
	for _, c := range caps {
		if c.ID == "lab_worker" && c.Status == model.CapAvailable {
			lw = map[string]any{"reachable": true, "url": "internal", "workers": 1}
		}
	}
	writeJSON(w, 200, map[string]any{"profile": s.cfg.Profile, "items": caps, "labWorker": lw})
}

func (s *Server) listJobs(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, s.jobs.List()) }

func (s *Server) getJob(w http.ResponseWriter, r *http.Request) {
	j, ok := s.jobs.Get(r.PathValue("id"))
	if !ok {
		writeErr(w, 404, "not_found", "job not found")
		return
	}
	writeJSON(w, 200, j)
}

func (s *Server) cancelJob(w http.ResponseWriter, r *http.Request) {
	j, ok := s.jobs.Cancel(r.PathValue("id"))
	if !ok {
		writeErr(w, 404, "not_found", "job not found")
		return
	}
	writeJSON(w, 200, j)
}

func (s *Server) jobEvents(w http.ResponseWriter, r *http.Request) {
	hist, ch, unsub, ok := s.jobs.Subscribe(r.PathValue("id"))
	if !ok {
		writeErr(w, 404, "not_found", "job not found")
		return
	}
	defer unsub()
	fl, _ := w.(http.Flusher)
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(200)
	send := func(ev jobs.Event) {
		b, _ := json.Marshal(ev.Data)
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", ev.Type, b)
		if fl != nil {
			fl.Flush()
		}
	}
	for _, ev := range hist {
		send(ev)
	}
	ping := time.NewTicker(15 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case ev, ok := <-ch:
			if !ok {
				return
			}
			send(ev)
		case <-ping.C:
			fmt.Fprint(w, ": keep-alive\n\n")
			if fl != nil {
				fl.Flush()
			}
		}
	}
}

func (s *Server) getSettings(w http.ResponseWriter, r *http.Request) {
	s.setMu.Lock()
	defer s.setMu.Unlock()
	writeJSON(w, 200, s.settings)
}

func (s *Server) putSettings(w http.ResponseWriter, r *http.Request) {
	var in Settings
	if !decode(w, r, &in) {
		return
	}
	if _, ok := dnsx.Find(dnsx.Public, in.DefaultResolver); !ok {
		in.DefaultResolver = "cloudflare"
	}
	if in.Theme != "light" && in.Theme != "dark" {
		in.Theme = "system"
	}
	s.setMu.Lock()
	prev := s.settings.DemoData
	s.settings = in
	s.setMu.Unlock()
	if in.DemoData && !prev {
		if _, err := s.seedSamples(r.Context()); err != nil {
			writeErr(w, 500, "internal", err.Error())
			return
		}
	} else if !in.DemoData && prev && s.cfg.Profile != "demo" {
		_, _ = s.st.DeleteDemo(r.Context())
	}
	writeJSON(w, 200, in)
}

// ---- dashboard ----

type benchSummary struct {
	ID        string    `json:"id"`
	StartedAt time.Time `json:"startedAt"`
	Protocols []struct {
		Protocol string      `json:"protocol"`
		Samples  int         `json:"samples"`
		Success  int         `json:"success"`
		Total    model.Stats `json:"total"`
	} `json:"protocols"`
}

func (s *Server) dashboard(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	out := map[string]any{}
	kpis := map[string]any{}
	demo := false
	ass, _ := s.st.List(ctx, store.Assessments, 500)
	adoption := map[string]int{"http1": 0, "http2": 0, "http3": 0, "total": len(ass)}
	findingsN := 0
	var recentFindings []scanner.Finding
	negotiation := map[[2]string]int{}
	h3 := 0
	for _, rec := range ass {
		demo = demo || rec.Demo
		var a scanner.Assessment
		if json.Unmarshal(rec.Doc, &a) != nil {
			continue
		}
		if a.HTTP.H1.Status == "negotiated" {
			adoption["http1"]++
		}
		if a.HTTP.H2.Status == "negotiated" {
			adoption["http2"]++
		}
		if a.HTTP.H3.State == "negotiated" {
			adoption["http3"]++
			h3++
		}
		for _, p := range []struct {
			req string
			neg *string
		}{{"HTTP/2", a.HTTP.H2.Negotiated}, {"HTTP/3", a.HTTP.H3.Negotiated}} {
			n := "failed"
			if p.neg != nil {
				n = *p.neg
			}
			negotiation[[2]string{p.req, n}]++
		}
		for _, f := range a.Findings {
			if f.Severity == "informational" {
				continue
			}
			findingsN++
			if len(recentFindings) < 8 {
				recentFindings = append(recentFindings, f)
			}
		}
	}
	benches, _ := s.st.List(ctx, store.Bench, 200)
	var trend []map[string]any
	var summaries []map[string]any
	var medSum float64
	medN := 0
	for i := len(benches) - 1; i >= 0; i-- {
		rec := benches[i]
		demo = demo || rec.Demo
		var b benchSummary
		if json.Unmarshal(rec.Doc, &b) != nil {
			continue
		}
		var ps []map[string]any
		for _, p := range b.Protocols {
			sr := 0.0
			if p.Samples > 0 {
				sr = float64(p.Success) / float64(p.Samples)
			}
			ps = append(ps, map[string]any{"protocol": p.Protocol, "medianMs": p.Total.Median, "successRate": sr})
			if p.Total.Median != nil {
				trend = append(trend, map[string]any{"at": b.StartedAt, "ms": *p.Total.Median, "protocol": p.Protocol})
				medSum += *p.Total.Median
				medN++
			}
		}
		summaries = append(summaries, map[string]any{"id": b.ID, "at": b.StartedAt, "protocols": ps})
	}
	if len(summaries) > 10 {
		summaries = summaries[len(summaries)-10:]
	}
	sessions, _ := s.st.List(ctx, store.Sessions, 500)
	quicN := 0
	for _, rec := range sessions {
		var ss struct {
			Mode string `json:"mode"`
		}
		if json.Unmarshal(rec.Doc, &ss) == nil && (ss.Mode == "h3" || ss.Mode == "h3-resumed") {
			quicN++
		}
	}
	migs, _ := s.st.List(ctx, store.Migration, 500)
	quicN += len(migs)
	quicN += h3
	echs, _ := s.st.List(ctx, store.ECH, 500)
	echRes := map[string]int{"accepted": 0, "rejected": 0, "notOffered": 0, "inconclusive": 0}
	for _, rec := range echs {
		var e struct {
			ECHAccepted bool     `json:"echAccepted"`
			ECHOffered  bool     `json:"echOffered"`
			States      []string `json:"states"`
		}
		if json.Unmarshal(rec.Doc, &e) != nil {
			continue
		}
		switch {
		case e.ECHAccepted:
			echRes["accepted"]++
		case e.ECHOffered:
			echRes["rejected"]++
		case len(e.States) > 0 && e.States[0] == "Assessment inconclusive":
			echRes["inconclusive"]++
		default:
			echRes["notOffered"]++
		}
	}
	kpis["assessments"] = len(ass)
	kpis["http3Endpoints"] = h3
	kpis["quicConnections"] = quicN
	kpis["benchmarks"] = len(benches)
	if medN > 0 {
		kpis["avgLatencyMs"] = medSum / float64(medN)
	} else {
		kpis["avgLatencyMs"] = nil
	}
	kpis["echSessions"] = echRes["accepted"]
	kpis["findings"] = findingsN
	kpis["labStatus"] = s.capStatus(ctx, "lab_worker")
	var neg []map[string]any
	for k, v := range negotiation {
		neg = append(neg, map[string]any{"requested": k[0], "negotiated": k[1], "count": v})
	}
	sort.Slice(neg, func(i, j int) bool {
		return fmt.Sprint(neg[i]["requested"], neg[i]["negotiated"]) < fmt.Sprint(neg[j]["requested"], neg[j]["negotiated"])
	})
	all := s.jobs.List()
	var running, recent []jobs.Job
	for _, j := range all {
		if j.Status == "running" {
			running = append(running, j)
		} else if len(recent) < 8 {
			recent = append(recent, j)
		}
	}
	out["kpis"] = kpis
	out["adoption"] = adoption
	out["latencyTrend"] = nonNil(trend)
	out["benchmarkSummary"] = nonNil(summaries)
	out["recentFindings"] = nonNilF(recentFindings)
	out["recentExperiments"] = nonNilJ(recent)
	out["runningJobs"] = nonNilJ(running)
	out["echResults"] = echRes
	out["negotiation"] = nonNil(neg)
	out["demo"] = demo
	writeJSON(w, 200, out)
}

func nonNil(v []map[string]any) []map[string]any {
	if v == nil {
		return []map[string]any{}
	}
	return v
}
func nonNilF(v []scanner.Finding) []scanner.Finding {
	if v == nil {
		return []scanner.Finding{}
	}
	return v
}
func nonNilJ(v []jobs.Job) []jobs.Job {
	if v == nil {
		return []jobs.Job{}
	}
	return v
}
