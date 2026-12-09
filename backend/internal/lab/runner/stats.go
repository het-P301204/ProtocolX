package runner

import (
	"math"
	"sort"

	"protocolx/internal/model"
)

// computeStats summarises samples. Percentiles use linear interpolation and are
// left null when the sample is too small to interpret usefully (P90 < 10,
// P95 < 20, P99 < 100 samples).
func computeStats(vals []float64) model.Stats {
	s := model.Stats{N: len(vals)}
	if len(vals) == 0 {
		return s
	}
	v := append([]float64(nil), vals...)
	sort.Float64s(v)
	sum := 0.0
	for _, x := range v {
		sum += x
	}
	mean := sum / float64(len(v))
	s.Min, s.Max, s.Mean = model.F(v[0]), model.F(v[len(v)-1]), model.F(mean)
	med := pct(v, 50)
	s.Median, s.P50 = model.F(med), model.F(med)
	if len(v) > 1 {
		ss := 0.0
		for _, x := range v {
			ss += (x - mean) * (x - mean)
		}
		s.Stddev = model.F(math.Sqrt(ss / float64(len(v)-1)))
	}
	if len(v) >= 10 {
		s.P90 = model.F(pct(v, 90))
	}
	if len(v) >= 20 {
		s.P95 = model.F(pct(v, 95))
	}
	if len(v) >= 100 {
		s.P99 = model.F(pct(v, 99))
	}
	return s
}

func pct(sorted []float64, p float64) float64 {
	if len(sorted) == 1 {
		return sorted[0]
	}
	rank := p / 100 * float64(len(sorted)-1)
	lo := int(math.Floor(rank))
	hi := int(math.Ceil(rank))
	frac := rank - float64(lo)
	return sorted[lo] + (sorted[hi]-sorted[lo])*frac
}

// meanAbsDelta is the mean absolute difference between consecutive values,
// used as the observed request-latency jitter.
func meanAbsDelta(vals []float64) *float64 {
	if len(vals) < 2 {
		return nil
	}
	sum := 0.0
	for i := 1; i < len(vals); i++ {
		sum += math.Abs(vals[i] - vals[i-1])
	}
	return model.F(sum / float64(len(vals)-1))
}
