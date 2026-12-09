// Package runner orchestrates ProtocolX laboratory runs: it builds the
// namespace topology, starts the instrumented test server, applies and
// verifies netem, runs the instrumented client, streams its telemetry and
// always tears everything down.
package runner

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"protocolx/internal/lab/certs"
	"protocolx/internal/lab/netem"
	"protocolx/internal/lab/netns"
	"protocolx/internal/lab/spec"
	"protocolx/internal/model"
)

// Hard limits independent of request validation.
const (
	MaxRunDuration  = 300 * time.Second
	teardownTimeout = 20 * time.Second
	serverReadyWait = 5 * time.Second
)

// Kinds accepted by Run.
const (
	KindNetSim     = "netsim"
	KindBench      = "bench"
	KindHandshake  = "handshake"
	KindCongestion = "congestion"
	KindMigration  = "migration"
	KindCapture    = "capture"
)

// Request is the body of the worker's POST /run.
type Request struct {
	Kind   string          `json:"kind"`
	Params json.RawMessage `json:"params"`
}

// Emit sends one NDJSON object to the caller. It must be safe for concurrent use.
type Emit func(v map[string]any)

// Config wires the runner to the host.
type Config struct {
	CLIBin        string
	TestServerBin string
	CertDir       string
	DataDir       string
	Exec          netns.Executor
	Starter       Starter
	Tools         map[string]string
	// SkipCapture disables tcpdump (used by tests).
	SkipCapture bool
	Now         func() time.Time
}

// Runner executes one laboratory run at a time.
type Runner struct {
	cfg Config
	mgr *netns.Manager
	mu  sync.Mutex
}

// New creates a Runner.
func New(cfg Config) *Runner {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	return &Runner{cfg: cfg, mgr: &netns.Manager{Exec: cfg.Exec}}
}

// Sweep removes stale px-* namespaces (call at startup).
func (r *Runner) Sweep(ctx context.Context) error { return r.mgr.Sweep(ctx) }

// Run executes a request, streaming events through emit. The returned error is
// also suitable for a final {"type":"error"} line.
func (r *Runner) Run(ctx context.Context, req Request, emit Emit) error {
	if !r.mu.TryLock() {
		return spec.ErrBusy
	}
	defer r.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, MaxRunDuration+30*time.Second)
	defer cancel()
	switch req.Kind {
	case KindNetSim:
		var p spec.NetSimRequest
		if err := decode(req.Params, &p); err != nil {
			return err
		}
		return r.netsim(ctx, p, emit)
	case KindBench:
		var p spec.BenchRequest
		if err := decode(req.Params, &p); err != nil {
			return err
		}
		return r.bench(ctx, p, emit)
	case KindHandshake:
		var p spec.HandshakeRequest
		if err := decode(req.Params, &p); err != nil {
			return err
		}
		return r.handshake(ctx, p, false, emit)
	case KindCapture:
		var p spec.CaptureRequest
		if err := decode(req.Params, &p); err != nil {
			return err
		}
		if err := p.Validate(); err != nil {
			return err
		}
		mode := p.Mode
		if mode == "" {
			mode = "h3"
		}
		return r.handshake(ctx, spec.HandshakeRequest{Mode: mode, Capture: true}, true, emit)
	case KindCongestion:
		var p spec.CongestionRequest
		if err := decode(req.Params, &p); err != nil {
			return err
		}
		return r.congestion(ctx, p, emit)
	case KindMigration:
		var p spec.MigrationRequest
		if err := decode(req.Params, &p); err != nil {
			return err
		}
		return r.migration(ctx, p, emit)
	default:
		return fmt.Errorf("unknown kind %q", req.Kind)
	}
}

func decode(raw json.RawMessage, v any) error {
	if len(raw) == 0 {
		return errors.New("params are required")
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("invalid params: %w", err)
	}
	return nil
}

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func logEv(emit Emit, step int, msg string) {
	emit(map[string]any{"type": "log", "step": step, "message": msg, "at": time.Now().UTC().Format(time.RFC3339Nano)})
}

func environment(im *model.Impairment) model.Environment {
	env := model.Environment{GoVersion: runtime.Version(), OS: runtime.GOOS, Arch: runtime.GOARCH,
		Profile: "lab", Network: "netns-netem", Impairment: im, QuicGo: "unknown"}
	if h, err := os.Hostname(); err == nil {
		env.Hostname = h
	}
	if bi, ok := debug.ReadBuildInfo(); ok {
		for _, d := range bi.Deps {
			if d.Path == "github.com/quic-go/quic-go" {
				env.QuicGo = d.Version
			}
		}
	}
	return env
}

// labSession is one built topology with a running test server.
type labSession struct {
	r       *Runner
	pki     certs.Paths
	server  Proc
	dir     string // per-run data directory (qlogs, captures)
	applied Applied
}

// Applied is the verified netem state ("applied" in NetSimResult).
type Applied struct {
	Verified   bool     `json:"verified"`
	Qdisc      *string  `json:"qdisc"`
	Mismatches []string `json:"mismatches,omitempty"`
}

type openOpts struct {
	topo       netns.Topology
	impairment model.Impairment
	qlog       bool
}

// open performs workflow steps 4–7: validate availability, create the
// isolated environment, apply netem and verify it. The returned close func
// performs step 13 and must always be called.
func (r *Runner) open(ctx context.Context, emit Emit, o openOpts) (*labSession, func(), error) {
	s := &labSession{r: r, dir: filepath.Join(r.cfg.DataDir, "runs", newID())}
	if r.cfg.CLIBin == "" || r.cfg.TestServerBin == "" {
		return nil, func() {}, errors.New("lab binaries not configured (PX_CLI_BIN, PX_TESTSERVER_BIN)")
	}
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return nil, func() {}, err
	}
	pki, err := certs.Ensure(r.cfg.CertDir, r.cfg.Now())
	if err != nil {
		return nil, func() {}, fmt.Errorf("lab PKI: %w", err)
	}
	s.pki = pki
	logEv(emit, 4, "laboratory available; lab CA at "+pki.CA)

	if err := r.mgr.Setup(ctx, o.topo); err != nil {
		return nil, func() {}, fmt.Errorf("create isolated environment: %w", err)
	}
	closed := false
	closeFn := func() {
		if closed {
			return
		}
		closed = true
		tctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), teardownTimeout)
		defer cancel()
		if s.server != nil {
			s.server.Interrupt()
			done := make(chan struct{})
			go func() { _ = s.server.Wait(); close(done) }()
			select {
			case <-done:
			case <-time.After(5 * time.Second):
			}
		}
		r.mgr.Teardown(tctx)
		logEv(emit, 13, "removed temporary namespaces, veths and qdiscs")
	}
	logEv(emit, 5, fmt.Sprintf("isolated environment created: %s ⇄ %s ⇄ %s", netns.NSClient, netns.NSRouter, netns.NSServer))

	args := []string{"--addr", fmt.Sprintf("%s:%d", netns.ServerIP, netns.ServerPort), "--cert", pki.Cert, "--key", pki.Key}
	if o.qlog {
		qd := filepath.Join(s.dir, "qlog")
		_ = os.MkdirAll(qd, 0o755)
		args = append(args, "--qlog-dir", qd)
	}
	c, err := netns.ExecCmd(netns.NSServer, r.cfg.TestServerBin, args...)
	if err != nil {
		closeFn()
		return nil, func() {}, err
	}
	srv, err := r.cfg.Starter.Start(ctx, c)
	if err != nil {
		closeFn()
		return nil, func() {}, fmt.Errorf("start test server: %w", err)
	}
	s.server = srv
	waitReady(srv, serverReadyWait)
	logEv(emit, 5, fmt.Sprintf("test server started in %s on %s:%d (TCP h1/h2, UDP h3)", netns.NSServer, netns.ServerIP, netns.ServerPort))

	if spec.IsZero(o.impairment) {
		s.applied = Applied{Verified: true}
		logEv(emit, 6, "no impairment requested; default qdiscs left in place")
		return s, closeFn, nil
	}
	if err := s.applyNetem(ctx, o.impairment, o.topo.PathB, emit); err != nil {
		closeFn()
		return nil, func() {}, err
	}
	return s, closeFn, nil
}

type netemTarget struct {
	dev string
	dir netem.Direction
}

func targets(pathB bool) []netemTarget {
	t := []netemTarget{{netns.IfRouterClient, netem.Downlink}, {netns.IfRouterServer, netem.Uplink}}
	if pathB {
		t = append(t, netemTarget{netns.IfRouterClientB, netem.Downlink})
	}
	return t
}

func (s *labSession) applyNetem(ctx context.Context, im model.Impairment, pathB bool, emit Emit) error {
	var descs, mism []string
	for _, t := range targets(pathB) {
		a, err := netem.NetemArgs(t.dev, im, t.dir)
		if err != nil {
			return err
		}
		c, _ := netns.TCCmd(netns.NSRouter, a)
		if out, err := s.r.cfg.Exec.Run(ctx, c); err != nil {
			return fmt.Errorf("apply netem on %s: %w: %s", t.dev, err, strings.TrimSpace(string(out)))
		}
		logEv(emit, 6, fmt.Sprintf("applied netem on %s (%s egress)", t.dev, t.dir))
		show, _ := netem.ShowArgs(t.dev, false)
		c, _ = netns.TCCmd(netns.NSRouter, show)
		out, err := s.r.cfg.Exec.Run(ctx, c)
		if err != nil {
			mism = append(mism, t.dev+": could not read back qdisc")
			continue
		}
		got, err := netem.ParseShow(out)
		if err != nil {
			mism = append(mism, t.dev+": "+err.Error())
			continue
		}
		for _, m := range netem.Verify(im, t.dir, got) {
			mism = append(mism, t.dev+": "+m)
		}
		descs = append(descs, t.dev+": "+netem.Describe(got))
	}
	q := strings.Join(descs, " | ")
	s.applied = Applied{Verified: len(mism) == 0, Qdisc: &q, Mismatches: mism}
	if len(mism) == 0 {
		logEv(emit, 7, "verified applied configuration: "+q)
	} else {
		logEv(emit, 7, "WARNING: applied configuration differs: "+strings.Join(mism, "; "))
	}
	return nil
}

// waitReady waits until the server reports it is listening (a line containing
// "listening" on stdout or stderr) or the timeout passes.
func waitReady(p Proc, d time.Duration) {
	ready := make(chan struct{})
	go func() {
		sc := bufio.NewScanner(p.Stdout())
		signalled := false
		for sc.Scan() {
			if !signalled && strings.Contains(strings.ToLower(sc.Text()), "listening") {
				close(ready)
				signalled = true
			}
		}
		if !signalled {
			close(ready)
		}
	}()
	deadline := time.After(d)
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ready:
			return
		case <-deadline:
			return
		case <-tick.C:
			if strings.Contains(strings.ToLower(p.Stderr()), "listening") {
				return
			}
		}
	}
}

// runCLI runs the instrumented client inside px-cli and hands every JSON line
// to onLine. Non-JSON output becomes log events.
func (s *labSession) runCLI(ctx context.Context, emit Emit, args []string, onLine func(typ string, raw json.RawMessage)) error {
	c, err := netns.ExecCmd(netns.NSClient, s.r.cfg.CLIBin, args...)
	if err != nil {
		return err
	}
	p, err := s.r.cfg.Starter.Start(ctx, c)
	if err != nil {
		return fmt.Errorf("start lab client: %w", err)
	}
	sc := bufio.NewScanner(p.Stdout())
	sc.Buffer(make([]byte, 64<<10), 4<<20)
	for sc.Scan() {
		line := sc.Bytes()
		var head struct {
			Type string `json:"type"`
		}
		if len(line) == 0 {
			continue
		}
		if json.Unmarshal(line, &head) != nil || head.Type == "" {
			emit(map[string]any{"type": "log", "message": "client: " + truncate(string(line), 500)})
			continue
		}
		onLine(head.Type, append(json.RawMessage(nil), line...))
	}
	err = p.Wait()
	if err != nil && ctx.Err() == nil {
		return fmt.Errorf("lab client failed: %w: %s", err, truncate(strings.TrimSpace(p.Stderr()), 800))
	}
	return nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

func (s *labSession) clientArgs(sub string, extra ...string) []string {
	a := []string{sub, "--target", fmt.Sprintf("https://%s:%d", netns.ServerIP, netns.ServerPort),
		"--ca", s.pki.CA, "--server-name", netns.ServerName}
	a = append(a, extra...)
	return append(a, "--jsonl")
}

// counters holds kernel/qdisc counters used to derive observed packet stats.
type counters struct {
	qdisc   map[string]netem.QdiscStats
	retrans *int64
}

func (s *labSession) snapshot(ctx context.Context, pathB bool) counters {
	c := counters{qdisc: map[string]netem.QdiscStats{}}
	for _, t := range targets(pathB) {
		a, _ := netem.ShowArgs(t.dev, true)
		cmd, _ := netns.TCCmd(netns.NSRouter, a)
		if out, err := s.r.cfg.Exec.Run(ctx, cmd); err == nil {
			if st, err := netem.ParseStats(out); err == nil {
				c.qdisc[t.dev] = st
			}
		}
	}
	var total int64
	ok := false
	for _, ns := range []string{netns.NSClient, netns.NSServer} {
		cmd := netns.Cmd{Tool: "ip", Args: []string{"netns", "exec", ns, "@nstat", "-asz", "-j", "TcpRetransSegs"}}
		out, err := s.r.cfg.Exec.Run(ctx, cmd)
		if err != nil {
			continue
		}
		if m := parseNstat(out); m != nil {
			if v, has := m["TcpRetransSegs"]; has {
				total += v
				ok = true
			}
		}
	}
	if ok {
		c.retrans = &total
	}
	return c
}

// Exclusive runs fn only if no laboratory run is in progress, reporting
// whether it ran. Capability probes use it so they never race a run's
// namespace sweep.
func (r *Runner) Exclusive(fn func()) bool {
	if !r.mu.TryLock() {
		return false
	}
	defer r.mu.Unlock()
	fn()
	return true
}
