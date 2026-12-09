package stats

import "testing"

func TestComputeEmpty(t *testing.T) {
	s := Compute(nil)
	if s.N != 0 || s.Mean != nil || s.P50 != nil {
		t.Fatalf("empty input must give nil stats, got %+v", s)
	}
}

func TestComputeBasic(t *testing.T) {
	s := Compute([]float64{4, 1, 3, 2, 5})
	if *s.Min != 1 || *s.Max != 5 || *s.Mean != 3 || *s.Median != 3 {
		t.Fatalf("unexpected %+v", s)
	}
	if s.P90 != nil || s.P95 != nil || s.P99 != nil {
		t.Fatal("tail percentiles must be withheld for small n")
	}
	if *s.Stddev < 1.58 || *s.Stddev > 1.59 {
		t.Fatalf("sample stddev = %v", *s.Stddev)
	}
}

func TestPercentileInterpolation(t *testing.T) {
	v := make([]float64, 100)
	for i := range v {
		v[i] = float64(i + 1)
	}
	s := Compute(v)
	if s.P99 == nil || *s.P99 < 99 || *s.P99 > 99.02 {
		t.Fatalf("p99 = %v", s.P99)
	}
	if got := Percentile([]float64{10, 20}, 50); got != 15 {
		t.Fatalf("p50 interpolation = %v", got)
	}
}
