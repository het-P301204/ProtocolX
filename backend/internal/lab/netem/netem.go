// Package netem converts validated impairments into tc(8) argument vectors and
// verifies the configuration the kernel actually applied. It never builds shell
// strings: every function returns []string for exec.Command.
//
// Direction model: the impairment router (namespace px-rtr) has one veth facing
// the client and one facing the server. netem shapes EGRESS only, so:
//   - egress on the client-facing veth = DOWNLINK (server → client), rate = RateKbitDown
//   - egress on the server-facing veth = UPLINK   (client → server), rate = RateKbitUp
//
// Delay, jitter, loss, duplication and reordering are applied in both
// directions, so the added round-trip delay is 2 × DelayMs.
package netem

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strconv"

	"protocolx/internal/model"
)

// Direction selects which rate limit applies.
type Direction int

const (
	Downlink Direction = iota // server → client
	Uplink                    // client → server
)

func (d Direction) String() string {
	if d == Uplink {
		return "uplink"
	}
	return "downlink"
}

var devRe = regexp.MustCompile(`^px-[a-z0-9-]{1,11}$`)

// ValidDevice reports whether dev is a ProtocolX lab interface name. Only
// these names are ever passed to tc, so the host's own interfaces cannot be
// targeted.
func ValidDevice(dev string) bool { return devRe.MatchString(dev) }

func num(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

// NetemArgs returns the arguments (excluding the leading "tc" binary) that
// replace the root qdisc of dev with netem. The impairment must already have
// passed spec.ValidateImpairment.
func NetemArgs(dev string, im model.Impairment, dir Direction) ([]string, error) {
	if !ValidDevice(dev) {
		return nil, fmt.Errorf("netem: refusing non-lab device %q", dev)
	}
	args := []string{"qdisc", "replace", "dev", dev, "root", "netem"}
	if im.QueueLimitPackets != nil {
		args = append(args, "limit", strconv.Itoa(*im.QueueLimitPackets))
	}
	if im.DelayMs > 0 || im.JitterMs > 0 {
		args = append(args, "delay", num(im.DelayMs)+"ms")
		if im.JitterMs > 0 {
			args = append(args, num(im.JitterMs)+"ms")
		}
	}
	if im.LossPct > 0 {
		args = append(args, "loss", "random", num(im.LossPct)+"%")
	}
	if im.DuplicatePct > 0 {
		args = append(args, "duplicate", num(im.DuplicatePct)+"%")
	}
	if im.ReorderPct > 0 {
		// Packets selected for reordering are sent immediately; the rest wait
		// DelayMs. A 50% correlation keeps reordering bursty, as netem documents.
		args = append(args, "reorder", num(im.ReorderPct)+"%", "50%")
	}
	rate := im.RateKbitDown
	if dir == Uplink {
		rate = im.RateKbitUp
	}
	if rate != nil {
		args = append(args, "rate", strconv.Itoa(*rate)+"kbit")
	}
	return args, nil
}

// ClearArgs removes the root qdisc from dev (restoring the default).
func ClearArgs(dev string) ([]string, error) {
	if !ValidDevice(dev) {
		return nil, fmt.Errorf("netem: refusing non-lab device %q", dev)
	}
	return []string{"qdisc", "del", "dev", dev, "root"}, nil
}

// ShowArgs returns arguments for `tc -j [-s] qdisc show dev X`.
func ShowArgs(dev string, stats bool) ([]string, error) {
	if !ValidDevice(dev) {
		return nil, fmt.Errorf("netem: refusing non-lab device %q", dev)
	}
	if stats {
		return []string{"-s", "-j", "qdisc", "show", "dev", dev}, nil
	}
	return []string{"-j", "qdisc", "show", "dev", dev}, nil
}

// Applied is the netem configuration reported back by the kernel.
type Applied struct {
	Kind         string   `json:"kind"`
	DelayMs      float64  `json:"delayMs"`
	JitterMs     float64  `json:"jitterMs"`
	LossPct      float64  `json:"lossPct"`
	DuplicatePct float64  `json:"duplicatePct"`
	ReorderPct   float64  `json:"reorderPct"`
	RateKbit     *float64 `json:"rateKbit"`
	Limit        *int     `json:"limit"`
}

// QdiscStats are counters from `tc -s -j qdisc show`.
type QdiscStats struct {
	Bytes      int64 `json:"bytes"`
	Packets    int64 `json:"packets"`
	Drops      int64 `json:"drops"`
	Overlimits int64 `json:"overlimits"`
	Requeues   int64 `json:"requeues"`
}

type tcQdisc struct {
	Kind       string         `json:"kind"`
	Root       bool           `json:"root"`
	Options    map[string]any `json:"options"`
	Bytes      *int64         `json:"bytes"`
	Packets    *int64         `json:"packets"`
	Drops      *int64         `json:"drops"`
	Overlimits *int64         `json:"overlimits"`
	Requeues   *int64         `json:"requeues"`
}

func rootQdisc(out []byte) (*tcQdisc, error) {
	var qs []tcQdisc
	if err := json.Unmarshal(out, &qs); err != nil {
		return nil, fmt.Errorf("netem: parse tc json: %w", err)
	}
	for i := range qs {
		if qs[i].Root {
			return &qs[i], nil
		}
	}
	if len(qs) > 0 {
		return &qs[0], nil
	}
	return nil, fmt.Errorf("netem: no qdisc reported")
}

func getF(m map[string]any, keys ...string) (float64, bool) {
	var cur any = m
	for _, k := range keys {
		mm, ok := cur.(map[string]any)
		if !ok {
			return 0, false
		}
		cur, ok = mm[k]
		if !ok {
			return 0, false
		}
	}
	f, ok := cur.(float64)
	return f, ok
}

// ParseShow parses `tc -j qdisc show dev X` output. iproute2 reports delay and
// jitter in seconds, probabilities as fractions and rate in bytes per second.
func ParseShow(out []byte) (Applied, error) {
	q, err := rootQdisc(out)
	if err != nil {
		return Applied{}, err
	}
	a := Applied{Kind: q.Kind}
	if q.Kind != "netem" {
		return a, nil
	}
	o := q.Options
	if v, ok := getF(o, "delay", "delay"); ok {
		a.DelayMs = v * 1000
	}
	if v, ok := getF(o, "delay", "jitter"); ok {
		a.JitterMs = v * 1000
	}
	if v, ok := getF(o, "loss-random", "loss"); ok {
		a.LossPct = v * 100
	}
	if v, ok := getF(o, "duplicate", "duplicate"); ok {
		a.DuplicatePct = v * 100
	}
	if v, ok := getF(o, "reorder", "reorder"); ok {
		a.ReorderPct = v * 100
	}
	if v, ok := getF(o, "rate", "rate"); ok && v > 0 {
		kbit := v * 8 / 1000
		a.RateKbit = &kbit
	}
	if v, ok := getF(o, "limit"); ok {
		l := int(v)
		a.Limit = &l
	}
	return a, nil
}

// ParseStats parses `tc -s -j qdisc show dev X` counters for the root qdisc.
func ParseStats(out []byte) (QdiscStats, error) {
	q, err := rootQdisc(out)
	if err != nil {
		return QdiscStats{}, err
	}
	var s QdiscStats
	deref := func(p *int64) int64 {
		if p == nil {
			return 0
		}
		return *p
	}
	s.Bytes, s.Packets, s.Drops = deref(q.Bytes), deref(q.Packets), deref(q.Drops)
	s.Overlimits, s.Requeues = deref(q.Overlimits), deref(q.Requeues)
	return s, nil
}

// Verify compares what the kernel applied with what was requested. It returns
// a list of mismatches; an empty list means the configuration is confirmed.
// Tolerances absorb tc's internal tick/rounding conversions.
func Verify(want model.Impairment, dir Direction, got Applied) []string {
	var bad []string
	if spec := want; isZero(spec) {
		return nil
	}
	if got.Kind != "netem" {
		return []string{fmt.Sprintf("root qdisc is %q, expected netem", got.Kind)}
	}
	near := func(name string, w, g, tol float64) {
		if math.Abs(w-g) > tol {
			bad = append(bad, fmt.Sprintf("%s: requested %g, kernel reports %g", name, w, g))
		}
	}
	near("delayMs", want.DelayMs, got.DelayMs, 0.05+want.DelayMs*0.01)
	near("jitterMs", want.JitterMs, got.JitterMs, 0.05+want.JitterMs*0.01)
	near("lossPct", want.LossPct, got.LossPct, 0.01)
	near("duplicatePct", want.DuplicatePct, got.DuplicatePct, 0.01)
	near("reorderPct", want.ReorderPct, got.ReorderPct, 0.01)
	rate := want.RateKbitDown
	if dir == Uplink {
		rate = want.RateKbitUp
	}
	switch {
	case rate != nil && got.RateKbit == nil:
		bad = append(bad, "rate: requested but not reported by kernel")
	case rate != nil:
		near("rateKbit", float64(*rate), *got.RateKbit, float64(*rate)*0.01+1)
	}
	if want.QueueLimitPackets != nil && (got.Limit == nil || *got.Limit != *want.QueueLimitPackets) {
		bad = append(bad, "limit: kernel value differs from requested queue length")
	}
	return bad
}

func isZero(im model.Impairment) bool {
	return im.DelayMs == 0 && im.JitterMs == 0 && im.LossPct == 0 && im.DuplicatePct == 0 &&
		im.ReorderPct == 0 && im.RateKbitDown == nil && im.RateKbitUp == nil && im.QueueLimitPackets == nil
}

// Describe renders the applied netem config for display (not for execution).
func Describe(a Applied) string {
	if a.Kind != "netem" {
		return a.Kind
	}
	s := fmt.Sprintf("netem delay %gms jitter %gms loss %g%% dup %g%% reorder %g%%",
		round(a.DelayMs), round(a.JitterMs), round(a.LossPct), round(a.DuplicatePct), round(a.ReorderPct))
	if a.RateKbit != nil {
		s += fmt.Sprintf(" rate %gkbit", round(*a.RateKbit))
	}
	if a.Limit != nil {
		s += fmt.Sprintf(" limit %d", *a.Limit)
	}
	return s
}

func round(v float64) float64 { return math.Round(v*1000) / 1000 }
