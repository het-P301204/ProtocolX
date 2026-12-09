import { describe, expect, it } from "vitest";
import {
  DEFAULT_IMPAIRMENT,
  DEFAULT_WORKLOAD,
  oneWayFromTargetRtt,
  targetRttFromOneWay,
  validateImpairment,
  validateWorkload,
} from "@/lib/lab-limits";

describe("lab limits", () => {
  it("accepts the defaults", () => {
    expect(validateImpairment(DEFAULT_IMPAIRMENT)).toEqual([]);
    expect(validateWorkload(DEFAULT_WORKLOAD)).toEqual([]);
  });

  it("rejects out-of-range impairment values", () => {
    const errs = validateImpairment({ ...DEFAULT_IMPAIRMENT, lossPct: 50, delayMs: 5000, rateKbitDown: 10 });
    expect(errs.join(" ")).toMatch(/loss/i);
    expect(errs.join(" ")).toMatch(/delay/i);
    expect(errs.join(" ")).toMatch(/Download rate/);
  });

  it("requires delay for reordering", () => {
    const errs = validateImpairment({ ...DEFAULT_IMPAIRMENT, delayMs: 0, jitterMs: 0, reorderPct: 5 });
    expect(errs).toContain("netem reordering requires a non-zero delay.");
  });

  it("rejects concurrency above request count and non-integers", () => {
    expect(validateWorkload({ ...DEFAULT_WORKLOAD, requests: 2, concurrency: 4 }).length).toBeGreaterThan(0);
    expect(validateWorkload({ ...DEFAULT_WORKLOAD, requests: 10.5 }).length).toBeGreaterThan(0);
  });

  it("converts between one-way delay and RTT", () => {
    expect(targetRttFromOneWay(25)).toBe(50);
    expect(oneWayFromTargetRtt(50)).toBe(25);
  });
});
