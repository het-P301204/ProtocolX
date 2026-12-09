import type { Stats } from "./types";

/** Minimum sample count before percentile-based claims are shown without a caution note. */
export const MIN_SAMPLES_FOR_PERCENTILES = 30;
export const MIN_SAMPLES_FOR_P99 = 100;

export function sampleNote(n: number): string | null {
  if (n === 0) return "No samples collected.";
  if (n < 10) return `Only ${n} sample${n === 1 ? "" : "s"} — treat as anecdotal, not a statistical result.`;
  if (n < MIN_SAMPLES_FOR_PERCENTILES)
    return `${n} samples — tail percentiles (p90/p95) are unstable at this sample size.`;
  if (n < MIN_SAMPLES_FOR_P99) return `${n} samples — p99 is not meaningful below ${MIN_SAMPLES_FOR_P99} samples.`;
  return null;
}

/** Whether a given percentile is worth displaying for n samples. */
export function percentileSupported(p: "p50" | "p90" | "p95" | "p99", n: number): boolean {
  if (p === "p50") return n >= 1;
  if (p === "p99") return n >= MIN_SAMPLES_FOR_P99;
  return n >= 10;
}

/** Client-side stats (used only for already-measured raw values, e.g. histogram bins). */
export function computeStats(values: (number | null | undefined)[]): Stats {
  const xs = values.filter((v): v is number => typeof v === "number" && Number.isFinite(v)).sort((a, b) => a - b);
  const n = xs.length;
  if (n === 0)
    return { n: 0, min: null, max: null, mean: null, median: null, stddev: null, p50: null, p90: null, p95: null, p99: null };
  const mean = xs.reduce((a, b) => a + b, 0) / n;
  const variance = n > 1 ? xs.reduce((a, b) => a + (b - mean) ** 2, 0) / (n - 1) : 0;
  return {
    n,
    min: xs[0],
    max: xs[n - 1],
    mean,
    median: quantile(xs, 0.5),
    stddev: Math.sqrt(variance),
    p50: quantile(xs, 0.5),
    p90: quantile(xs, 0.9),
    p95: quantile(xs, 0.95),
    p99: quantile(xs, 0.99),
  };
}

/** Linear-interpolated quantile on a sorted array. */
export function quantile(sorted: number[], q: number): number {
  if (sorted.length === 0) return NaN;
  const pos = (sorted.length - 1) * q;
  const lo = Math.floor(pos);
  const hi = Math.ceil(pos);
  if (lo === hi) return sorted[lo];
  return sorted[lo] + (sorted[hi] - sorted[lo]) * (pos - lo);
}

export interface Bin {
  x0: number;
  x1: number;
  count: number;
  label: string;
}

export function histogram(values: (number | null | undefined)[], bins = 20): Bin[] {
  const xs = values.filter((v): v is number => typeof v === "number" && Number.isFinite(v));
  if (xs.length === 0) return [];
  const min = Math.min(...xs);
  const max = Math.max(...xs);
  if (min === max) return [{ x0: min, x1: max, count: xs.length, label: min.toFixed(1) }];
  const width = (max - min) / bins;
  const out: Bin[] = Array.from({ length: bins }, (_, i) => ({
    x0: min + i * width,
    x1: min + (i + 1) * width,
    count: 0,
    label: (min + (i + 0.5) * width).toFixed(width < 1 ? 2 : 1),
  }));
  for (const x of xs) {
    const idx = Math.min(bins - 1, Math.floor((x - min) / width));
    out[idx].count++;
  }
  return out;
}

export function successRate(success: number, total: number): number | null {
  if (total <= 0) return null;
  return success / total;
}
