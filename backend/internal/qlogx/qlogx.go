// Package qlogx records quic-go qlog traces in memory and converts qlog
// (JSON-SEQ .sqlog or JSON .qlog) into normalised ProtocolEvents.
package qlogx

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/quic-go/quic-go"
	"github.com/quic-go/quic-go/qlogwriter"

	"protocolx/internal/model"
)

// Collector stores qlog traces for every connection created with its Tracer.
type Collector struct {
	mu     sync.Mutex
	traces []*memTrace
	limit  int
}

type memTrace struct {
	isClient bool
	odcid    string
	mu       sync.Mutex
	buf      bytes.Buffer
	closed   chan struct{}
	limit    int
}

func (m *memTrace) Write(p []byte) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.buf.Len()+len(p) > m.limit {
		return len(p), nil // drop silently beyond the cap; trace is marked truncated by size
	}
	return m.buf.Write(p)
}
func (m *memTrace) Close() error { close(m.closed); return nil }

// NewCollector creates a collector capping each trace at 8 MiB.
func NewCollector() *Collector { return &Collector{limit: 8 << 20} }

// Tracer returns a quic.Config.Tracer function.
func (c *Collector) Tracer() func(context.Context, bool, quic.ConnectionID) qlogwriter.Trace {
	return func(_ context.Context, isClient bool, id quic.ConnectionID) qlogwriter.Trace {
		mt := &memTrace{isClient: isClient, odcid: id.String(), closed: make(chan struct{}), limit: c.limit}
		c.mu.Lock()
		c.traces = append(c.traces, mt)
		c.mu.Unlock()
		fs := qlogwriter.NewConnectionFileSeq(mt, isClient, id)
		go fs.Run()
		return fs
	}
}

// Trace is one finished connection trace.
type Trace struct {
	IsClient bool
	ODCID    string
	Data     []byte
}

// Wait blocks until all traces are closed (connections closed) or ctx ends.
func (c *Collector) Wait(ctx context.Context) []Trace {
	c.mu.Lock()
	ts := append([]*memTrace(nil), c.traces...)
	c.mu.Unlock()
	out := make([]Trace, 0, len(ts))
	for _, t := range ts {
		select {
		case <-t.closed:
		case <-ctx.Done():
		}
		t.mu.Lock()
		out = append(out, Trace{IsClient: t.isClient, ODCID: t.odcid, Data: append([]byte(nil), t.buf.Bytes()...)})
		t.mu.Unlock()
	}
	return out
}

// Raw qlog event as written by quic-go and other qlog producers.
type rawEvent struct {
	Time float64         `json:"time"`
	Name string          `json:"name"`
	Data json.RawMessage `json:"data"`
}

// Summary of transport statistics derived from a trace.
type Summary struct {
	Version             string            `json:"version"`
	ALPN                string            `json:"alpn"`
	PacketsSent         int64             `json:"packetsSent"`
	PacketsReceived     int64             `json:"packetsReceived"`
	PacketsLost         int64             `json:"packetsLost"`
	MinRTTMs            *float64          `json:"minRttMs"`
	SmoothedRTTMs       *float64          `json:"smoothedRttMs"`
	CwndBytes           []Point           `json:"cwnd"`
	HandshakeDoneMs     *float64          `json:"handshakeDoneMs"`
	CloseReason         string            `json:"closeReason"`
	TransportParameters map[string]any    `json:"transportParameters"`
	PathEvents          int               `json:"pathEvents"`
	Retry               bool              `json:"retry"`
	VersionNegotiation  bool              `json:"versionNegotiation"`
	Extra               map[string]string `json:"extra,omitempty"`
}

// Point is a time series sample.
type Point struct {
	T        float64  `json:"t"`
	Cwnd     *float64 `json:"cwnd"`
	InFlight *float64 `json:"bytesInFlight"`
	RTT      *float64 `json:"rttMs"`
}

// Parse converts a qlog document into events. perspective is "client" or
// "server" and determines event direction. Supports JSON-SEQ and JSON formats.
func Parse(data []byte, perspective string) ([]model.ProtocolEvent, Summary, error) {
	return parse(data, perspective, nil)
}

// ParseAligned is like Parse but expresses event times in ms relative to base,
// using the trace's reference_time. This puts client and server traces recorded
// on the same host onto one common timeline.
func ParseAligned(data []byte, perspective string, base time.Time) ([]model.ProtocolEvent, Summary, error) {
	ref, ok := ReferenceTime(data)
	if !ok {
		return parse(data, perspective, nil)
	}
	off := float64(ref.Sub(base).Nanoseconds()) / 1e6
	return parse(data, perspective, &off)
}

// ReferenceTime extracts common_fields.reference_time.wall_clock_time.
func ReferenceTime(data []byte) (time.Time, bool) {
	first := data
	if i := bytes.IndexByte(data[1:], 0x1e); i >= 0 {
		first = data[:i+1]
	}
	var hdr struct {
		Trace struct {
			CommonFields struct {
				ReferenceTime struct {
					Wall string `json:"wall_clock_time"`
				} `json:"reference_time"`
			} `json:"common_fields"`
		} `json:"trace"`
	}
	if err := json.Unmarshal(bytes.Trim(first, "\x1e \n"), &hdr); err != nil {
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339Nano, hdr.Trace.CommonFields.ReferenceTime.Wall)
	return t, err == nil
}

func parse(data []byte, perspective string, offset *float64) ([]model.ProtocolEvent, Summary, error) {
	evs, err := decode(data)
	if err != nil {
		return nil, Summary{}, err
	}
	sum := Summary{TransportParameters: map[string]any{}}
	out := make([]model.ProtocolEvent, 0, len(evs))
	var t0 *float64
	for i, e := range evs {
		if t0 == nil {
			if offset != nil {
				t0 = model.F(-*offset)
			} else {
				t0 = model.F(e.Time)
			}
		}
		rel := e.Time - *t0
		var d map[string]any
		_ = json.Unmarshal(e.Data, &d)
		name := e.Name
		if i := strings.IndexByte(name, ':'); i >= 0 {
			name = name[i+1:]
		}
		pe := model.ProtocolEvent{ID: fmt.Sprintf("q%d", i), T: rel, Protocol: "quic", Type: name,
			Direction: model.DirLocal, Evidence: model.EvidenceQlog, Confidence: model.ConfidenceHigh,
			Visibility: perspective, Detail: map[string]any{}}
		switch name {
		case "packet_sent", "packet_received":
			sent := name == "packet_sent"
			if sent {
				sum.PacketsSent++
			} else {
				sum.PacketsReceived++
			}
			pe.Direction = direction(perspective, sent)
			pe.Src, pe.Dst = endpoints(pe.Direction)
			if h, ok := d["header"].(map[string]any); ok {
				if pt, ok := h["packet_type"].(string); ok {
					pe.PacketType = model.S(pt)
					switch pt {
					case "retry":
						sum.Retry = true
					case "version_negotiation":
						sum.VersionNegotiation = true
					}
				}
				if pn, ok := num(h["packet_number"]); ok {
					pe.PacketNumber = model.I64(int64(pn))
				}
				if dcid, ok := h["dcid"].(string); ok {
					pe.ConnectionID = model.S(dcid)
				}
				if v, ok := h["version"].(string); ok && sum.Version == "" {
					sum.Version = v
				}
			}
			if raw, ok := d["raw"].(map[string]any); ok {
				if l, ok := num(raw["length"]); ok {
					pe.Size = model.I64(int64(l))
				}
			}
			if frames, ok := d["frames"].([]any); ok {
				for _, f := range frames {
					fm, _ := f.(map[string]any)
					ft, _ := fm["frame_type"].(string)
					if ft == "" {
						continue
					}
					pe.Frames = append(pe.Frames, ft)
					if sid, ok := num(fm["stream_id"]); ok && pe.StreamID == nil {
						pe.StreamID = model.I64(int64(sid))
					}
					switch ft {
					case "handshake_done":
						if sum.HandshakeDoneMs == nil {
							sum.HandshakeDoneMs = model.F(rel)
						}
					case "path_challenge", "path_response":
						sum.PathEvents++
						pe.Detail["path"] = ft
					}
				}
			}
		case "packet_lost":
			sum.PacketsLost++
			if h, ok := d["header"].(map[string]any); ok {
				if pn, ok := num(h["packet_number"]); ok {
					pe.PacketNumber = model.I64(int64(pn))
				}
				if pt, ok := h["packet_type"].(string); ok {
					pe.PacketType = model.S(pt)
				}
			}
		case "metrics_updated":
			p := Point{T: rel}
			if v, ok := num(d["min_rtt"]); ok {
				sum.MinRTTMs = model.F(v)
			}
			if v, ok := num(d["smoothed_rtt"]); ok {
				sum.SmoothedRTTMs = model.F(v)
				p.RTT = model.F(v)
			}
			if v, ok := num(d["congestion_window"]); ok {
				p.Cwnd = model.F(v)
			}
			if v, ok := num(d["bytes_in_flight"]); ok {
				p.InFlight = model.F(v)
			}
			if p.Cwnd != nil || p.InFlight != nil || p.RTT != nil {
				sum.CwndBytes = append(sum.CwndBytes, p)
			}
			continue // too frequent to visualise individually
		case "alpn_information":
			if v, ok := d["chosen_alpn"].(map[string]any); ok {
				if s, ok := v["string_value"].(string); ok {
					sum.ALPN = s
				}
			} else if s, ok := d["chosen_alpn"].(string); ok {
				sum.ALPN = s
			}
		case "parameters_set":
			for k, v := range d {
				sum.TransportParameters[k] = v
			}
		case "version_information":
			if v, ok := d["chosen_version"].(string); ok {
				sum.Version = v
			}
		case "connection_closed":
			if b, err := json.Marshal(d); err == nil {
				sum.CloseReason = string(b)
			}
		case "loss_timer_updated", "packet_buffered", "mtu_updated", "key_updated", "key_discarded", "congestion_state_updated":
			// keep as local events
		}
		for k, v := range d {
			if k == "frames" || k == "header" || k == "raw" {
				continue
			}
			pe.Detail[k] = v
		}
		out = append(out, pe)
	}
	return out, sum, nil
}

func direction(perspective string, sent bool) string {
	if (perspective == "client") == sent {
		return model.DirC2S
	}
	return model.DirS2C
}

func endpoints(dir string) (string, string) {
	if dir == model.DirC2S {
		return "client", "server"
	}
	return "server", "client"
}

func num(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case json.Number:
		f, err := x.Float64()
		return f, err == nil
	}
	return 0, false
}

func decode(data []byte) ([]rawEvent, error) {
	data = bytes.TrimSpace(data)
	if len(data) == 0 {
		return nil, fmt.Errorf("empty qlog")
	}
	var evs []rawEvent
	if data[0] == 0x1e || bytes.Contains(data[:min(len(data), 4096)], []byte{0x1e}) {
		for _, rec := range bytes.Split(data, []byte{0x1e}) {
			rec = bytes.TrimSpace(rec)
			if len(rec) == 0 {
				continue
			}
			var e rawEvent
			if err := json.Unmarshal(rec, &e); err != nil {
				continue
			}
			if e.Name != "" {
				evs = append(evs, e)
			}
		}
	} else {
		var doc struct {
			Traces []struct {
				Events []rawEvent `json:"events"`
			} `json:"traces"`
		}
		if err := json.Unmarshal(data, &doc); err != nil {
			return nil, fmt.Errorf("not a qlog document: %w", err)
		}
		for _, t := range doc.Traces {
			evs = append(evs, t.Events...)
		}
	}
	if len(evs) == 0 {
		return nil, fmt.Errorf("no qlog events found")
	}
	sort.SliceStable(evs, func(i, j int) bool { return evs[i].Time < evs[j].Time })
	if len(evs) > 200000 {
		evs = evs[:200000]
	}
	return evs, nil
}
