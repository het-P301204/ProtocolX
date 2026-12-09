import { apiUrl } from "./api";
import type { MetricEvent } from "./types";

export type JobStreamEvent =
  | { type: "progress"; data: { progress: number; status?: string; message?: string } }
  | { type: "metric"; data: MetricEvent }
  | { type: "log"; data: { message?: string; [k: string]: unknown } }
  | { type: "done"; data: { resultId?: string; status?: string; [k: string]: unknown } }
  | { type: "error"; data: { message?: string; code?: string; [k: string]: unknown } };

export interface JobStreamHandlers {
  onEvent: (e: JobStreamEvent) => void;
  onConnectionError?: () => void;
}

export function parseSSEData(raw: string): Record<string, unknown> {
  try {
    const v = JSON.parse(raw);
    return v && typeof v === "object" ? (v as Record<string, unknown>) : { value: v };
  } catch {
    return { message: raw };
  }
}

/** Subscribe to `/api/jobs/{id}/events`. Returns an unsubscribe function. */
export function subscribeJob(jobId: string, handlers: JobStreamHandlers): () => void {
  if (typeof window === "undefined" || typeof EventSource === "undefined") return () => {};
  const es = new EventSource(apiUrl(`/jobs/${encodeURIComponent(jobId)}/events`));
  let closed = false;
  const close = () => {
    if (!closed) {
      closed = true;
      es.close();
    }
  };
  const types: JobStreamEvent["type"][] = ["progress", "metric", "log", "done", "error"];
  for (const t of types) {
    es.addEventListener(t, (ev) => {
      const msg = ev as MessageEvent<string>;
      // A bare `error` event without data is a transport error, not a job error.
      if (t === "error" && (msg.data === undefined || msg.data === null)) return;
      handlers.onEvent({ type: t, data: parseSSEData(msg.data) } as JobStreamEvent);
      if (t === "done" || t === "error") close();
    });
  }
  es.onerror = () => {
    if (es.readyState === EventSource.CLOSED && !closed) {
      closed = true;
      handlers.onConnectionError?.();
    }
  };
  return close;
}
