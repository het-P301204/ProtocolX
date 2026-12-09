// Package stats computes descriptive statistics over measured samples.
package stats

import (
	"math"
	"sort"

	"protocolx/internal/model"
)

// Compute returns descriptive statistics. Percentiles use linear interpolation
// between closest ranks. P99 is only reported when n >= 100 and P95 when n >= 20,
// because smaller samples do not support a useful interpretation.
func Compute(xs []float64) model.Stats {
	s := model.Stats{N: len(xs)}
	if len(xs) == 0 {
		return s
	}
	v := append([]float64(nil), xs...)
	sort.Float64s(v)
	sum := 0.0
	for _, x := range v {
		sum += x
	}
	mean := sum / float64(len(v))
	ss := 0.0
	for _, x := range v {
		ss += (x - mean) * (x - mean)
	}
	s.Min, s.Max, s.Mean = model.F(v[0]), model.F(v[len(v)-1]), model.F(mean)
	if len(v) > 1 {
		s.Stddev = model.F(math.Sqrt(ss / float64(len(v)-1)))
	}
	med := Percentile(v, 50)
	s.Median, s.P50 = model.F(med), model.F(med)
	if len(v) >= 10 {
		s.P90 = model.F(Percentile(v, 90))
	}
	if len(v) >= 20 {
		s.P95 = model.F(Percentile(v, 95))
	}
	if len(v) >= 100 {
		s.P99 = model.F(Percentile(v, 99))
	}
	return s
}

// Percentile expects sorted input.
func Percentile(sorted []float64, p float64) float64 {
	if len(sorted) == 0 {
		return math.NaN()
	}
	if len(sorted) == 1 {
		return sorted[0]
	}
	rank := p / 100 * float64(len(sorted)-1)
	lo := int(math.Floor(rank))
	hi := int(math.Ceil(rank))
	if lo == hi {
		return sorted[lo]
	}
	return sorted[lo] + (sorted[hi]-sorted[lo])*(rank-float64(lo))
}

// Values extracts non-nil values from optional samples.
func Values(ps []*float64) []float64 {
	out := make([]float64, 0, len(ps))
	for _, p := range ps {
		if p != nil && !math.IsNaN(*p) {
			out = append(out, *p)
		}
	}
	return out
}
