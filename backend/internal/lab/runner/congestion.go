package runner

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"protocolx/internal/lab/netns"
	"protocolx/internal/lab/spec"
	"protocolx/internal/model"
)

// SeriesPoint matches CongestionResult.series in docs/API.md.
type SeriesPoint struct {
	T             float64  `json:"t"`
	ThroughputBps *float64 `json:"throughputBps"`
	RTTMs         *float64 `json:"rttMs"`
	CwndBytes     *float64 `json:"cwndBytes"`
	BytesInFlight *float64 `json:"bytesInFlight"`
	Lost          *float64 `json:"lost"`
}

// CongestionResult matches docs/API.md.
type CongestionResult struct {
	ID                 string           `json:"id"`
	Protocol           string           `json:"protocol"`
	Algorithm          string           `json:"algorithm"`
	RequestedAlgorithm string           `json:"requestedAlgorithm"`
	AlgorithmVerified  bool             `json:"algorithmVerified"`
	Configured         model.Impairment `json:"configured"`
	Applied            Applied          `json:"applied"`
	Series             []SeriesPoint    `json:"series"`
	Summary            struct {
		GoodputBps      *float64 `json:"goodputBps"`
		Retransmissions *int64   `json:"retransmissions"`
	} `json:"summary"`
	Notes []string `json:"notes"`
}

// QUICAlgorithm describes the congestion controller in the pinned quic-go
// version (v0.66 ships only NewReno with hybrid slow start).
const QUICAlgorithm = "quic-go built-in NewReno (hybrid slow start)"

func (s *labSession) sysctlRead(ctx context.Context, ns, key string) (string, error) {
	out, err := s.r.cfg.Exec.Run(ctx, netns.Cmd{Tool: "ip", Args: []string{"netns", "exec", ns, "@sysctl", "-n", key}})
	return strings.TrimSpace(string(out)), err
}

func (r *Runner) congestion(ctx context.Context, p spec.CongestionRequest, emit Emit) error {
	if err := p.Validate(); err != nil {
		return err
	}
	if p.DurationSec == 0 {
		p.DurationSec = 20
	}
	im := p.Impairment
	if p.ProfileID != "" && spec.IsZero(im) {
		if prof, ok := spec.ProfileByID(p.ProfileID); ok {
			im = prof.Impairment
		}
	}
	s, closeFn, err := r.open(ctx, emit, openOpts{impairment: im, qlog: p.Protocol == "quic"})
	if err != nil {
		return err
	}
	defer closeFn()
	res := CongestionResult{ID: newID(), Protocol: p.Protocol, RequestedAlgorithm: p.Algorithm, Configured: im, Applied: s.applied, Series: []SeriesPoint{}}

	proto := spec.H2
	if p.Protocol == "quic" {
		proto = spec.H3
		res.Algorithm = QUICAlgorithm
		res.AlgorithmVerified = p.Algorithm == "default" || p.Algorithm == "reno"
		res.Notes = append(res.Notes, "quic-go's congestion controller is fixed at build time and cannot be selected per run; the algorithm is identified from the pinned quic-go source, and cwnd/bytes-in-flight come from the server's qlog.")
		if !res.AlgorithmVerified {
			res.Notes = append(res.Notes, fmt.Sprintf("Requested %q is not available for QUIC in this build; results show %s.", p.Algorithm, QUICAlgorithm))
		}
	} else {
		avail, _ := s.sysctlRead(ctx, netns.NSServer, "net.ipv4.tcp_available_congestion_control")
		list := strings.Fields(avail)
		if p.Algorithm != "default" {
			if contains(list, p.Algorithm) {
				for _, ns := range []string{netns.NSServer, netns.NSClient} {
					c, err := netns.SysctlCmd(ns, "net.ipv4.tcp_congestion_control", p.Algorithm)
					if err != nil {
						return err
					}
					if out, err := r.cfg.Exec.Run(ctx, c); err != nil {
						res.Notes = append(res.Notes, fmt.Sprintf("setting %s in %s failed: %v %s", p.Algorithm, ns, err, strings.TrimSpace(string(out))))
					}
				}
			} else {
				res.Notes = append(res.Notes, fmt.Sprintf("%q is not in this kernel's available list (%s); the current algorithm was used instead.", p.Algorithm, avail))
			}
		}
		actual, err := s.sysctlRead(ctx, netns.NSServer, "net.ipv4.tcp_congestion_control")
		if err != nil || actual == "" {
			res.Algorithm = "unknown"
		} else {
			res.Algorithm = actual
		}
		res.AlgorithmVerified = err == nil && (p.Algorithm == "default" || actual == p.Algorithm)
		res.Notes = append(res.Notes, "TCP cwnd, RTT, bytes in flight and retransmissions are sampled from the sender (test server) socket with `ss -tin` every 500 ms; the algorithm was read back from the server namespace sysctl.")
	}
	logEv(emit, 8, "congestion control: "+res.Algorithm)

	runCtx, cancel := context.WithTimeout(ctx, time.Duration(p.DurationSec)*time.Second)
	defer cancel()
	start := time.Now()
	var mu sync.Mutex
	var ssPoints []SeriesPoint
	var lastRetrans *int64
	stopSampler := make(chan struct{})
	samplerDone := make(chan struct{})
	if proto == spec.H2 {
		go func() {
			defer close(samplerDone)
			tick := time.NewTicker(500 * time.Millisecond)
			defer tick.Stop()
			var prevAcked int64 = -1
			prevT := 0.0
			for {
				select {
				case <-stopSampler:
					return
				case <-tick.C:
				}
				out, err := r.cfg.Exec.Run(ctx, netns.Cmd{Tool: "ip", Args: []string{"netns", "exec", netns.NSServer, "@ss", "-tin", "state", "established", "sport", "=", fmt.Sprintf(":%d", netns.ServerPort)}})
				if err != nil {
					continue
				}
				infos := parseSS(out)
				if len(infos) == 0 {
					continue
				}
				t := float64(time.Since(start).Microseconds()) / 1000
				in := infos[0]
				pt := SeriesPoint{T: t, RTTMs: in.RTTMs}
				if in.MSS > 0 {
					pt.CwndBytes = model.F(float64(in.CwndSegs * in.MSS))
					pt.BytesInFlight = model.F(float64(in.Unacked * in.MSS))
				}
				pt.Lost = model.F(float64(in.RetransTot))
				if in.BytesAcked >= 0 && prevAcked >= 0 && t > prevT && in.BytesAcked >= prevAcked {
					pt.ThroughputBps = model.F(float64(in.BytesAcked-prevAcked) * 8 / ((t - prevT) / 1000))
				}
				prevAcked, prevT = in.BytesAcked, t
				rt := in.RetransTot
				mu.Lock()
				ssPoints = append(ssPoints, pt)
				lastRetrans = &rt
				mu.Unlock()
				emit(map[string]any{"type": "metric", "t": t, "throughputBps": pt.ThroughputBps, "latencyMs": pt.RTTMs, "cwndBytes": pt.CwndBytes, "protocol": p.Protocol})
			}
		}()
	} else {
		close(samplerDone)
	}
	samples, cliErr := s.collectSamples(runCtx, emit, proto, benchArgs(proto, spec.MaxRequests, 1, 8<<20, 0, true), 1)
	close(stopSampler)
	<-samplerDone
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if cliErr != nil {
		res.Notes = append(res.Notes, "client: "+cliErr.Error())
	}
	var bytes int64
	for _, sm := range samples {
		if sm.OK {
			bytes += sm.Bytes
		}
	}
	if wall := batchWallMs(samples); wall > 0 && bytes > 0 {
		res.Summary.GoodputBps = model.F(float64(bytes*8) / (wall / 1000))
	}
	if proto == spec.H2 {
		mu.Lock()
		res.Series = append(res.Series, ssPoints...)
		res.Summary.Retransmissions = lastRetrans
		mu.Unlock()
	} else {
		metrics, lost := readServerQlog(filepath.Join(s.dir, "qlog"))
		for _, m := range downsample(metrics, 600) {
			res.Series = append(res.Series, SeriesPoint{T: m.T, RTTMs: m.SmoothedRTTMs, CwndBytes: m.CwndBytes, BytesInFlight: m.BytesInFlight})
		}
		for _, sm := range samples {
			if sm.OK && sm.TotalMs != nil && *sm.TotalMs > 0 {
				res.Series = append(res.Series, SeriesPoint{T: sm.T + *sm.TotalMs, ThroughputBps: model.F(float64(sm.Bytes*8) / (*sm.TotalMs / 1000))})
			}
		}
		res.Notes = append(res.Notes, fmt.Sprintf("Server qlog declared %d packets lost; lost packets are not the same as retransmitted bytes, so the retransmission summary is left empty for QUIC.", lost))
		if len(metrics) == 0 {
			res.Notes = append(res.Notes, "No recovery:metrics_updated events were found in the server qlog; cwnd series unavailable.")
		}
	}
	closeFn()
	emit(map[string]any{"type": "result", "result": res})
	return nil
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func readServerQlog(dir string) ([]qlogMetric, int) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, 0
	}
	var all []qlogMetric
	lost := 0
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		f, err := os.Open(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		data, _ := io.ReadAll(io.LimitReader(f, 64<<20))
		f.Close()
		m, l := parseQlog(data)
		all = append(all, m...)
		lost += l
	}
	return all, lost
}

func downsample(m []qlogMetric, n int) []qlogMetric {
	if len(m) <= n {
		return m
	}
	out := make([]qlogMetric, 0, n)
	step := float64(len(m)) / float64(n)
	for i := 0; i < n; i++ {
		out = append(out, m[int(float64(i)*step)])
	}
	return out
}
