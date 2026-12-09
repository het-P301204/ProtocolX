"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { api, ApiError } from "./api";
import { subscribeJob } from "./sse";
import type { Job, MetricEvent } from "./types";

export interface JobRun {
  job: Job | null;
  metrics: MetricEvent[];
  logs: string[];
  progress: number;
  status: Job["status"] | "idle";
  error: string | null;
  apiError: ApiError | null;
  resultId: string | null;
  start: (starter: () => Promise<Job>) => Promise<void>;
  cancel: () => Promise<void>;
  reset: () => void;
}

const MAX_METRICS = 2000;

/** Start a server job and follow it via SSE (with a polling fallback if the stream drops). */
export function useJob(): JobRun {
  const [job, setJob] = useState<Job | null>(null);
  const [metrics, setMetrics] = useState<MetricEvent[]>([]);
  const [logs, setLogs] = useState<string[]>([]);
  const [progress, setProgress] = useState(0);
  const [status, setStatus] = useState<JobRun["status"]>("idle");
  const [error, setError] = useState<string | null>(null);
  const [apiError, setApiError] = useState<ApiError | null>(null);
  const [resultId, setResultId] = useState<string | null>(null);
  const unsub = useRef<(() => void) | null>(null);
  const poll = useRef<number | null>(null);

  const stopFollowing = useCallback(() => {
    unsub.current?.();
    unsub.current = null;
    if (poll.current) window.clearInterval(poll.current);
    poll.current = null;
  }, []);

  useEffect(() => stopFollowing, [stopFollowing]);

  const applyJob = useCallback(
    (j: Job) => {
      setJob(j);
      setProgress(j.progress);
      setStatus(j.status);
      if (j.error) setError(j.error);
      if (j.resultId) setResultId(j.resultId);
      if (j.status === "completed" || j.status === "failed" || j.status === "cancelled") stopFollowing();
    },
    [stopFollowing],
  );

  const startPolling = useCallback(
    (id: string) => {
      if (poll.current) return;
      poll.current = window.setInterval(async () => {
        try {
          applyJob(await api.job(id));
        } catch {
          /* keep polling until stopped */
        }
      }, 1500);
    },
    [applyJob],
  );

  const follow = useCallback(
    (j: Job) => {
      unsub.current = subscribeJob(j.id, {
        onEvent: (e) => {
          switch (e.type) {
            case "progress":
              if (typeof e.data.progress === "number") setProgress(e.data.progress);
              if (e.data.status) setStatus(e.data.status as Job["status"]);
              else setStatus("running");
              break;
            case "metric":
              setStatus("running");
              setMetrics((m) => (m.length >= MAX_METRICS ? [...m.slice(-MAX_METRICS + 1), e.data] : [...m, e.data]));
              break;
            case "log":
              if (e.data.message) setLogs((l) => [...l.slice(-199), String(e.data.message)]);
              break;
            case "done":
              setProgress(1);
              if (e.data.resultId) setResultId(String(e.data.resultId));
              setStatus((e.data.status as Job["status"]) ?? "completed");
              api.job(j.id).then(applyJob).catch(() => undefined);
              break;
            case "error":
              setStatus("failed");
              setError(String(e.data.message ?? "Job failed"));
              break;
          }
        },
        onConnectionError: () => startPolling(j.id),
      });
    },
    [applyJob, startPolling],
  );

  const start = useCallback(
    async (starter: () => Promise<Job>) => {
      stopFollowing();
      setMetrics([]);
      setLogs([]);
      setProgress(0);
      setError(null);
      setApiError(null);
      setResultId(null);
      setStatus("queued");
      try {
        const j = await starter();
        applyJob(j);
        if (j.status === "queued" || j.status === "running") follow(j);
      } catch (e) {
        setStatus("idle");
        if (e instanceof ApiError) setApiError(e);
        else setError(e instanceof Error ? e.message : "Failed to start");
      }
    },
    [applyJob, follow, stopFollowing],
  );

  const cancel = useCallback(async () => {
    if (!job) return;
    try {
      applyJob(await api.cancelJob(job.id));
    } catch (e) {
      if (e instanceof ApiError) setApiError(e);
    }
  }, [job, applyJob]);

  const reset = useCallback(() => {
    stopFollowing();
    setJob(null);
    setMetrics([]);
    setLogs([]);
    setProgress(0);
    setStatus("idle");
    setError(null);
    setApiError(null);
    setResultId(null);
  }, [stopFollowing]);

  return { job, metrics, logs, progress, status, error, apiError, resultId, start, cancel, reset };
}
