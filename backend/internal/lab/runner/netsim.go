package runner

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"sync"
	"time"

	"protocolx/internal/lab/netns"
	"protocolx/internal/lab/spec"
	"protocolx/internal/model"
)

// Sample is one line of `protocolx bench --jsonl` (type "sample").
type Sample struct {
	I          int      `json:"i"`
	T          float64  `json:"t"`
	Protocol   string   `json:"protocol"`
	Negotiated string   `json:"negotiated"`
	OK         bool     `json:"ok"`
	ConnectMs  *float64 `json:"connectMs"`
	TLSMs      *float64 `json:"tlsMs"`
	TTFBMs     *float64 `json:"ttfbMs"`
	TotalMs    *float64 `json:"totalMs"`
	Bytes      int64    `json:"bytes"`
	Reused     bool     `json:"reused"`
	Error      string   `json:"error"`
	Warmup     bool     `json:"warmup,omitempty"`
}

// Observed holds measured values (never configured ones).
type Observed struct {
	RTT             model.Stats `json:"rtt"`
	Latency         model.Stats `json:"latency"`
	TTFB            model.Stats `json:"ttfb"`
	ThroughputBps   *float64    `json:"throughputBps"`
	Completed       int         `json:"completed"`
	Failed          int         `json:"failed"`
	PacketsSent     *int64      `json:"packetsSent"`
	PacketsLost     *int64      `json:"packetsLost"`
	Retransmissions *int64      `json:"retransmissions"`
	JitterMs        *float64    `json:"jitterMs"`
}

// TimelinePoint is one request on the experiment timeline.
type TimelinePoint struct {
	T         float64  `json:"t"`
	LatencyMs *float64 `json:"latencyMs"`
	OK        bool     `json:"ok"`
}

// NetSimResult matches docs/API.md.
type NetSimResult struct {
	ID          string             `json:"id"`
	Request     spec.NetSimRequest `json:"request"`
	Configured  model.Impairment   `json:"configured"`
	RTTTargetMs float64            `json:"rttTargetMs"`
	Applied     Applied            `json:"applied"`
	Observed    Observed           `json:"observed"`
	Timeline    []TimelinePoint    `json:"timeline"`
	Environment model.Environment  `json:"environment"`
	StartedAt   time.Time          `json:"startedAt"`
	FinishedAt  time.Time          `json:"finishedAt"`
	Notes       []string           `json:"notes"`
}

func benchArgs(proto spec.Protocol, requests, concurrency, payload, warmup int, reuse bool) []string {
	a := []string{"--protocol", string(proto), "--requests", strconv.Itoa(requests), "--concurrency", strconv.Itoa(concurrency),
		"--payload", strconv.Itoa(payload), "--warmup", strconv.Itoa(warmup)}
	if reuse {
		a = append(a, "--reuse")
	}
	return a
}

// metricEmitter turns samples into throttled live metrics.
type metricEmitter struct {
	mu        sync.Mutex
	emit      Emit
	start     time.Time
	completed int
	failed    int
	bytes     int64
	last      time.Time
	conc      int
}

func (m *metricEmitter) add(s Sample, proto string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if s.OK {
		m.completed++
		m.bytes += s.Bytes
	} else {
		m.failed++
	}
	now := time.Now()
	if now.Sub(m.last) < 200*time.Millisecond && (m.completed+m.failed)%50 != 0 {
		return
	}
	m.last = now
	el := now.Sub(m.start).Seconds()
	var thr any
	if el > 0 {
		thr = float64(m.bytes*8) / el
	}
	var lat any
	if s.TotalMs != nil {
		lat = *s.TotalMs
	}
	m.emit(map[string]any{"type": "metric", "t": float64(now.Sub(m.start).Microseconds()) / 1000,
		"completed": m.completed, "failed": m.failed, "latencyMs": lat, "throughputBps": thr,
		"activeConns": m.conc, "protocol": proto})
}

func (r *Runner) netsim(ctx context.Context, p spec.NetSimRequest, emit Emit) error {
	if err := p.Validate(); err != nil {
		return err
	}
	started := r.cfg.Now().UTC()
	logEv(emit, 1, "protocol selected: "+string(p.Protocol))
	logEv(emit, 2, fmt.Sprintf("network profile: %s (one-way delay %gms → RTT target %gms)", orCustom(p.ProfileID), p.Impairment.DelayMs, spec.RTTTargetMs(p.Impairment)))
	logEv(emit, 3, fmt.Sprintf("workload: %d requests, concurrency %d, payload %d B, warm-up %d, max %ds",
		p.Workload.Requests, p.Workload.Concurrency, p.Workload.PayloadBytes, p.Workload.Warmup, p.Workload.DurationSec))

	s, closeFn, err := r.open(ctx, emit, openOpts{impairment: p.Impairment})
	if err != nil {
		return err
	}
	defer closeFn()

	before := s.snapshot(ctx, false)
	logEv(emit, 8, fmt.Sprintf("performing %d warm-up requests (excluded from results)", p.Workload.Warmup))
	runCtx, cancel := context.WithTimeout(ctx, time.Duration(p.Workload.DurationSec)*time.Second)
	defer cancel()
	logEv(emit, 9, "executing measured requests")
	samples, cliErr := s.collectSamples(runCtx, emit, p.Protocol,
		benchArgs(p.Protocol, p.Workload.Requests, p.Workload.Concurrency, p.Workload.PayloadBytes, p.Workload.Warmup, p.Workload.ReuseConnections),
		p.Workload.Concurrency)
	timedOut := runCtx.Err() == context.DeadlineExceeded
	if ctx.Err() != nil {
		return ctx.Err()
	}
	logEv(emit, 10, fmt.Sprintf("collected %d client samples", len(samples)))
	after := s.snapshot(ctx, false)
	logEv(emit, 11, "collected qdisc and kernel counters")

	res := NetSimResult{ID: newID(), Request: p, Configured: p.Impairment, RTTTargetMs: spec.RTTTargetMs(p.Impairment),
		Applied: s.applied, Environment: environment(&p.Impairment), StartedAt: started,
		Notes: []string{"Configured values are what was requested and verified via tc; observed values were measured by the instrumented client and kernel counters."}}
	res.Observed, res.Timeline = observe(samples, p.Protocol)
	res.Observed.PacketsSent, res.Observed.PacketsLost = qdiscDelta(before, after)
	if p.Protocol != spec.H3 && before.retrans != nil && after.retrans != nil {
		d := *after.retrans - *before.retrans
		res.Observed.Retransmissions = &d
	} else if p.Protocol == spec.H3 {
		res.Notes = append(res.Notes, "QUIC retransmissions happen in user space (quic-go) and are not visible in kernel TCP counters; see the handshake/qlog views for QUIC loss recovery.")
	}
	if p.Protocol == spec.H3 {
		res.Notes = append(res.Notes, "RTT statistics come from TCP connect times and are not available for HTTP/3 samples; QUIC RTT is reported from qlog in the handshake and congestion labs.")
	}
	if timedOut {
		res.Notes = append(res.Notes, fmt.Sprintf("Experiment reached its %ds duration limit; results cover the requests completed before the limit.", p.Workload.DurationSec))
	}
	if cliErr != nil {
		res.Notes = append(res.Notes, "Client reported an error: "+cliErr.Error())
	}
	logEv(emit, 12, fmt.Sprintf("calculated results: %d completed, %d failed", res.Observed.Completed, res.Observed.Failed))
	closeFn()
	res.FinishedAt = r.cfg.Now().UTC()
	logEv(emit, 14, "experiment summary generated")
	emit(map[string]any{"type": "result", "result": res})
	return nil
}

func orCustom(id string) string {
	if id == "" {
		return "custom"
	}
	return id
}

// collectSamples runs the bench client and returns measured (non-warm-up) samples.
func (s *labSession) collectSamples(ctx context.Context, emit Emit, proto spec.Protocol, extra []string, conc int) ([]Sample, error) {
	me := &metricEmitter{emit: emit, start: time.Now(), conc: conc}
	var samples []Sample
	err := s.runCLI(ctx, emit, s.clientArgs("bench", extra...), func(typ string, raw json.RawMessage) {
		switch typ {
		case "sample":
			var sm Sample
			if json.Unmarshal(raw, &sm) != nil {
				return
			}
			var m map[string]any
			_ = json.Unmarshal(raw, &m)
			emit(m)
			if sm.Warmup {
				return
			}
			samples = append(samples, sm)
			me.add(sm, string(proto))
		case "summary":
			var m map[string]any
			_ = json.Unmarshal(raw, &m)
			m["type"] = "client_summary"
			emit(m)
		default:
			var m map[string]any
			_ = json.Unmarshal(raw, &m)
			emit(m)
		}
	})
	return samples, err
}

func observe(samples []Sample, proto spec.Protocol) (Observed, []TimelinePoint) {
	var o Observed
	var lat, ttfb, rtt []float64
	tl := make([]TimelinePoint, 0, len(samples))
	var bytes int64
	var tMin, tMax float64
	for i, s := range samples {
		if i == 0 || s.T < tMin {
			tMin = s.T
		}
		end := s.T
		if s.TotalMs != nil {
			end += *s.TotalMs
		}
		if end > tMax {
			tMax = end
		}
		tl = append(tl, TimelinePoint{T: s.T, LatencyMs: s.TotalMs, OK: s.OK})
		if !s.OK {
			o.Failed++
			continue
		}
		o.Completed++
		bytes += s.Bytes
		if s.TotalMs != nil {
			lat = append(lat, *s.TotalMs)
		}
		if s.TTFBMs != nil {
			ttfb = append(ttfb, *s.TTFBMs)
		}
		if proto != spec.H3 && s.ConnectMs != nil && !s.Reused {
			rtt = append(rtt, *s.ConnectMs)
		}
	}
	o.Latency, o.TTFB, o.RTT = computeStats(lat), computeStats(ttfb), computeStats(rtt)
	o.JitterMs = meanAbsDelta(lat)
	if wall := tMax - tMin; wall > 0 && bytes > 0 {
		o.ThroughputBps = model.F(float64(bytes*8) / (wall / 1000))
	}
	return o, tl
}

func qdiscDelta(before, after counters) (sent, lost *int64) {
	var s, l int64
	ok := false
	for dev, a := range after.qdisc {
		b, has := before.qdisc[dev]
		if !has {
			continue
		}
		ok = true
		s += a.Packets - b.Packets
		l += a.Drops - b.Drops
	}
	if !ok {
		return nil, nil
	}
	return &s, &l
}

var _ = netns.NSClient
