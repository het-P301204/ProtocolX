package runner

import (
	"context"
	"fmt"
	"math/rand/v2"
	"time"

	"protocolx/internal/lab/spec"
	"protocolx/internal/model"
)

// ProtocolResult matches BenchResult.protocols[i] in docs/API.md.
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
}

// RawSample is one measured request.
type RawSample struct {
	I       int      `json:"i"`
	TotalMs *float64 `json:"totalMs"`
	TTFBMs  *float64 `json:"ttfbMs"`
	OK      bool     `json:"ok"`
}

// BenchResult matches docs/API.md.
type BenchResult struct {
	ID          string            `json:"id"`
	Request     spec.BenchRequest `json:"request"`
	StartedAt   time.Time         `json:"startedAt"`
	FinishedAt  time.Time         `json:"finishedAt"`
	Environment model.Environment `json:"environment"`
	Applied     Applied           `json:"applied"`
	Protocols   []ProtocolResult  `json:"protocols"`
	Notes       []string          `json:"notes"`
}

type batch struct {
	proto  spec.Protocol
	n      int
	warmup int
}

// plan splits iterations into batches and orders them to reduce systematic
// bias: "alternate" rotates protocols batch by batch, "random" shuffles the
// batches, "sequential" runs each protocol in one batch.
func plan(r spec.BenchRequest, rng *rand.Rand) []batch {
	size := r.Iterations
	if r.Order != "sequential" {
		size = max(10, r.Concurrency)
		if size > r.Iterations {
			size = r.Iterations
		}
	}
	per := map[spec.Protocol][]batch{}
	for _, p := range r.Protocols {
		left := r.Iterations
		first := true
		for left > 0 {
			n := min(size, left)
			w := 0
			if first {
				w = r.Warmup
			}
			per[p] = append(per[p], batch{p, n, w})
			left -= n
			first = false
		}
	}
	var out []batch
	switch r.Order {
	case "sequential":
		for _, p := range r.Protocols {
			out = append(out, per[p]...)
		}
	default:
		for i := 0; ; i++ {
			added := false
			for _, p := range r.Protocols {
				if i < len(per[p]) {
					out = append(out, per[p][i])
					added = true
				}
			}
			if !added {
				break
			}
		}
		if r.Order == "random" {
			rng.Shuffle(len(out), func(i, j int) { out[i], out[j] = out[j], out[i] })
		}
	}
	return out
}

func (r *Runner) bench(ctx context.Context, p spec.BenchRequest, emit Emit) error {
	if err := p.Validate(); err != nil {
		return err
	}
	if p.Order == "" {
		p.Order = "alternate"
	}
	im := p.Impairment
	if p.ProfileID != "" && spec.IsZero(im) {
		prof, _ := spec.ProfileByID(p.ProfileID)
		im = prof.Impairment
	}
	started := r.cfg.Now().UTC()
	s, closeFn, err := r.open(ctx, emit, openOpts{impairment: im})
	if err != nil {
		return err
	}
	defer closeFn()

	batches := plan(p, rand.New(rand.NewPCG(uint64(started.UnixNano()), 7)))
	all := map[spec.Protocol][]Sample{}
	wall := map[spec.Protocol]float64{}
	var notes []string
	for bi, b := range batches {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		logEv(emit, 9, fmt.Sprintf("batch %d/%d: %s × %d", bi+1, len(batches), b.proto, b.n))
		ss, err := s.collectSamples(ctx, emit, b.proto, benchArgs(b.proto, b.n, min(p.Concurrency, b.n), p.PayloadBytes, b.warmup, p.ReuseConnections), p.Concurrency)
		if err != nil {
			notes = append(notes, fmt.Sprintf("batch %d (%s): %v", bi+1, b.proto, err))
		}
		all[b.proto] = append(all[b.proto], ss...)
		wall[b.proto] += batchWallMs(ss)
		emit(map[string]any{"type": "progress", "progress": float64(bi+1) / float64(len(batches))})
	}
	res := BenchResult{ID: newID(), Request: p, StartedAt: started, Environment: environment(&im), Applied: s.applied,
		Notes: append([]string{
			"Every protocol used the same test server handler, payload, lab path and impairment.",
			fmt.Sprintf("Execution order: %s, in batches; each batch is a fresh client process, so connection reuse only applies within a batch.", p.Order),
			"Protocol labels come from the negotiated protocol reported by the client; a fallback is counted, never relabelled.",
		}, notes...)}
	for _, proto := range p.Protocols {
		res.Protocols = append(res.Protocols, summarizeProtocol(string(proto), all[proto], wall[proto]))
	}
	closeFn()
	res.FinishedAt = r.cfg.Now().UTC()
	emit(map[string]any{"type": "result", "result": res})
	return nil
}

func expectedNegotiated(proto string) string {
	switch proto {
	case "h1":
		return "HTTP/1.1"
	case "h2":
		return "HTTP/2.0"
	default:
		return "HTTP/3.0"
	}
}

func summarizeProtocol(proto string, samples []Sample, wallMs float64) ProtocolResult {
	pr := ProtocolResult{Protocol: proto, Samples: len(samples), Raw: []RawSample{}}
	var connect, tls, ttfb, total []float64
	counts := map[string]int{}
	for i, s := range samples {
		pr.Raw = append(pr.Raw, RawSample{I: i, TotalMs: s.TotalMs, TTFBMs: s.TTFBMs, OK: s.OK})
		if s.Negotiated != "" {
			counts[s.Negotiated]++
			if s.Negotiated != expectedNegotiated(proto) {
				pr.FallbackCount++
			}
		}
		if !s.OK {
			pr.Failed++
			continue
		}
		pr.Success++
		pr.Bytes += s.Bytes
		if s.Reused {
			pr.ReusedConnections++
		}
		for _, x := range []struct {
			v   *float64
			dst *[]float64
		}{{s.ConnectMs, &connect}, {s.TLSMs, &tls}, {s.TTFBMs, &ttfb}, {s.TotalMs, &total}} {
			if x.v != nil {
				*x.dst = append(*x.dst, *x.v)
			}
		}
	}
	best, bc := "", 0
	for k, v := range counts {
		if v > bc {
			best, bc = k, v
		}
	}
	if best != "" {
		pr.Negotiated = &best
	}
	pr.Connect, pr.TLS, pr.TTFB, pr.Total = computeStats(connect), computeStats(tls), computeStats(ttfb), computeStats(total)
	// Each batch has its own client clock, so elapsed time is the sum of the
	// batches' wall times (first request start to last request end).
	if wallMs > 0 && pr.Success > 0 {
		pr.ThroughputBps = model.F(float64(pr.Bytes*8) / (wallMs / 1000))
		pr.RequestsPerSec = model.F(float64(pr.Success) / (wallMs / 1000))
	}
	return pr
}

// batchWallMs is the span from the first request start to the last request end
// within one client process.
func batchWallMs(ss []Sample) float64 {
	var tMin, tMax float64
	for i, s := range ss {
		end := s.T
		if s.TotalMs != nil {
			end += *s.TotalMs
		}
		if i == 0 || s.T < tMin {
			tMin = s.T
		}
		if end > tMax {
			tMax = end
		}
	}
	return tMax - tMin
}
