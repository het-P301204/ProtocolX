package spec

import "protocolx/internal/model"

// NetworkProfile is an editable preset. Every preset is an illustrative
// laboratory condition, not a measurement of any real network.
type NetworkProfile struct {
	ID           string           `json:"id"`
	Name         string           `json:"name"`
	Description  string           `json:"description"`
	Impairment   model.Impairment `json:"impairment"`
	RTTTargetMs  float64          `json:"rttTargetMs"`
	Illustrative bool             `json:"illustrative"`
}

func ip(v int) *int { return &v }

var profiles = []NetworkProfile{
	{ID: "lan", Name: "Local area network", Description: "Wired LAN: sub-millisecond delay, no loss.",
		Impairment: model.Impairment{DelayMs: 0.5, RateKbitDown: ip(1_000_000), RateKbitUp: ip(1_000_000)}},
	{ID: "broadband", Name: "High-speed broadband", Description: "Fibre/cable-like: 10 ms one-way, ample bandwidth.",
		Impairment: model.Impairment{DelayMs: 10, JitterMs: 1, RateKbitDown: ip(300_000), RateKbitUp: ip(50_000)}},
	{ID: "public-wifi", Name: "Public Wi-Fi", Description: "Shared hotspot: moderate delay, jitter and light loss.",
		Impairment: model.Impairment{DelayMs: 25, JitterMs: 8, LossPct: 0.5, RateKbitDown: ip(20_000), RateKbitUp: ip(5_000)}},
	{ID: "congested-wifi", Name: "Congested Wi-Fi", Description: "Busy access point: high jitter, loss and a small queue.",
		Impairment: model.Impairment{DelayMs: 40, JitterMs: 25, LossPct: 2, ReorderPct: 1, RateKbitDown: ip(5_000), RateKbitUp: ip(1_000), QueueLimitPackets: ip(100)}},
	{ID: "mobile-4g", Name: "Mobile 4G-like", Description: "4G-like cellular conditions.",
		Impairment: model.Impairment{DelayMs: 35, JitterMs: 10, LossPct: 0.5, RateKbitDown: ip(20_000), RateKbitUp: ip(8_000)}},
	{ID: "mobile-5g", Name: "Mobile 5G-like", Description: "5G-like cellular conditions (sub-6 GHz).",
		Impairment: model.Impairment{DelayMs: 15, JitterMs: 4, LossPct: 0.1, RateKbitDown: ip(150_000), RateKbitUp: ip(30_000)}},
	{ID: "satellite", Name: "High-latency satellite-like", Description: "Geostationary-like path: ~600 ms RTT.",
		Impairment: model.Impairment{DelayMs: 300, JitterMs: 15, LossPct: 0.5, RateKbitDown: ip(15_000), RateKbitUp: ip(3_000)}},
	{ID: "high-loss", Name: "High packet loss", Description: "Stable delay with 5% random loss.",
		Impairment: model.Impairment{DelayMs: 20, LossPct: 5}},
	{ID: "unstable", Name: "Unstable network", Description: "Heavy jitter, loss, duplication and reordering.",
		Impairment: model.Impairment{DelayMs: 60, JitterMs: 40, LossPct: 3, DuplicatePct: 1, ReorderPct: 5, RateKbitDown: ip(4_000), RateKbitUp: ip(1_000)}},
	{ID: "custom", Name: "Custom configuration", Description: "Start from zero and set every parameter yourself.",
		Impairment: model.Impairment{}},
}

func init() {
	for i := range profiles {
		profiles[i].Illustrative = true
		profiles[i].RTTTargetMs = RTTTargetMs(profiles[i].Impairment)
	}
}

// Profiles returns copies of the preset profiles.
func Profiles() []NetworkProfile {
	out := make([]NetworkProfile, len(profiles))
	copy(out, profiles)
	return out
}

// ProfileByID finds a preset.
func ProfileByID(id string) (NetworkProfile, bool) {
	for _, p := range profiles {
		if p.ID == id {
			return p, true
		}
	}
	return NetworkProfile{}, false
}
