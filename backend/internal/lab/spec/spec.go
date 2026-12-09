// Package spec defines the typed, validated request specifications accepted by
// the ProtocolX network laboratory. Nothing outside this package should turn
// user input into commands without first passing through Validate.
//
// Latency semantics: Impairment.DelayMs is a ONE-WAY delay. The lab applies it
// on the router's egress in both directions, so the round-trip delay added by
// the lab is 2 × DelayMs (plus any jitter). Use RTTTargetMs to display it.
package spec

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"protocolx/internal/model"
)

// Limits (mirroring docs/API.md).
const (
	MaxDelayMs         = 2000
	MaxJitterMs        = 500
	MaxLossPct         = 30
	MaxDuplicatePct    = 10
	MaxReorderPct      = 25
	MinRateKbit        = 64
	MaxRateKbit        = 1_000_000
	MinQueueLimit      = 10
	MaxQueueLimit      = 10_000
	MaxRequests        = 2000
	MaxConcurrency     = 64
	MaxPayloadBytes    = 50 << 20
	MaxWarmup          = 50
	MaxDurationSec     = 300
	MaxPathSwitchMs    = 60_000
	MinPathSwitchMs    = 100
	DefaultDurationSec = 60
)

// ValidationError lists every problem found, so the UI can show them together.
type ValidationError struct{ Problems []string }

func (e *ValidationError) Error() string {
	return "invalid lab request: " + strings.Join(e.Problems, "; ")
}

type checker struct{ problems []string }

func (c *checker) addf(format string, a ...any) {
	c.problems = append(c.problems, fmt.Sprintf(format, a...))
}

func (c *checker) rangeF(name string, v, lo, hi float64) {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		c.addf("%s must be a finite number", name)
		return
	}
	if v < lo || v > hi {
		c.addf("%s must be between %g and %g (got %g)", name, lo, hi, v)
	}
}

func (c *checker) rangeI(name string, v, lo, hi int) {
	if v < lo || v > hi {
		c.addf("%s must be between %d and %d (got %d)", name, lo, hi, v)
	}
}

func (c *checker) err() error {
	if len(c.problems) == 0 {
		return nil
	}
	return &ValidationError{Problems: c.problems}
}

// ValidateImpairment checks every field against the documented ranges.
func ValidateImpairment(im model.Impairment) error {
	c := &checker{}
	validateImpairment(c, "impairment.", im)
	return c.err()
}

func validateImpairment(c *checker, p string, im model.Impairment) {
	c.rangeF(p+"delayMs", im.DelayMs, 0, MaxDelayMs)
	c.rangeF(p+"jitterMs", im.JitterMs, 0, MaxJitterMs)
	c.rangeF(p+"lossPct", im.LossPct, 0, MaxLossPct)
	c.rangeF(p+"duplicatePct", im.DuplicatePct, 0, MaxDuplicatePct)
	c.rangeF(p+"reorderPct", im.ReorderPct, 0, MaxReorderPct)
	if im.JitterMs > 0 && im.JitterMs > im.DelayMs && !math.IsNaN(im.DelayMs) {
		c.addf("%sjitterMs (%g) must not exceed delayMs (%g); netem would clamp negative delays", p, im.JitterMs, im.DelayMs)
	}
	if im.ReorderPct > 0 && im.DelayMs <= 0 {
		c.addf("%sreorderPct requires delayMs > 0 (netem reorders by sending some packets without the delay)", p)
	}
	if im.RateKbitDown != nil {
		c.rangeI(p+"rateKbitDown", *im.RateKbitDown, MinRateKbit, MaxRateKbit)
	}
	if im.RateKbitUp != nil {
		c.rangeI(p+"rateKbitUp", *im.RateKbitUp, MinRateKbit, MaxRateKbit)
	}
	if im.QueueLimitPackets != nil {
		c.rangeI(p+"queueLimitPackets", *im.QueueLimitPackets, MinQueueLimit, MaxQueueLimit)
	}
}

// ValidateWorkload checks request-count, concurrency and duration bounds.
func ValidateWorkload(w model.Workload) error {
	c := &checker{}
	validateWorkload(c, "workload.", w)
	return c.err()
}

func validateWorkload(c *checker, p string, w model.Workload) {
	c.rangeI(p+"requests", w.Requests, 1, MaxRequests)
	c.rangeI(p+"concurrency", w.Concurrency, 1, MaxConcurrency)
	c.rangeI(p+"payloadBytes", w.PayloadBytes, 0, MaxPayloadBytes)
	c.rangeI(p+"warmup", w.Warmup, 0, MaxWarmup)
	c.rangeI(p+"durationSec", w.DurationSec, 1, MaxDurationSec)
	if w.Concurrency > w.Requests && w.Requests >= 1 {
		c.addf("%sconcurrency (%d) must not exceed requests (%d)", p, w.Concurrency, w.Requests)
	}
}

// Protocol is an HTTP version selector for lab runs.
type Protocol string

const (
	H1 Protocol = "h1"
	H2 Protocol = "h2"
	H3 Protocol = "h3"
)

func validProtocol(p Protocol) bool { return p == H1 || p == H2 || p == H3 }

// NetSimRequest is the body of POST /api/lab/experiments.
type NetSimRequest struct {
	Protocol   Protocol         `json:"protocol"`
	ProfileID  string           `json:"profileId,omitempty"`
	Impairment model.Impairment `json:"impairment"`
	Workload   model.Workload   `json:"workload"`
}

func (r NetSimRequest) Validate() error {
	c := &checker{}
	if !validProtocol(r.Protocol) {
		c.addf("protocol must be one of h1, h2, h3")
	}
	if r.ProfileID != "" {
		if _, ok := ProfileByID(r.ProfileID); !ok {
			c.addf("unknown profileId %q", r.ProfileID)
		}
	}
	validateImpairment(c, "impairment.", r.Impairment)
	validateWorkload(c, "workload.", r.Workload)
	return c.err()
}

// BenchRequest is a lab-side benchmark (identical workload over several protocols
// through the impaired path).
type BenchRequest struct {
	Protocols        []Protocol       `json:"protocols"`
	Scenario         string           `json:"scenario"`
	Iterations       int              `json:"iterations"`
	Warmup           int              `json:"warmup"`
	Concurrency      int              `json:"concurrency"`
	PayloadBytes     int              `json:"payloadBytes"`
	ReuseConnections bool             `json:"reuseConnections"`
	ProfileID        string           `json:"profileId,omitempty"`
	Impairment       model.Impairment `json:"impairment"`
	Order            string           `json:"order"`
}

var validScenarios = map[string]bool{"fresh": true, "warm": true, "sequential": true, "concurrent": true,
	"small": true, "large": true, "many-small": true, "mixed": true}

func (r BenchRequest) Validate() error {
	c := &checker{}
	if len(r.Protocols) == 0 || len(r.Protocols) > 3 {
		c.addf("protocols must list 1 to 3 of h1, h2, h3")
	}
	seen := map[Protocol]bool{}
	for _, p := range r.Protocols {
		if !validProtocol(p) {
			c.addf("unknown protocol %q", p)
		}
		if seen[p] {
			c.addf("duplicate protocol %q", p)
		}
		seen[p] = true
	}
	if r.Scenario != "" && !validScenarios[r.Scenario] {
		c.addf("unknown scenario %q", r.Scenario)
	}
	c.rangeI("iterations", r.Iterations, 1, 1000)
	c.rangeI("warmup", r.Warmup, 0, MaxWarmup)
	c.rangeI("concurrency", r.Concurrency, 1, MaxConcurrency)
	c.rangeI("payloadBytes", r.PayloadBytes, 0, MaxPayloadBytes)
	switch r.Order {
	case "", "alternate", "random", "sequential":
	default:
		c.addf("order must be alternate, random or sequential")
	}
	if r.ProfileID != "" {
		if _, ok := ProfileByID(r.ProfileID); !ok {
			c.addf("unknown profileId %q", r.ProfileID)
		}
	}
	validateImpairment(c, "impairment.", r.Impairment)
	return c.err()
}

// HandshakeRequest asks the lab to capture one handshake through the impaired path.
type HandshakeRequest struct {
	Mode       string           `json:"mode"`
	ProfileID  string           `json:"profileId,omitempty"`
	Impairment model.Impairment `json:"impairment"`
	Capture    bool             `json:"capture"`
}

var validModes = map[string]bool{"tcp-tls12": true, "tcp-tls13": true, "h2-tls13": true, "h3": true,
	"tls13-resumed": true, "h3-resumed": true, "pq-hybrid": true, "classical": true}

func (r HandshakeRequest) Validate() error {
	c := &checker{}
	if !validModes[r.Mode] {
		c.addf("unknown handshake mode %q", r.Mode)
	}
	validateImpairment(c, "impairment.", r.Impairment)
	return c.err()
}

// CongestionRequest is the body of POST /api/lab/congestion.
type CongestionRequest struct {
	Protocol    string           `json:"protocol"`  // tcp | quic
	Algorithm   string           `json:"algorithm"` // cubic | bbr | reno | default
	ProfileID   string           `json:"profileId,omitempty"`
	Impairment  model.Impairment `json:"impairment"`
	DurationSec int              `json:"durationSec"`
}

func (r CongestionRequest) Validate() error {
	c := &checker{}
	if r.Protocol != "tcp" && r.Protocol != "quic" {
		c.addf("protocol must be tcp or quic")
	}
	switch r.Algorithm {
	case "cubic", "bbr", "reno", "default":
	default:
		c.addf("algorithm must be cubic, bbr, reno or default")
	}
	if r.DurationSec != 0 {
		c.rangeI("durationSec", r.DurationSec, 1, 120)
	}
	validateImpairment(c, "impairment.", r.Impairment)
	return c.err()
}

// MigrationRequest is the body of POST /api/lab/migration.
type MigrationRequest struct {
	Transfer          string `json:"transfer"`
	PathSwitchAfterMs int    `json:"pathSwitchAfterMs"`
	CompareTCP        bool   `json:"compareTcp"`
}

func (r MigrationRequest) Validate() error {
	c := &checker{}
	if r.Transfer != "" && r.Transfer != "bulk" {
		c.addf("transfer must be bulk")
	}
	c.rangeI("pathSwitchAfterMs", r.PathSwitchAfterMs, MinPathSwitchMs, MaxPathSwitchMs)
	return c.err()
}

// CaptureRequest captures one handshake-sized exchange on the lab path.
type CaptureRequest struct {
	Mode        string `json:"mode"`
	DurationSec int    `json:"durationSec"`
}

func (r CaptureRequest) Validate() error {
	c := &checker{}
	if r.Mode != "" && !validModes[r.Mode] {
		c.addf("unknown mode %q", r.Mode)
	}
	if r.DurationSec != 0 {
		c.rangeI("durationSec", r.DurationSec, 1, 60)
	}
	return c.err()
}

// RTTTargetMs is the round-trip delay added by the lab: one-way delay applied in
// both directions.
func RTTTargetMs(im model.Impairment) float64 { return 2 * im.DelayMs }

// IsZero reports whether the impairment changes nothing.
func IsZero(im model.Impairment) bool {
	return im.DelayMs == 0 && im.JitterMs == 0 && im.LossPct == 0 && im.DuplicatePct == 0 &&
		im.ReorderPct == 0 && im.RateKbitDown == nil && im.RateKbitUp == nil && im.QueueLimitPackets == nil
}

// ErrBusy is returned when another lab run is already in progress.
var ErrBusy = errors.New("another laboratory run is in progress")
