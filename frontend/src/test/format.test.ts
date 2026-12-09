import { describe, expect, it } from "vitest";
import { fmtBps, fmtBytes, fmtDuration, fmtKbit, fmtMs, fmtPct, fmtRelative, isObservable, fmtDate } from "@/lib/format";

describe("format helpers never turn missing values into zero", () => {
  it.each([null, undefined, NaN, Infinity])("returns null for %s", (v) => {
    expect(fmtMs(v as number | null)).toBeNull();
    expect(fmtBytes(v as number | null)).toBeNull();
    expect(fmtBps(v as number | null)).toBeNull();
    expect(fmtPct(v as number | null)).toBeNull();
    expect(fmtKbit(v as number | null)).toBeNull();
    expect(fmtDuration(v as number | null)).toBeNull();
    expect(isObservable(v as number | null)).toBe(false);
  });

  it("formats a real zero as zero", () => {
    expect(fmtMs(0)).toBe("0.00 ms");
    expect(fmtBytes(0)).toBe("0 B");
    expect(isObservable(0)).toBe(true);
  });

  it("formats milliseconds with adaptive precision", () => {
    expect(fmtMs(1.234)).toBe("1.23 ms");
    expect(fmtMs(12.34)).toBe("12.3 ms");
    expect(fmtMs(123.4)).toBe("123 ms");
    expect(fmtMs(12_345)).toBe("12.3 s");
  });

  it("uses binary units for bytes and decimal units for bit rates", () => {
    expect(fmtBytes(1024)).toBe("1.0 KiB");
    expect(fmtBytes(64 * 1024 * 1024)).toBe("64.0 MiB");
    expect(fmtBps(1500)).toBe("1.5 kbit/s");
    expect(fmtKbit(10_000)).toBe("10.0 Mbit/s");
  });

  it("handles fractional and percent inputs", () => {
    expect(fmtPct(0.25, 0, true)).toBe("25%");
    expect(fmtPct(2.5)).toBe("2.5%");
  });

  it("formats durations and relative times", () => {
    expect(fmtDuration(45)).toBe("45s");
    expect(fmtDuration(125)).toBe("2m 5s");
    expect(fmtDuration(3700)).toBe("1h 1m");
    const now = Date.parse("2026-01-01T12:00:00Z");
    expect(fmtRelative("2026-01-01T11:59:30Z", now)).toBe("30s ago");
    expect(fmtRelative("2026-01-01T10:00:00Z", now)).toBe("2h ago");
    expect(fmtRelative("not a date", now)).toBeNull();
    expect(fmtDate(null)).toBeNull();
  });
});
