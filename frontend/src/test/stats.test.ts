import { describe, expect, it } from "vitest";
import { computeStats, histogram, percentileSupported, quantile, sampleNote, successRate } from "@/lib/stats";

describe("stats", () => {
  it("computes stats ignoring missing values", () => {
    const s = computeStats([1, 2, null, 3, undefined, 4, NaN]);
    expect(s.n).toBe(4);
    expect(s.min).toBe(1);
    expect(s.max).toBe(4);
    expect(s.mean).toBe(2.5);
    expect(s.median).toBe(2.5);
    expect(s.stddev).toBeCloseTo(1.2910, 3);
  });

  it("returns nulls, not zeros, for an empty sample", () => {
    const s = computeStats([]);
    expect(s.n).toBe(0);
    expect(s.mean).toBeNull();
    expect(s.p95).toBeNull();
  });

  it("interpolates quantiles linearly", () => {
    expect(quantile([10, 20, 30, 40], 0.5)).toBe(25);
    expect(quantile([10], 0.99)).toBe(10);
    expect(Number.isNaN(quantile([], 0.5))).toBe(true);
  });

  it("warns about small samples and gates percentiles", () => {
    expect(sampleNote(0)).toMatch(/No samples/);
    expect(sampleNote(1)).toMatch(/1 sample /);
    expect(sampleNote(20)).toMatch(/unstable/);
    expect(sampleNote(50)).toMatch(/p99/);
    expect(sampleNote(200)).toBeNull();
    expect(percentileSupported("p99", 99)).toBe(false);
    expect(percentileSupported("p99", 100)).toBe(true);
    expect(percentileSupported("p95", 9)).toBe(false);
    expect(percentileSupported("p50", 1)).toBe(true);
  });

  it("bins a histogram and keeps every value", () => {
    const bins = histogram([0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10], 5);
    expect(bins).toHaveLength(5);
    expect(bins.reduce((a, b) => a + b.count, 0)).toBe(11);
    expect(histogram([], 5)).toEqual([]);
    expect(histogram([3, 3, 3])).toHaveLength(1);
  });

  it("reports success rate as null when nothing ran", () => {
    expect(successRate(0, 0)).toBeNull();
    expect(successRate(3, 4)).toBe(0.75);
  });
});
