// Package api implements the ProtocolX HTTP API described in docs/API.md.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"protocolx/internal/echlab"
	"protocolx/internal/handshake"
	"protocolx/internal/jobs"
	"protocolx/internal/labclient"
	"protocolx/internal/migrate"
	"protocolx/internal/model"
	"protocolx/internal/netsafe"
	"protocolx/internal/packets"
	"protocolx/internal/pki"
	"protocolx/internal/scanner"
	"protocolx/internal/store"
	"protocolx/internal/testserver"
	"protocolx/internal/wt"
)

// Version of the API.
const Version = "1.0.0"

// Config holds runtime configuration (from environment variables).
type Config struct {
	Profile        string // core | lab | demo
	Addr           string
	CertDir        string
	SamplesDir     string
	LabURL         string
	LabToken       string
	WTAddr         string
	WTPublicHost   string
	AllowedOrigins []string
	DemoHosts      []string
}

// ConfigFromEnv reads PX_* variables.
func ConfigFromEnv() Config {
	c := Config{Profile: env("PX_PROFILE", "core"), Addr: env("PX_API_ADDR", ":8080"), CertDir: os.Getenv("PX_CERT_DIR"),
		SamplesDir: env("PX_SAMPLES_DIR", "../samples"), LabURL: os.Getenv("PX_LAB_URL"), LabToken: os.Getenv("PX_LAB_TOKEN"),
		WTAddr: env("PX_WT_ADDR", ":4433"), WTPublicHost: env("PX_WT_PUBLIC_HOST", "127.0.0.1"),
		DemoHosts: strings.Split(env("PX_DEMO_HOSTS", "cloudflare.com,google.com,wikipedia.org,github.com,mozilla.org"), ",")}
	if o := os.Getenv("PX_ALLOWED_ORIGINS"); o != "" {
		c.AllowedOrigins = strings.Split(o, ",")
	} else {
		c.AllowedOrigins = []string{"http://localhost:3000", "http://127.0.0.1:3000"}
	}
	return c
}

func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

// Server is the API server.
type Server struct {
	cfg      Config
	log      *slog.Logger
	st       store.Store
	jobs     *jobs.Manager
	guard    *netsafe.Guard
	scan     *scanner.Scanner
	lab      *labclient.Client
	pki      *pki.Bundle
	hsTarget *handshake.Target
	echLab   *echlab.Lab
	migSrv   *migrate.Server
	bench    *testserver.Server
	wt       *wt.Server
	started  time.Time
	scanRL   *netsafe.RateLimiter
	apiRL    *netsafe.RateLimiter
	scanSem  chan struct{}
	capsMu   sync.Mutex
	caps     []model.Capability
	capsAt   time.Time
	capMu    sync.Mutex
	captures map[string]*packets.Capture
	capOrder []string
	settings Settings
	setMu    sync.Mutex
	stops    []func()
}

// Settings mirrors /api/settings.
type Settings struct {
	DemoData        bool   `json:"demoData"`
	DefaultResolver string `json:"defaultResolver"`
	Theme           string `json:"theme"`
}

// New builds the server and starts its local laboratory endpoints.
func New(cfg Config, st store.Store, log *slog.Logger) (*Server, error) {
	s := &Server{cfg: cfg, log: log, st: st, jobs: jobs.NewManager(2), guard: netsafe.NewGuard(), started: time.Now(),
		scanRL: netsafe.NewRateLimiter(10, 5), apiRL: netsafe.NewRateLimiter(600, 120), scanSem: make(chan struct{}, 4),
		captures: map[string]*packets.Capture{}, settings: Settings{DefaultResolver: "cloudflare", Theme: "system"}}
	if cfg.Profile == "demo" {
		s.guard.AllowHosts = map[string]bool{}
		for _, h := range cfg.DemoHosts {
			s.guard.AllowHosts[strings.TrimSpace(h)] = true
		}
		s.scanRL = netsafe.NewRateLimiter(3, 2)
	}
	s.scan = scanner.New(s.guard)
	if cfg.Profile == "lab" {
		s.lab = labclient.New(cfg.LabURL, cfg.LabToken)
	}
	var err error
	if s.pki, err = pki.LoadOrCreate(cfg.CertDir); err != nil {
		return nil, fmt.Errorf("lab PKI: %w", err)
	}
	if cfg.Profile != "demo" {
		var stop func()
		if s.hsTarget, stop, err = handshake.Local(s.pki); err != nil {
			return nil, fmt.Errorf("handshake endpoint: %w", err)
		}
		s.stops = append(s.stops, stop)
		if s.echLab, err = echlab.New(s.pki); err != nil {
			return nil, fmt.Errorf("ECH lab: %w", err)
		}
		s.stops = append(s.stops, s.echLab.Close)
		if s.migSrv, err = migrate.StartServer("127.0.0.1:0", s.pki.Leaf); err != nil {
			return nil, fmt.Errorf("migration server: %w", err)
		}
		s.stops = append(s.stops, s.migSrv.Close)
		if s.bench, err = testserver.Start(testserver.Options{Cert: s.pki.Leaf}); err != nil {
			return nil, fmt.Errorf("benchmark endpoint: %w", err)
		}
		s.stops = append(s.stops, func() { s.bench.Close() })
		if cfg.WTAddr != "off" {
			if s.wt, err = wt.Start(cfg.WTAddr, cfg.WTPublicHost, s.pki.Leaf, cfg.AllowedOrigins); err != nil {
				log.Warn("webtransport endpoint unavailable", "err", err)
			} else {
				s.stops = append(s.stops, s.wt.Close)
			}
		}
	}
	if cfg.Profile == "demo" {
		if n, err := s.seedSamples(context.Background()); err != nil {
			log.Warn("loading prerecorded samples", "err", err)
		} else {
			log.Info("loaded prerecorded samples", "count", n)
		}
	}
	go s.refreshCaps(context.Background())
	return s, nil
}

// Close stops local endpoints.
func (s *Server) Close() {
	for _, f := range s.stops {
		f()
	}
}

// Handler returns the HTTP handler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	h := func(p string, f http.HandlerFunc) { mux.HandleFunc(p, f) }
	// system
	h("GET /api/health", s.health)
	h("GET /api/capabilities", s.capabilities)
	h("GET /api/dashboard", s.dashboard)
	h("GET /api/jobs", s.listJobs)
	h("GET /api/jobs/{id}", s.getJob)
	h("DELETE /api/jobs/{id}", s.cancelJob)
	h("GET /api/jobs/{id}/events", s.jobEvents)
	h("GET /api/settings", s.getSettings)
	h("PUT /api/settings", s.putSettings)
	// inspection
	h("POST /api/scan", s.limited(s.postScan))
	h("GET /api/assessments", s.listAssessments)
	h("GET /api/assessments/{id}", s.getAssessment)
	h("GET /api/assessments/{id}/export", s.exportAssessment)
	h("GET /api/assessments/{id}/controls", s.assessmentControls)
	h("GET /api/assessments/{id}/advice", s.assessmentAdvice)
	h("POST /api/inspect/tls", s.limited(s.inspectTLS))
	h("POST /api/inspect/http", s.limited(s.inspectHTTP))
	h("POST /api/inspect/quic", s.limited(s.inspectQUIC))
	h("POST /api/inspect/certificates", s.limited(s.inspectCerts))
	h("POST /api/inspect/fallback", s.limited(s.inspectFallback))
	h("POST /api/inspect/pq", s.limited(s.inspectPQ))
	// dns
	h("GET /api/dns/resolvers", s.dnsResolvers)
	h("POST /api/dns/query", s.limited(s.dnsQuery))
	h("POST /api/dns/compare", s.limited(s.dnsCompare))
	// labs
	h("GET /api/lab/profiles", s.labProfiles)
	h("POST /api/lab/experiments", s.postExperiment)
	h("GET /api/lab/experiments", s.listCollection(store.NetSim))
	h("GET /api/lab/experiments/{id}", s.getDoc(store.NetSim))
	h("POST /api/bench", s.postBench)
	h("GET /api/bench", s.listCollection(store.Bench))
	h("GET /api/bench/{id}", s.getDoc(store.Bench))
	h("GET /api/bench/{id}/export", s.exportBench)
	h("POST /api/handshake/capture", s.postHandshake)
	h("GET /api/sessions", s.listCollection(store.Sessions))
	h("GET /api/sessions/{id}", s.getDoc(store.Sessions))
	h("GET /api/sessions/{id}/trace", s.sessionTrace)
	h("POST /api/ech/run", s.postECH)
	h("GET /api/ech/results", s.listCollection(store.ECH))
	h("POST /api/observer/matrix", s.observerMatrix)
	h("POST /api/lab/migration", s.postMigration)
	h("GET /api/lab/migration", s.listCollection(store.Migration))
	h("POST /api/lab/congestion", s.postCongestion)
	h("GET /api/lab/congestion", s.listCollection(store.Congestion))
	h("GET /api/lab/congestion/{id}", s.getDoc(store.Congestion))
	h("GET /api/webtransport/info", s.wtInfo)
	h("POST /api/packets/upload", s.uploadPackets)
	h("GET /api/packets/{id}", s.getPackets)
	// grc & resources
	h("GET /api/controls", s.controls)
	h("POST /api/config/generate", s.configGenerate)
	h("GET /api/observatory", s.observatory)
	h("GET /api/reports", s.reports)
	h("/api/", func(w http.ResponseWriter, r *http.Request) { writeErr(w, 404, "not_found", "no such endpoint") })
	return s.middleware(mux)
}

func (s *Server) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				s.log.Error("panic", "err", rec, "stack", string(debug.Stack()))
				writeErr(w, 500, "internal", "internal error")
			}
		}()
		hdr := w.Header()
		hdr.Set("X-Content-Type-Options", "nosniff")
		hdr.Set("Referrer-Policy", "no-referrer")
		hdr.Set("X-Frame-Options", "DENY")
		hdr.Set("Cache-Control", "no-store")
		hdr.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		if o := r.Header.Get("Origin"); o != "" {
			for _, a := range s.cfg.AllowedOrigins {
				if o == a {
					hdr.Set("Access-Control-Allow-Origin", o)
					hdr.Set("Vary", "Origin")
					hdr.Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE")
					hdr.Set("Access-Control-Allow-Headers", "Content-Type")
				}
			}
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(204)
			return
		}
		if !s.apiRL.Allow(clientIP(r)) {
			writeErr(w, 429, "rate_limited", "too many requests")
			return
		}
		if r.Body != nil && r.URL.Path != "/api/packets/upload" {
			r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		}
		start := time.Now()
		next.ServeHTTP(w, r)
		if !strings.HasSuffix(r.URL.Path, "/events") {
			s.log.Debug("request", "method", r.Method, "path", r.URL.Path, "dur", time.Since(start))
		}
	})
}

// limited applies the scanner rate limit and concurrency cap.
func (s *Server) limited(f http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.scanRL.Allow(clientIP(r)) {
			writeErr(w, 429, "rate_limited", "assessment rate limit reached; wait a minute")
			return
		}
		select {
		case s.scanSem <- struct{}{}:
			defer func() { <-s.scanSem }()
			f(w, r)
		default:
			writeErr(w, 429, "rate_limited", "too many concurrent assessments")
		}
	}
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, ecode, msg string) {
	writeJSON(w, code, map[string]any{"error": map[string]string{"code": ecode, "message": msg}})
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		writeErr(w, 400, "invalid_input", "invalid JSON body: "+err.Error())
		return false
	}
	return true
}

func targetErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, netsafe.ErrBlocked):
		writeErr(w, 403, "blocked_target", err.Error())
	case errors.Is(err, netsafe.ErrInvalid):
		writeErr(w, 400, "invalid_input", err.Error())
	case errors.Is(err, context.DeadlineExceeded):
		writeErr(w, 504, "timeout", err.Error())
	default:
		writeErr(w, 502, "internal", err.Error())
	}
}

func (s *Server) listCollection(coll string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		recs, err := s.st.List(r.Context(), coll, 200)
		if err != nil {
			writeErr(w, 500, "internal", err.Error())
			return
		}
		out := make([]json.RawMessage, 0, len(recs))
		for _, rec := range recs {
			out = append(out, rec.Doc)
		}
		writeJSON(w, 200, out)
	}
}

func (s *Server) getDoc(coll string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var doc json.RawMessage
		if err := s.st.Get(r.Context(), coll, r.PathValue("id"), &doc); err != nil {
			writeErr(w, 404, "not_found", "not found")
			return
		}
		writeJSON(w, 200, doc)
	}
}

// seedSamples loads prerecorded, labelled result files from samples/.
func (s *Server) seedSamples(ctx context.Context) (int, error) {
	n := 0
	for _, coll := range []string{store.Assessments, store.Bench, store.Sessions, store.ECH, store.Migration, store.NetSim, store.Congestion} {
		files, _ := filepath.Glob(filepath.Join(s.cfg.SamplesDir, coll, "*.json"))
		for _, f := range files {
			b, err := os.ReadFile(f)
			if err != nil {
				continue
			}
			var doc map[string]any
			if json.Unmarshal(b, &doc) != nil {
				continue
			}
			id, _ := doc["id"].(string)
			if id == "" {
				id = strings.TrimSuffix(filepath.Base(f), ".json")
				doc["id"] = id
			}
			doc["demo"] = true
			doc["prerecorded"] = true
			if err := s.st.Put(ctx, coll, id, true, doc); err == nil {
				n++
			}
		}
	}
	return n, nil
}

func (s *Server) labOnly(w http.ResponseWriter) bool {
	if s.cfg.Profile == "demo" {
		writeErr(w, 403, "capability_unavailable", "laboratory execution is disabled in the restricted demonstration profile; prerecorded results are shown instead")
		return false
	}
	if s.lab == nil {
		writeErr(w, 409, "capability_unavailable", "this experiment needs the Full Laboratory profile (network namespaces + tc netem); start ProtocolX with the 'lab' compose profile on Linux")
		return false
	}
	return true
}

func (s *Server) notDemo(w http.ResponseWriter) bool {
	if s.cfg.Profile == "demo" {
		writeErr(w, 403, "capability_unavailable", "laboratory execution is disabled in the restricted demonstration profile; prerecorded results are shown instead")
		return false
	}
	return true
}
