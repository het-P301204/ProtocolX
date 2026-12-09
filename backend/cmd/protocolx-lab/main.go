// Command protocolx-lab is the ProtocolX network laboratory worker. It is the
// only ProtocolX component that needs NET_ADMIN/NET_RAW/SYS_ADMIN and it must
// only be reachable from the API on an internal network.
//
// Contract (docs/ARCHITECTURE.md):
//
//	GET  /health        → {"status":"ok"}
//	GET  /capabilities  → {"items": Capability[]}
//	POST /run           → application/x-ndjson stream; last line is result or error
package main

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"protocolx/internal/lab/capabilities"
	"protocolx/internal/lab/netns"
	"protocolx/internal/lab/runner"
	"protocolx/internal/lab/spec"
	"protocolx/internal/model"
)

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

type server struct {
	run      *runner.Runner
	exec     netns.Executor
	opts     capabilities.Options
	token    string
	log      *slog.Logger
	capMu    sync.Mutex
	capCache []model.Capability
	capAt    time.Time
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(healthcheck())
	}
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil)).With("svc", "protocolx-lab")
	ex := netns.NewOSExecutor()
	opts := capabilities.Options{CLIBin: env("PX_CLI_BIN", "/usr/local/bin/protocolx"), TestServerBin: env("PX_TESTSERVER_BIN", "/usr/local/bin/protocolx-testserver")}
	r := runner.New(runner.Config{
		CLIBin: opts.CLIBin, TestServerBin: opts.TestServerBin,
		CertDir: env("PX_LAB_CERT_DIR", "/data/lab-ca"), DataDir: env("PX_LAB_DATA_DIR", "/data/lab"),
		Exec: ex, Starter: runner.OSStarter{Tools: ex.Tools}, Tools: ex.Tools,
	})
	s := &server{run: r, exec: ex, opts: opts, token: os.Getenv("PX_LAB_TOKEN"), log: log}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := r.Sweep(ctx); err != nil {
		log.Warn("startup namespace sweep failed", "err", err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, 200, map[string]string{"status": "ok"}) })
	mux.HandleFunc("GET /capabilities", s.auth(s.capabilities))
	mux.HandleFunc("POST /run", s.auth(s.handleRun))

	addr := env("PX_LAB_ADDR", ":7070")
	srv := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		_ = srv.Shutdown(sctx)
	}()
	log.Info("lab worker listening", "addr", addr, "tokenRequired", s.token != "")
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Error("server failed", "err", err)
		os.Exit(1)
	}
	// Final cleanup in case a run was interrupted by shutdown.
	_ = r.Sweep(context.Background())
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *server) auth(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.token != "" && subtle.ConstantTimeCompare([]byte(r.Header.Get("X-PX-Lab-Token")), []byte(s.token)) != 1 {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": map[string]string{"code": "unauthorized", "message": "missing or invalid lab token"}})
			return
		}
		h(w, r)
	}
}

func (s *server) capabilities(w http.ResponseWriter, r *http.Request) {
	s.capMu.Lock()
	defer s.capMu.Unlock()
	if s.capCache == nil || time.Since(s.capAt) > 60*time.Second {
		ran := s.run.Exclusive(func() {
			s.capCache = capabilities.Probe(r.Context(), s.exec, s.opts)
			s.capAt = time.Now()
		})
		if !ran && s.capCache == nil {
			now := time.Now().UTC()
			s.capCache = []model.Capability{{ID: capabilities.LabWorker, Name: "Laboratory worker", Status: model.CapAvailable,
				Detail: "a laboratory run is in progress; detailed probes deferred", CheckedAt: now}}
		}
	}
	writeJSON(w, 200, map[string]any{"items": s.capCache, "checkedAt": s.capAt})
}

// ndjson writes one object per line, flushing after each. Headers are sent
// lazily so an immediate failure can still use an error status code.
type ndjson struct {
	mu      sync.Mutex
	w       http.ResponseWriter
	started bool
}

func (n *ndjson) start(code int) {
	if n.started {
		return
	}
	n.started = true
	h := n.w.Header()
	h.Set("Content-Type", "application/x-ndjson")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Accel-Buffering", "no")
	n.w.WriteHeader(code)
}

func (n *ndjson) write(code int, v any) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.start(code)
	b, err := json.Marshal(v)
	if err != nil {
		b, _ = json.Marshal(map[string]any{"type": "log", "message": "unserialisable event dropped"})
	}
	_, _ = n.w.Write(append(b, '\n'))
	if f, ok := n.w.(http.Flusher); ok {
		f.Flush()
	}
}

func errCode(err error) (string, int) {
	var ve *spec.ValidationError
	switch {
	case errors.As(err, &ve), strings.HasPrefix(err.Error(), "invalid params"), strings.HasPrefix(err.Error(), "params are required"), strings.HasPrefix(err.Error(), "unknown kind"):
		return "invalid_input", http.StatusBadRequest
	case errors.Is(err, spec.ErrBusy):
		return "busy", http.StatusConflict
	case errors.Is(err, netns.ErrUnsupported):
		return "capability_unavailable", http.StatusServiceUnavailable
	case errors.Is(err, context.Canceled):
		return "cancelled", 499
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout", http.StatusGatewayTimeout
	default:
		return "internal", http.StatusInternalServerError
	}
}

func (s *server) handleRunNoLog(w http.ResponseWriter, r *http.Request) {
	if s.log == nil {
		s.log = slog.New(slog.NewTextHandler(discard{}, nil))
	}
	s.handleRun(w, r)
}

type discard struct{}

func (discard) Write(p []byte) (int, error) { return len(p), nil }

func (s *server) handleRun(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	var req runner.Request
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, 400, map[string]any{"error": map[string]string{"code": "invalid_input", "message": "invalid JSON body"}})
		return
	}
	out := &ndjson{w: w}
	log := s.log.With("kind", req.Kind)
	log.Info("run started")
	start := time.Now()
	err := s.run.Run(r.Context(), req, func(v map[string]any) { out.write(200, v) })
	if err != nil {
		code, status := errCode(err)
		log.Warn("run failed", "err", err, "code", code, "ms", time.Since(start).Milliseconds())
		if r.Context().Err() != nil {
			return // client gone; teardown already ran
		}
		out.write(status, map[string]any{"type": "error", "code": code, "error": err.Error()})
		return
	}
	log.Info("run completed", "ms", time.Since(start).Milliseconds())
}

// healthcheck is used by the container HEALTHCHECK (no curl in the image).
func healthcheck() int {
	addr := env("PX_LAB_ADDR", ":7070")
	if strings.HasPrefix(addr, ":") {
		addr = "127.0.0.1" + addr
	}
	c := http.Client{Timeout: 2 * time.Second}
	resp, err := c.Get("http://" + addr + "/health")
	if err != nil {
		return 1
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		return 1
	}
	return 0
}
