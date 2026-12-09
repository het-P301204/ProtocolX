import type { Impairment, Workload } from "./types";

/** Ranges from docs/API.md. The API re-validates; these keep the UI honest about limits. */
export const IMPAIRMENT_LIMITS = {
  delayMs: { min: 0, max: 2000, step: 1 },
  jitterMs: { min: 0, max: 500, step: 1 },
  lossPct: { min: 0, max: 30, step: 0.1 },
  duplicatePct: { min: 0, max: 10, step: 0.1 },
  reorderPct: { min: 0, max: 25, step: 0.5 },
  rateKbit: { min: 64, max: 1_000_000 },
  queueLimitPackets: { min: 10, max: 10_000 },
} as const;

export const WORKLOAD_LIMITS = {
  requests: { min: 1, max: 2000 },
  concurrency: { min: 1, max: 64 },
  payloadBytes: { min: 0, max: 50 * 1024 * 1024 },
  warmup: { min: 0, max: 50 },
  durationSec: { min: 1, max: 300 },
} as const;

export const DEFAULT_IMPAIRMENT: Impairment = {
  delayMs: 20,
  jitterMs: 2,
  lossPct: 0,
  duplicatePct: 0,
  reorderPct: 0,
  rateKbitDown: null,
  rateKbitUp: null,
  queueLimitPackets: null,
};

export const DEFAULT_WORKLOAD: Workload = {
  requests: 100,
  concurrency: 4,
  payloadBytes: 64 * 1024,
  warmup: 5,
  durationSec: 60,
  reuseConnections: true,
};

function inRange(v: number, r: { min: number; max: number }) {
  return Number.isFinite(v) && v >= r.min && v <= r.max;
}

export function validateImpairment(i: Impairment): string[] {
  const L = IMPAIRMENT_LIMITS;
  const errs: string[] = [];
  if (!inRange(i.delayMs, L.delayMs)) errs.push(`One-way delay must be ${L.delayMs.min}–${L.delayMs.max} ms.`);
  if (!inRange(i.jitterMs, L.jitterMs)) errs.push(`Jitter must be ${L.jitterMs.min}–${L.jitterMs.max} ms.`);
  if (i.jitterMs > i.delayMs && i.jitterMs > 0) errs.push("Jitter larger than the one-way delay produces heavy reordering; reduce jitter or raise delay.");
  if (!inRange(i.lossPct, L.lossPct)) errs.push(`Packet loss must be ${L.lossPct.min}–${L.lossPct.max}%.`);
  if (!inRange(i.duplicatePct, L.duplicatePct)) errs.push(`Duplication must be ${L.duplicatePct.min}–${L.duplicatePct.max}%.`);
  if (!inRange(i.reorderPct, L.reorderPct)) errs.push(`Reordering must be ${L.reorderPct.min}–${L.reorderPct.max}%.`);
  if (i.reorderPct > 0 && i.delayMs === 0) errs.push("netem reordering requires a non-zero delay.");
  for (const [k, v] of [["Download rate", i.rateKbitDown], ["Upload rate", i.rateKbitUp]] as const) {
    if (v !== null && !inRange(v, L.rateKbit)) errs.push(`${k} must be ${L.rateKbit.min}–${L.rateKbit.max} kbit/s or unlimited.`);
  }
  if (i.queueLimitPackets !== null && !inRange(i.queueLimitPackets, L.queueLimitPackets))
    errs.push(`Queue limit must be ${L.queueLimitPackets.min}–${L.queueLimitPackets.max} packets.`);
  return errs;
}

export function validateWorkload(w: Workload): string[] {
  const L = WORKLOAD_LIMITS;
  const errs: string[] = [];
  if (!Number.isInteger(w.requests) || !inRange(w.requests, L.requests)) errs.push(`Requests must be ${L.requests.min}–${L.requests.max}.`);
  if (!Number.isInteger(w.concurrency) || !inRange(w.concurrency, L.concurrency)) errs.push(`Concurrency must be ${L.concurrency.min}–${L.concurrency.max}.`);
  if (w.concurrency > w.requests) errs.push("Concurrency cannot exceed the number of requests.");
  if (!inRange(w.payloadBytes, L.payloadBytes)) errs.push("Payload must be between 0 and 50 MiB.");
  if (!inRange(w.warmup, L.warmup)) errs.push(`Warm-up must be ${L.warmup.min}–${L.warmup.max} requests.`);
  if (!inRange(w.durationSec, L.durationSec)) errs.push(`Duration must be ${L.durationSec.min}–${L.durationSec.max} s.`);
  return errs;
}

/** netem delay is applied per direction on the router; the configured RTT contribution is 2 × one-way delay. */
export function targetRttFromOneWay(oneWayMs: number): number {
  return oneWayMs * 2;
}
export function oneWayFromTargetRtt(rttMs: number): number {
  return Math.round(rttMs / 2);
}

export const PAYLOAD_PRESETS = [
  { label: "0 B (headers only)", bytes: 0 },
  { label: "1 KiB", bytes: 1024 },
  { label: "16 KiB", bytes: 16 * 1024 },
  { label: "64 KiB", bytes: 64 * 1024 },
  { label: "256 KiB", bytes: 256 * 1024 },
  { label: "1 MiB", bytes: 1024 * 1024 },
  { label: "10 MiB", bytes: 10 * 1024 * 1024 },
];
