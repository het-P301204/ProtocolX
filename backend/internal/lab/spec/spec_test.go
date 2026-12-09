package spec

import (
	"errors"
	"math"
	"strings"
	"testing"

	"protocolx/internal/model"
)

func okWorkload() model.Workload {
	return model.Workload{Requests: 10, Concurrency: 2, PayloadBytes: 1024, Warmup: 1, DurationSec: 30}
}

func TestValidateImpairmentEdges(t *testing.T) {
	cases := []struct {
		name string
		im   model.Impairment
		bad  string
	}{
		{"zero", model.Impairment{}, ""},
		{"max", model.Impairment{DelayMs: 2000, JitterMs: 500, LossPct: 30, DuplicatePct: 10, ReorderPct: 25,
			RateKbitDown: ip(1_000_000), RateKbitUp: ip(64), QueueLimitPackets: ip(10_000)}, ""},
		{"delay over", model.Impairment{DelayMs: 2000.1}, "delayMs"},
		{"negative delay", model.Impairment{DelayMs: -1}, "delayMs"},
		{"nan", model.Impairment{LossPct: math.NaN()}, "lossPct"},
		{"inf", model.Impairment{DelayMs: math.Inf(1)}, "delayMs"},
		{"loss over", model.Impairment{LossPct: 30.5}, "lossPct"},
		{"dup over", model.Impairment{DuplicatePct: 11}, "duplicatePct"},
		{"reorder without delay", model.Impairment{ReorderPct: 5}, "reorderPct requires"},
		{"jitter exceeds delay", model.Impairment{DelayMs: 10, JitterMs: 20}, "must not exceed delayMs"},
		{"rate under", model.Impairment{RateKbitDown: ip(63)}, "rateKbitDown"},
		{"rate over", model.Impairment{RateKbitUp: ip(1_000_001)}, "rateKbitUp"},
		{"queue under", model.Impairment{QueueLimitPackets: ip(9)}, "queueLimitPackets"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateImpairment(tc.im)
			if tc.bad == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.bad) {
				t.Fatalf("want error containing %q, got %v", tc.bad, err)
			}
			var ve *ValidationError
			if !errors.As(err, &ve) {
				t.Fatalf("want *ValidationError")
			}
		})
	}
}

func TestValidateWorkloadEdges(t *testing.T) {
	w := okWorkload()
	if err := ValidateWorkload(w); err != nil {
		t.Fatal(err)
	}
	bad := []model.Workload{
		{Requests: 0, Concurrency: 1, DurationSec: 1},
		{Requests: 2001, Concurrency: 1, DurationSec: 1},
		{Requests: 10, Concurrency: 65, DurationSec: 1},
		{Requests: 10, Concurrency: 0, DurationSec: 1},
		{Requests: 10, Concurrency: 1, DurationSec: 301},
		{Requests: 10, Concurrency: 1, DurationSec: 0},
		{Requests: 10, Concurrency: 1, DurationSec: 1, PayloadBytes: MaxPayloadBytes + 1},
		{Requests: 10, Concurrency: 1, DurationSec: 1, Warmup: 51},
		{Requests: 2, Concurrency: 3, DurationSec: 1},
	}
	for i, b := range bad {
		if ValidateWorkload(b) == nil {
			t.Errorf("case %d should fail: %+v", i, b)
		}
	}
	max := model.Workload{Requests: 2000, Concurrency: 64, PayloadBytes: MaxPayloadBytes, Warmup: 50, DurationSec: 300}
	if err := ValidateWorkload(max); err != nil {
		t.Fatal(err)
	}
}

func TestNetSimRequestCollectsAllProblems(t *testing.T) {
	r := NetSimRequest{Protocol: "h4", ProfileID: "nope", Impairment: model.Impairment{LossPct: 99}, Workload: model.Workload{}}
	err := r.Validate()
	var ve *ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("want ValidationError, got %v", err)
	}
	if len(ve.Problems) < 4 {
		t.Fatalf("expected several problems, got %v", ve.Problems)
	}
	good := NetSimRequest{Protocol: H3, ProfileID: "mobile-4g", Impairment: model.Impairment{DelayMs: 20}, Workload: okWorkload()}
	if err := good.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestBenchRequest(t *testing.T) {
	good := BenchRequest{Protocols: []Protocol{H1, H2, H3}, Scenario: "fresh", Iterations: 10, Concurrency: 1, Order: "alternate"}
	if err := good.Validate(); err != nil {
		t.Fatal(err)
	}
	dup := good
	dup.Protocols = []Protocol{H1, H1}
	if dup.Validate() == nil {
		t.Fatal("duplicate protocols should fail")
	}
	none := good
	none.Protocols = nil
	if none.Validate() == nil {
		t.Fatal("empty protocols should fail")
	}
	badOrder := good
	badOrder.Order = "chaos"
	if badOrder.Validate() == nil {
		t.Fatal("bad order should fail")
	}
}

func TestOtherRequests(t *testing.T) {
	if (HandshakeRequest{Mode: "h3"}).Validate() != nil {
		t.Fatal("h3 handshake valid")
	}
	if (HandshakeRequest{Mode: "rm -rf"}).Validate() == nil {
		t.Fatal("bad mode accepted")
	}
	if (CongestionRequest{Protocol: "tcp", Algorithm: "bbr"}).Validate() != nil {
		t.Fatal("tcp bbr valid")
	}
	if (CongestionRequest{Protocol: "udp", Algorithm: "vegas"}).Validate() == nil {
		t.Fatal("bad congestion accepted")
	}
	if (MigrationRequest{Transfer: "bulk", PathSwitchAfterMs: 2000}).Validate() != nil {
		t.Fatal("migration valid")
	}
	if (MigrationRequest{PathSwitchAfterMs: 10}).Validate() == nil {
		t.Fatal("too-early switch accepted")
	}
	if (CaptureRequest{Mode: "h3", DurationSec: 61}).Validate() == nil {
		t.Fatal("long capture accepted")
	}
}

func TestProfilesAreValidAndIllustrative(t *testing.T) {
	ps := Profiles()
	if len(ps) != 10 {
		t.Fatalf("want 10 presets, got %d", len(ps))
	}
	for _, p := range ps {
		if !p.Illustrative {
			t.Errorf("%s not illustrative", p.ID)
		}
		if err := ValidateImpairment(p.Impairment); err != nil {
			t.Errorf("%s invalid: %v", p.ID, err)
		}
		if p.RTTTargetMs != 2*p.Impairment.DelayMs {
			t.Errorf("%s rtt target wrong", p.ID)
		}
	}
	sat, ok := ProfileByID("satellite")
	if !ok || sat.RTTTargetMs != 600 {
		t.Fatalf("satellite rtt = %v", sat.RTTTargetMs)
	}
	// Mutating the copy must not change the presets.
	ps[0].Name = "x"
	if p, _ := ProfileByID(ps[0].ID); p.Name == "x" {
		t.Fatal("Profiles returned shared slice")
	}
	if !IsZero(model.Impairment{}) || IsZero(sat.Impairment) {
		t.Fatal("IsZero wrong")
	}
}
