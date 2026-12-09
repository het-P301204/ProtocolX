// Package model holds the JSON types shared across ProtocolX packages.
// Field names follow docs/API.md exactly. Pointer fields serialise as null
// when a value was not observable; null never means zero.
package model

import "time"

type Evidence string

const (
	EvidenceObserved    Evidence = "observed"
	EvidenceEndpoint    Evidence = "endpoint-telemetry"
	EvidenceQlog        Evidence = "qlog"
	EvidencePcap        Evidence = "pcap"
	EvidenceDNS         Evidence = "dns"
	EvidenceIllustrated Evidence = "illustrated"
	EvidencePrerecorded Evidence = "prerecorded"
)

type Confidence string

const (
	ConfidenceHigh   Confidence = "high"
	ConfidenceMedium Confidence = "medium"
	ConfidenceLow    Confidence = "low"
)

type CapabilityStatus string

const (
	CapAvailable   CapabilityStatus = "available"
	CapUnavailable CapabilityStatus = "unavailable"
	CapDegraded    CapabilityStatus = "degraded"
	CapUnknown     CapabilityStatus = "unknown"
)

type Capability struct {
	ID          string           `json:"id"`
	Name        string           `json:"name"`
	Status      CapabilityStatus `json:"status"`
	Detail      string           `json:"detail"`
	Requirement string           `json:"requirement,omitempty"`
	CheckedAt   time.Time        `json:"checkedAt"`
}

// ProtocolEvent is the normalised event schema used by every visualiser.
type ProtocolEvent struct {
	ID           string         `json:"id"`
	T            float64        `json:"t"`
	At           *time.Time     `json:"at,omitempty"`
	Protocol     string         `json:"protocol"`
	Type         string         `json:"type"`
	Direction    string         `json:"direction"`
	Src          string         `json:"src,omitempty"`
	Dst          string         `json:"dst,omitempty"`
	PacketNumber *int64         `json:"packetNumber"`
	PacketType   *string        `json:"packetType"`
	StreamID     *int64         `json:"streamId"`
	Frames       []string       `json:"frames"`
	Size         *int64         `json:"size"`
	ConnectionID *string        `json:"connectionId"`
	Detail       map[string]any `json:"detail,omitempty"`
	Evidence     Evidence       `json:"evidence"`
	Confidence   Confidence     `json:"confidence"`
	Visibility   string         `json:"visibility"` // passive | client | server | decrypted-lab
}

const (
	DirC2S   = "client_to_server"
	DirS2C   = "server_to_client"
	DirLocal = "local"
)

type Stats struct {
	N      int      `json:"n"`
	Min    *float64 `json:"min"`
	Max    *float64 `json:"max"`
	Mean   *float64 `json:"mean"`
	Median *float64 `json:"median"`
	Stddev *float64 `json:"stddev"`
	P50    *float64 `json:"p50"`
	P90    *float64 `json:"p90"`
	P95    *float64 `json:"p95"`
	P99    *float64 `json:"p99"`
}

// Impairment mirrors docs/API.md. Validation lives in internal/lab/spec.
type Impairment struct {
	DelayMs           float64 `json:"delayMs"`
	JitterMs          float64 `json:"jitterMs"`
	LossPct           float64 `json:"lossPct"`
	DuplicatePct      float64 `json:"duplicatePct"`
	ReorderPct        float64 `json:"reorderPct"`
	RateKbitDown      *int    `json:"rateKbitDown"`
	RateKbitUp        *int    `json:"rateKbitUp"`
	QueueLimitPackets *int    `json:"queueLimitPackets"`
}

type Workload struct {
	Requests         int  `json:"requests"`
	Concurrency      int  `json:"concurrency"`
	PayloadBytes     int  `json:"payloadBytes"`
	Warmup           int  `json:"warmup"`
	DurationSec      int  `json:"durationSec"`
	ReuseConnections bool `json:"reuseConnections"`
}

type Environment struct {
	GoVersion  string      `json:"goVersion"`
	OS         string      `json:"os"`
	Arch       string      `json:"arch"`
	QuicGo     string      `json:"quicGo"`
	Hostname   string      `json:"hostname,omitempty"`
	Profile    string      `json:"profile"`
	Network    string      `json:"network"` // loopback | netns-netem
	Impairment *Impairment `json:"impairment"`
}

// F returns a pointer to v (helper for nullable floats).
func F(v float64) *float64 { return &v }

// I64 returns a pointer to v.
func I64(v int64) *int64 { return &v }

// S returns a pointer to v.
func S(v string) *string { return &v }
