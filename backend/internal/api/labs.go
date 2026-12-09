package api

import (
	"context"
	"crypto/tls"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"protocolx/internal/bench"
	"protocolx/internal/echlab"
	"protocolx/internal/handshake"
	"protocolx/internal/jobs"
	"protocolx/internal/lab/spec"
	"protocolx/internal/migrate"
	"protocolx/internal/model"
	"protocolx/internal/observer"
	"protocolx/internal/packets"
	"protocolx/internal/pki"
	"protocolx/internal/probe"
	"protocolx/internal/store"
)

func (s *Server) labProfiles(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, spec.Profiles())
}

func withID(raw json.RawMessage, id string) map[string]any {
	m := map[string]any{}
	_ = json.Unmarshal(raw, &m)
	m["id"] = id
	return m
}

// labEvents maps worker NDJSON lines onto job SSE events.
func labEvents(rep jobs.Reporter) func(map[string]any) {
	return func(m map[string]any) {
		t, _ := m["type"].(string)
		delete(m, "type")
		switch t {
		case "progress":
			if p, ok := m["progress"].(float64); ok {
				rep.Progress(p)
			}
		case "metric":
			rep.Emit("metric", m)
		case "sample":
			rep.Emit("metric", sampleMetric(m))
		case "event":
			rep.Emit("log", map[string]any{"message": "protocol event", "event": m["event"]})
		default:
			rep.Emit("log", m)
		}
	}
}

func sampleMetric(m map[string]any) map[string]any {
	ok, _ := m["ok"].(bool)
	out := map[string]any{"t": m["t"], "latencyMs": m["totalMs"], "ttfbMs": m["ttfbMs"], "protocol": m["protocol"], "ok": ok,
		"throughputBps": nil, "activeConns": nil}
	return out
}

func (s *Server) profileImpairment(id string, im model.Impairment) (model.Impairment, error) {
	if id == "" {
		return im, nil
	}
	p, ok := spec.ProfileByID(id)
	if !ok {
		return im, fmt.Errorf("unknown profile %q", id)
	}
	return p.Impairment, nil
}

func validation(w http.ResponseWriter, err error) {
	var ve *spec.ValidationError
	if errors.As(err, &ve) {
		writeJSON(w, 400, map[string]any{"error": map[string]any{"code": "invalid_input", "message": strings.Join(ve.Problems, "; "), "problems": ve.Problems}})
		return
	}
	writeErr(w, 400, "invalid_input", err.Error())
}

// ---- Network Simulation Lab (Full Lab only) ----

func (s *Server) postExperiment(w http.ResponseWriter, r *http.Request) {
	var req spec.NetSimRequest
	if !decode(w, r, &req) {
		return
	}
	if !s.labOnly(w) {
		return
	}
	if err := req.Validate(); err != nil {
		validation(w, err)
		return
	}
	job, err := s.jobs.Start("netsim", req, time.Duration(req.Workload.DurationSec+120)*time.Second, func(ctx context.Context, rep jobs.Reporter) (string, error) {
		raw, err := s.lab.Run(ctx, "netsim", req, labEvents(rep))
		if err != nil {
			return "", err
		}
		id := jobs.NewID()
		return id, s.st.Put(context.Background(), store.NetSim, id, false, withID(raw, id))
	})
	if err != nil {
		writeErr(w, 429, "rate_limited", err.Error())
		return
	}
	writeJSON(w, 202, job)
}

// ---- HTTP/3 Benchmark Lab ----

func (s *Server) postBench(w http.ResponseWriter, r *http.Request) {
	var req bench.Request
	if !decode(w, r, &req) {
		return
	}
	notes, err := req.Normalize()
	if err != nil {
		writeErr(w, 400, "invalid_input", err.Error())
		return
	}
	if !s.notDemo(w) {
		return
	}
	if req.ProfileID != "" {
		if !s.labOnly(w) {
			return
		}
		im, err := s.profileImpairment(req.ProfileID, model.Impairment{})
		if err != nil {
			writeErr(w, 400, "invalid_input", err.Error())
			return
		}
		lr := spec.BenchRequest{Scenario: req.Scenario, Iterations: req.Iterations, Warmup: req.Warmup, Concurrency: req.Concurrency,
			PayloadBytes: req.PayloadBytes, ReuseConnections: req.ReuseConnections, ProfileID: req.ProfileID, Impairment: im, Order: req.Order}
		for _, p := range req.Protocols {
			lr.Protocols = append(lr.Protocols, spec.Protocol(p))
		}
		if err := lr.Validate(); err != nil {
			validation(w, err)
			return
		}
		job, err := s.jobs.Start("benchmark", req, 15*time.Minute, func(ctx context.Context, rep jobs.Reporter) (string, error) {
			raw, err := s.lab.Run(ctx, "bench", lr, labEvents(rep))
			if err != nil {
				return "", err
			}
			id := jobs.NewID()
			return id, s.st.Put(context.Background(), store.Bench, id, false, withID(raw, id))
		})
		if err != nil {
			writeErr(w, 429, "rate_limited", err.Error())
			return
		}
		writeJSON(w, 202, job)
		return
	}
	if s.bench == nil {
		writeErr(w, 409, "capability_unavailable", "local benchmark endpoint unavailable")
		return
	}
	job, err := s.jobs.Start("benchmark", req, 10*time.Minute, func(ctx context.Context, rep jobs.Reporter) (string, error) {
		total := float64(req.Iterations * len(req.Protocols))
		done := 0.0
		start := time.Now()
		completed, failed := map[string]int{}, map[string]int{}
		var mmu sync.Mutex // bench calls the callback from concurrent workers
		res, err := bench.Run(ctx, req, bench.Target{BaseURL: s.bench.URL(pki.LabHost), ServerName: pki.LabHost, DialAddr: s.bench.TCPAddr,
			Base: probe.Options{RootCAs: s.pki.Pool}}, bench.Env(s.cfg.Profile, "loopback", nil), func(smp probe.Sample) {
			mmu.Lock()
			defer mmu.Unlock()
			done++
			if smp.OK {
				completed[smp.Protocol]++
			} else {
				failed[smp.Protocol]++
			}
			var tp *float64
			if smp.TotalMs != nil && *smp.TotalMs > 0 {
				tp = model.F(float64(smp.Bytes*8) / (*smp.TotalMs / 1000))
			}
			rep.Emit("metric", map[string]any{"t": float64(time.Since(start).Microseconds()) / 1000, "protocol": smp.Protocol, "ok": smp.OK,
				"latencyMs": smp.TotalMs, "ttfbMs": smp.TTFBMs, "throughputBps": tp, "negotiated": smp.Negotiated, "activeConns": req.Concurrency, "i": smp.I,
				"completed": completed[smp.Protocol], "failed": failed[smp.Protocol]})
			if int(done)%5 == 0 {
				rep.Progress(done / total)
			}
		})
		if err != nil {
			return "", err
		}
		res.ID = jobs.NewID()
		res.Notes = append(notes, res.Notes...)
		res.Notes = append(res.Notes, "network: loopback in-process endpoint (no impairment). Use a network profile in the Full Lab for impaired conditions.")
		return res.ID, s.st.Put(context.Background(), store.Bench, res.ID, false, res)
	})
	if err != nil {
		writeErr(w, 429, "rate_limited", err.Error())
		return
	}
	writeJSON(w, 202, job)
}

func (s *Server) exportBench(w http.ResponseWriter, r *http.Request) {
	var res bench.Result
	if err := s.st.Get(r.Context(), store.Bench, r.PathValue("id"), &res); err != nil {
		writeErr(w, 404, "not_found", "benchmark not found")
		return
	}
	if r.URL.Query().Get("format") == "csv" {
		w.Header().Set("Content-Type", "text/csv")
		w.Header().Set("Content-Disposition", `attachment; filename="protocolx-bench-`+res.ID+`.csv"`)
		cw := csv.NewWriter(w)
		_ = cw.Write([]string{"protocol", "i", "ok", "ttfb_ms", "total_ms"})
		for _, p := range res.Protocols {
			for _, x := range p.Raw {
				_ = cw.Write([]string{p.Protocol, strconv.Itoa(x.I), strconv.FormatBool(x.OK), f2s(x.TTFBMs), f2s(x.TotalMs)})
			}
		}
		cw.Flush()
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", `attachment; filename="protocolx-bench-`+res.ID+`.json"`)
	_ = json.NewEncoder(w).Encode(res)
}

func f2s(v *float64) string {
	if v == nil {
		return ""
	}
	return strconv.FormatFloat(*v, 'f', 3, 64)
}

// ---- Live Handshake Visualizer ----

func (s *Server) postHandshake(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Mode    string `json:"mode"`
		Profile string `json:"profile,omitempty"`
	}
	if !decode(w, r, &in) {
		return
	}
	valid := false
	for _, m := range handshake.Modes {
		valid = valid || m == in.Mode
	}
	if !valid {
		writeErr(w, 400, "invalid_input", "mode must be one of "+strings.Join(handshake.Modes, ", "))
		return
	}
	if !s.notDemo(w) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	if in.Profile != "" {
		if !s.labOnly(w) {
			return
		}
		im, err := s.profileImpairment(in.Profile, model.Impairment{})
		if err != nil {
			writeErr(w, 400, "invalid_input", err.Error())
			return
		}
		raw, err := s.lab.Run(ctx, "handshake", spec.HandshakeRequest{Mode: in.Mode, ProfileID: in.Profile, Impairment: im, Capture: true}, nil)
		if err != nil {
			writeErr(w, 502, "internal", err.Error())
			return
		}
		var lr struct {
			Session map[string]any `json:"session"`
			Capture *struct {
				Events []model.ProtocolEvent `json:"events"`
			} `json:"capture"`
			Notes []string `json:"notes"`
		}
		if json.Unmarshal(raw, &lr) != nil || lr.Session == nil {
			writeErr(w, 502, "internal", "lab worker returned no session")
			return
		}
		id := jobs.NewID()
		lr.Session["id"] = id
		if lr.Capture != nil {
			lr.Session["pcapEvents"] = lr.Capture.Events
		}
		lr.Session["labProfile"] = in.Profile
		_ = s.st.Put(r.Context(), store.Sessions, id, false, lr.Session)
		writeJSON(w, 200, lr.Session)
		return
	}
	sess, err := handshake.Capture(ctx, in.Mode, s.hsTarget)
	if err != nil {
		writeErr(w, 502, "internal", err.Error())
		return
	}
	sess.ID = jobs.NewID()
	_ = s.st.Put(r.Context(), store.Sessions, sess.ID, false, sess)
	_ = s.st.Put(r.Context(), "traces", sess.ID, false, map[string]any{"id": sess.ID, "mode": sess.Mode, "events": sess.Events, "rawTraces": sess.Trace})
	writeJSON(w, 200, sess)
}

func (s *Server) sessionTrace(w http.ResponseWriter, r *http.Request) {
	var doc json.RawMessage
	id := r.PathValue("id")
	if err := s.st.Get(r.Context(), "traces", id, &doc); err != nil {
		if err := s.st.Get(r.Context(), store.Sessions, id, &doc); err != nil {
			writeErr(w, 404, "not_found", "session not found")
			return
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", `attachment; filename="protocolx-trace-`+id+`.json"`)
	_, _ = w.Write(doc)
}

// ---- ECH Privacy Lab ----

func (s *Server) postECH(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Mode         string `json:"mode"`
		DNSTransport string `json:"dnsTransport,omitempty"`
	}
	if !decode(w, r, &in) {
		return
	}
	if !s.notDemo(w) {
		return
	}
	if s.echLab == nil {
		writeErr(w, 409, "capability_unavailable", "ECH lab unavailable")
		return
	}
	res, err := s.echLab.Run(r.Context(), in.Mode, in.DNSTransport)
	if err != nil && res == nil {
		writeErr(w, 400, "invalid_input", err.Error())
		return
	}
	res.ID = jobs.NewID()
	_ = s.st.Put(r.Context(), store.ECH, res.ID, false, res)
	writeJSON(w, 200, res)
}

func (s *Server) observerMatrix(w http.ResponseWriter, r *http.Request) {
	var in observer.Request
	if !decode(w, r, &in) {
		return
	}
	switch in.DNS {
	case "", "plain", "doh", "dot", "doq":
	default:
		writeErr(w, 400, "invalid_input", "dns must be plain, doh, dot or doq")
		return
	}
	var lab []observer.LabObservation
	if in.EvidenceSessionID != "" {
		var res echlab.Result
		if err := s.st.Get(r.Context(), store.ECH, in.EvidenceSessionID, &res); err == nil {
			matches := (res.ECHAccepted == in.ECH) && ((res.DNSTransport == "plain") == (in.DNS == "plain" || in.DNS == "")) && in.HTTPS && !in.HTTP3
			if matches {
				for _, o := range res.Observations {
					lab = append(lab, observer.LabObservation{Field: o.Field, Visibility: o.Visibility, Note: o.Explanation})
				}
			}
		}
	}
	writeJSON(w, 200, observer.Build(in, lab))
}

// ---- Connection Migration Lab ----

func (s *Server) postMigration(w http.ResponseWriter, r *http.Request) {
	var in spec.MigrationRequest
	if !decode(w, r, &in) {
		return
	}
	if in.PathSwitchAfterMs == 0 {
		in.PathSwitchAfterMs = 1000
	}
	if err := in.Validate(); err != nil {
		validation(w, err)
		return
	}
	if !s.notDemo(w) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	if s.lab != nil {
		raw, err := s.lab.Run(ctx, "migration", in, nil)
		if err != nil {
			writeErr(w, 502, "internal", err.Error())
			return
		}
		id := jobs.NewID()
		doc := withID(raw, id)
		_ = s.st.Put(r.Context(), store.Migration, id, false, doc)
		writeJSON(w, 200, doc)
		return
	}
	if s.migSrv == nil {
		writeErr(w, 409, "capability_unavailable", "migration lab unavailable")
		return
	}
	sw := time.Duration(in.PathSwitchAfterMs) * time.Millisecond
	res, err := migrate.RunQUIC(ctx, migrate.Options{ServerAddr: s.migSrv.Addr, ServerName: pki.LabHost, RootCAs: s.pki.Pool,
		LocalA: "127.0.0.1:0", LocalB: "127.0.0.1:0", SwitchAfter: sw, TotalTime: sw + 2*time.Second, ServerSeen: s.migSrv.Seen})
	if err != nil {
		writeErr(w, 502, "internal", err.Error())
		return
	}
	res.Notes = append(res.Notes, "Core profile: path A and path B are two UDP sockets on loopback (different source ports), so the path change is a real client address change but not separate networks. The Full Lab uses separate veth networks and takes path A's link down.")
	if s.bench != nil {
		res.TCPComparison, _ = migrate.RunTCP(ctx, s.bench.TCPAddr, &tls.Config{ServerName: pki.LabHost, RootCAs: s.pki.Pool})
	}
	res.ID = jobs.NewID()
	_ = s.st.Put(r.Context(), store.Migration, res.ID, false, res)
	writeJSON(w, 200, res)
}

// ---- Congestion Control Lab (Full Lab only) ----

func (s *Server) postCongestion(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Protocol    string `json:"protocol"`
		Algorithm   string `json:"algorithm"`
		Profile     string `json:"profile"`
		DurationSec int    `json:"durationSec,omitempty"`
	}
	if !decode(w, r, &in) {
		return
	}
	im, err := s.profileImpairment(in.Profile, model.Impairment{})
	if err != nil {
		writeErr(w, 400, "invalid_input", err.Error())
		return
	}
	req := spec.CongestionRequest{Protocol: in.Protocol, Algorithm: in.Algorithm, ProfileID: in.Profile, Impairment: im, DurationSec: in.DurationSec}
	if err := req.Validate(); err != nil {
		validation(w, err)
		return
	}
	if !s.labOnly(w) {
		return
	}
	job, err := s.jobs.Start("congestion", req, 5*time.Minute, func(ctx context.Context, rep jobs.Reporter) (string, error) {
		raw, err := s.lab.Run(ctx, "congestion", req, labEvents(rep))
		if err != nil {
			return "", err
		}
		id := jobs.NewID()
		return id, s.st.Put(context.Background(), store.Congestion, id, false, withID(raw, id))
	})
	if err != nil {
		writeErr(w, 429, "rate_limited", err.Error())
		return
	}
	writeJSON(w, 202, job)
}

// ---- WebTransport ----

func (s *Server) wtInfo(w http.ResponseWriter, r *http.Request) {
	if s.wt == nil {
		writeJSON(w, 200, map[string]any{"available": false, "url": nil, "certHashSHA256": nil, "reason": "WebTransport endpoint is not running in this profile"})
		return
	}
	writeJSON(w, 200, map[string]any{"available": true, "url": s.wt.URL, "certHashSHA256": hex.EncodeToString(s.wt.CertHex), "sessions": s.wt.Sessions.Load(),
		"note": "The browser trusts this endpoint only through serverCertificateHashes (13-day ECDSA lab certificate); no system trust store is modified."})
}

// ---- Packet Explorer ----

func (s *Server) uploadPackets(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, packets.MaxUpload+1<<20)
	f, hdr, err := r.FormFile("file")
	if err != nil {
		writeErr(w, 400, "invalid_input", "multipart field 'file' required (max 25 MiB): "+err.Error())
		return
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, packets.MaxUpload+1))
	if err != nil {
		writeErr(w, 400, "invalid_input", err.Error())
		return
	}
	c, err := packets.Parse(r.Context(), hdr.Filename, data)
	if err != nil {
		writeErr(w, 400, "invalid_input", err.Error())
		return
	}
	c.ID = jobs.NewID()
	s.capMu.Lock()
	s.captures[c.ID] = c
	s.capOrder = append(s.capOrder, c.ID)
	if len(s.capOrder) > 20 { // keep memory bounded; captures are never persisted
		delete(s.captures, s.capOrder[0])
		s.capOrder = s.capOrder[1:]
	}
	s.capMu.Unlock()
	writeJSON(w, 200, c)
}

func (s *Server) getPackets(w http.ResponseWriter, r *http.Request) {
	s.capMu.Lock()
	c, ok := s.captures[r.PathValue("id")]
	s.capMu.Unlock()
	if !ok {
		writeErr(w, 404, "not_found", "capture not found (uploads are kept in memory only)")
		return
	}
	q := r.URL.Query()
	atoi := func(k string) int { n, _ := strconv.Atoi(q.Get(k)); return n }
	total, rows := c.Query(packets.Filter{Proto: q.Get("proto"), Src: q.Get("src"), Dst: q.Get("dst"), MinSize: atoi("minSize"),
		MaxSize: atoi("maxSize"), Offset: atoi("offset"), Limit: atoi("limit")})
	if rows == nil {
		rows = []packets.Row{}
	}
	conns := c.Connections
	if len(conns) > 100 {
		conns = conns[:100]
	}
	if conns == nil {
		conns = []packets.Group{}
	}
	writeJSON(w, 200, map[string]any{"total": total, "packets": rows, "connections": conns, "summary": c})
}
