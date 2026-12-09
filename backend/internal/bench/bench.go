// Package bench runs reproducible HTTP/1.1 vs HTTP/2 vs HTTP/3 benchmarks
// against controlled ProtocolX endpoints. Every reported number is measured.
package bench

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"runtime"
	"runtime/debug"
	"sync"
	"time"

	"protocolx/internal/model"
	"protocolx/internal/probe"
	"protocolx/internal/stats"
)

// Request mirrors BenchRequest in docs/API.md.
type Request struct {
	Protocols        []string `json:"protocols"`
	Scenario         string   `json:"scenario"`
	Iterations       int      `json:"iterations"`
	Warmup           int      `json:"warmup"`
	Concurrency      int      `json:"concurrency"`
	PayloadBytes     int      `json:"payloadBytes"`
	ReuseConnections bool     `json:"reuseConnections"`
	ProfileID        string   `json:"profileId,omitempty"`
	Order            string   `json:"order"`
}

// Limits are hard safety bounds.
const (
	MaxIterations  = 1000
	MaxConcurrency = 64
	MaxWarmup      = 50
	MaxPayload     = 50 << 20
)

// Normalize validates and applies scenario defaults. It returns notes that
// describe each adjustment so reports stay honest about methodology.
func (r *Request) Normalize() ([]string, error) {
	var notes []string
	if len(r.Protocols) == 0 {
		r.Protocols = []string{"h1", "h2", "h3"}
	}
	seen := map[string]bool{}
	for _, p := range r.Protocols {
		if p != "h1" && p != "h2" && p != "h3" {
			return nil, fmt.Errorf("unknown protocol %q", p)
		}
		if seen[p] {
			return nil, fmt.Errorf("duplicate protocol %q", p)
		}
		seen[p] = true
	}
	if r.Iterations == 0 {
		r.Iterations = 30
	}
	if r.Concurrency == 0 {
		r.Concurrency = 1
	}
	if r.Order == "" {
		r.Order = "alternate"
	}
	switch r.Scenario {
	case "", "warm":
		r.Scenario = "warm"
		r.ReuseConnections = true
		if r.Warmup == 0 {
			r.Warmup = 3
		}
	case "fresh":
		r.ReuseConnections = false
		notes = append(notes, "fresh: every request opens a new connection (handshake included in totalMs)")
	case "sequential":
		r.Concurrency = 1
	case "concurrent":
		if r.Concurrency < 2 {
			r.Concurrency = 8
		}
		r.ReuseConnections = true
	case "small":
		r.PayloadBytes = 1024
	case "large":
		r.PayloadBytes = 5 << 20
	case "many-small":
		r.PayloadBytes = 2048
		r.ReuseConnections = true
		if r.Concurrency < 8 {
			r.Concurrency = 16
		}
	case "mixed":
		notes = append(notes, "mixed: payload sizes cycle 1 KiB, 64 KiB, 1 MiB")
	default:
		return nil, fmt.Errorf("unknown scenario %q", r.Scenario)
	}
	if r.Iterations < 1 || r.Iterations > MaxIterations {
		return nil, fmt.Errorf("iterations must be 1..%d", MaxIterations)
	}
	if r.Concurrency < 1 || r.Concurrency > MaxConcurrency {
		return nil, fmt.Errorf("concurrency must be 1..%d", MaxConcurrency)
	}
	if r.Warmup < 0 || r.Warmup > MaxWarmup {
		return nil, fmt.Errorf("warmup must be 0..%d", MaxWarmup)
	}
	if r.PayloadBytes < 0 || r.PayloadBytes > MaxPayload {
		return nil, fmt.Errorf("payloadBytes must be 0..%d", MaxPayload)
	}
	if r.Order != "alternate" && r.Order != "random" && r.Order != "sequential" {
		return nil, fmt.Errorf("order must be alternate, random or sequential")
	}
	return notes, nil
}

func (r *Request) payloadFor(i int) int {
	if r.Scenario == "mixed" {
		return []int{1024, 64 << 10, 1 << 20}[i%3]
	}
	return r.PayloadBytes
}

// RawSample is a compact per-request record.
type RawSample struct {
	I       int      `json:"i"`
	TotalMs *float64 `json:"totalMs"`
	TTFBMs  *float64 `json:"ttfbMs"`
	OK      bool     `json:"ok"`
}

// ProtocolResult mirrors BenchResult.protocols[] in docs/API.md.
type ProtocolResult struct {
	Protocol          string      `json:"protocol"`
	Negotiated        *string     `json:"negotiated"`
	FallbackCount     int         `json:"fallbackCount"`
	Samples           int         `json:"samples"`
	Success           int         `json:"success"`
	Failed            int         `json:"failed"`
	Connect           model.Stats `json:"connect"`
	TLS               model.Stats `json:"tls"`
	TTFB              model.Stats `json:"ttfb"`
	Total             model.Stats `json:"total"`
	ThroughputBps     *float64    `json:"throughputBps"`
	RequestsPerSec    *float64    `json:"requestsPerSec"`
	Bytes             int64       `json:"bytes"`
	ReusedConnections int         `json:"reusedConnections"`
	CPUMs             *float64    `json:"cpuMs"`
	MemBytes          *float64    `json:"memBytes"`
	Raw               []RawSample `json:"raw"`
	Errors            []string    `json:"errors,omitempty"`
}

// Result mirrors BenchResult.
type Result struct {
	ID          string            `json:"id"`
	Request     Request           `json:"request"`
	StartedAt   time.Time         `json:"startedAt"`
	FinishedAt  time.Time         `json:"finishedAt"`
	Environment model.Environment `json:"environment"`
	Protocols   []ProtocolResult  `json:"protocols"`
	Notes       []string          `json:"notes"`
}

// Target describes the controlled endpoint.
type Target struct {
	BaseURL    string // https://lab.protocolx.test:PORT
	ServerName string
	DialAddr   string
	Base       probe.Options // RootCAs etc.
}

// Emit receives each measured sample (for SSE / JSONL streaming).
type Emit func(probe.Sample)

type acc struct {
	samples []probe.Sample
	wall    time.Duration
	cpu     time.Duration
	alloc   uint64
	errs    map[string]int
}

// Run executes the benchmark.
func Run(ctx context.Context, req Request, tgt Target, env model.Environment, emit Emit) (*Result, error) {
	notes, err := req.Normalize()
	if err != nil {
		return nil, err
	}
	notes = append(notes,
		"timings use a monotonic clock; ttfbMs = request start to response headers; h3 connectMs is the full QUIC handshake (transport+TLS)",
		"cpuMs and memBytes are client-process CPU time and bytes allocated while that protocol ran (includes ProtocolX overhead)",
		fmt.Sprintf("execution order: %s", req.Order))
	res := &Result{Request: req, StartedAt: time.Now().UTC(), Environment: env}
	accs := map[string]*acc{}
	clients := map[string]*probe.Client{}
	sessionCache := tls.NewLRUClientSessionCache(64)
	newClient := func(p string) (*probe.Client, error) {
		o := tgt.Base
		o.Protocol, o.ServerName, o.DialAddr, o.Reuse = p, tgt.ServerName, tgt.DialAddr, req.ReuseConnections
		o.StrictALPN = true
		if req.ReuseConnections {
			o.SessionCache = sessionCache
		}
		return probe.New(o)
	}
	defer func() {
		for _, c := range clients {
			c.Close()
		}
	}()
	for _, p := range req.Protocols {
		accs[p] = &acc{errs: map[string]int{}}
		if req.ReuseConnections {
			c, err := newClient(p)
			if err != nil {
				return nil, err
			}
			clients[p] = c
		}
		// warm-up: not recorded
		for i := 0; i < req.Warmup; i++ {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			c, err := clientFor(p, clients, newClient)
			if err != nil {
				return nil, err
			}
			c.Do(ctx, "GET", fmt.Sprintf("%s/payload?bytes=%d", tgt.BaseURL, req.payloadFor(i)), MaxPayload)
			if !req.ReuseConnections {
				c.Close()
			}
		}
	}
	idx := 0
	rounds := (req.Iterations + req.Concurrency - 1) / req.Concurrency
	order := append([]string(nil), req.Protocols...)
	runProto := func(p string, batch int) {
		a := accs[p]
		var mu sync.Mutex
		var wg sync.WaitGroup
		cpu0 := cpuTime()
		var ms0 runtime.MemStats
		runtime.ReadMemStats(&ms0)
		t0 := time.Now()
		for j := 0; j < batch; j++ {
			wg.Add(1)
			i := idx + j
			go func() {
				defer wg.Done()
				c, err := clientFor(p, clients, newClient)
				var s probe.Sample
				if err != nil {
					s = probe.Sample{Protocol: p, Error: err.Error()}
				} else {
					s = c.Do(ctx, "GET", fmt.Sprintf("%s/payload?bytes=%d", tgt.BaseURL, req.payloadFor(i)), MaxPayload)
					if !req.ReuseConnections {
						c.Close()
					}
				}
				s.I = i
				mu.Lock()
				a.samples = append(a.samples, s)
				mu.Unlock()
				if emit != nil {
					emit(s)
				}
			}()
		}
		wg.Wait()
		a.wall += time.Since(t0)
		a.cpu += cpuTime() - cpu0
		var ms1 runtime.MemStats
		runtime.ReadMemStats(&ms1)
		a.alloc += ms1.TotalAlloc - ms0.TotalAlloc
	}
	for r := 0; r < rounds; r++ {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		batch := min(req.Concurrency, req.Iterations-r*req.Concurrency)
		switch req.Order {
		case "alternate":
			if r%2 == 1 { // reverse every other round to cancel order bias
				for i, j := 0, len(order)-1; i < j; i, j = i+1, j-1 {
					order[i], order[j] = order[j], order[i]
				}
			}
			for _, p := range order {
				runProto(p, batch)
			}
		case "random":
			rand.Shuffle(len(order), func(i, j int) { order[i], order[j] = order[j], order[i] })
			for _, p := range order {
				runProto(p, batch)
			}
		}
		idx += batch
	}
	if req.Order == "sequential" {
		for _, p := range req.Protocols {
			idx = 0
			for r := 0; r < rounds; r++ {
				if ctx.Err() != nil {
					return nil, ctx.Err()
				}
				batch := min(req.Concurrency, req.Iterations-r*req.Concurrency)
				runProto(p, batch)
				idx += batch
			}
		}
	}
	for _, p := range req.Protocols {
		res.Protocols = append(res.Protocols, summarize(p, accs[p]))
	}
	for _, pr := range res.Protocols {
		if pr.Samples < 30 {
			notes = append(notes, fmt.Sprintf("%s: only %d samples; treat differences as indicative, not statistically strong", pr.Protocol, pr.Samples))
			break
		}
	}
	res.Notes = notes
	res.FinishedAt = time.Now().UTC()
	return res, nil
}

func clientFor(p string, shared map[string]*probe.Client, mk func(string) (*probe.Client, error)) (*probe.Client, error) {
	if c, ok := shared[p]; ok {
		return c, nil
	}
	return mk(p)
}

func summarize(p string, a *acc) ProtocolResult {
	pr := ProtocolResult{Protocol: p, Samples: len(a.samples)}
	var conn, tlsT, ttfb, total []*float64
	negotiated := map[string]int{}
	for _, s := range a.samples {
		if s.Negotiated != "" {
			negotiated[s.Negotiated]++
			if !probe.NegotiatedMatches(p, s.Negotiated) {
				pr.FallbackCount++
			}
		}
		if s.OK {
			pr.Success++
			pr.Bytes += s.Bytes
			ttfb = append(ttfb, s.TTFBMs)
			total = append(total, s.TotalMs)
			conn = append(conn, s.ConnectMs)
			tlsT = append(tlsT, s.TLSMs)
		} else {
			pr.Failed++
			if len(a.errs) < 20 {
				a.errs[s.Error]++
			}
		}
		if s.Reused {
			pr.ReusedConnections++
		}
		pr.Raw = append(pr.Raw, RawSample{I: s.I, TotalMs: s.TotalMs, TTFBMs: s.TTFBMs, OK: s.OK})
	}
	best, bestN := "", 0
	for k, v := range negotiated {
		if v > bestN {
			best, bestN = k, v
		}
	}
	if best != "" {
		pr.Negotiated = &best
	}
	pr.Connect = stats.Compute(stats.Values(conn))
	pr.TLS = stats.Compute(stats.Values(tlsT))
	pr.TTFB = stats.Compute(stats.Values(ttfb))
	pr.Total = stats.Compute(stats.Values(total))
	if a.wall > 0 && pr.Success > 0 {
		pr.ThroughputBps = model.F(float64(pr.Bytes*8) / a.wall.Seconds())
		pr.RequestsPerSec = model.F(float64(pr.Success) / a.wall.Seconds())
	}
	if a.cpu > 0 {
		pr.CPUMs = model.F(float64(a.cpu.Microseconds()) / 1000)
	}
	pr.MemBytes = model.F(float64(a.alloc))
	for e, n := range a.errs {
		pr.Errors = append(pr.Errors, fmt.Sprintf("%dx %s", n, e))
	}
	return pr
}

// Env describes the running environment.
func Env(profile, network string, imp *model.Impairment) model.Environment {
	host, _ := os.Hostname()
	qv := "unknown"
	if bi, ok := debug.ReadBuildInfo(); ok {
		for _, d := range bi.Deps {
			if d.Path == "github.com/quic-go/quic-go" {
				qv = d.Version
			}
		}
	}
	return model.Environment{GoVersion: runtime.Version(), OS: runtime.GOOS, Arch: runtime.GOARCH, QuicGo: qv,
		Hostname: host, Profile: profile, Network: network, Impairment: imp}
}

// ErrNoSamples is returned when nothing could be measured.
var ErrNoSamples = errors.New("no samples")
