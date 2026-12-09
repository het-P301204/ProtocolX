"use client";

import { useCallback, useEffect, useMemo, useRef, useState, useSyncExternalStore } from "react";
import { ApiError } from "./api";

export interface AsyncState<T> {
  data: T | null;
  error: ApiError | null;
  loading: boolean;
  reload: () => void;
}

function toApiError(e: unknown): ApiError {
  if (e instanceof ApiError) return e;
  return new ApiError("http", e instanceof Error ? e.message : "Unexpected error", null, "internal");
}

/** Fetch on mount (and when `deps` change). `fetcher` may be null to skip. */
export function useApi<T>(fetcher: (() => Promise<T>) | null, deps: unknown[] = []): AsyncState<T> {
  const [data, setData] = useState<T | null>(null);
  const [error, setError] = useState<ApiError | null>(null);
  const [loading, setLoading] = useState<boolean>(fetcher !== null);
  const [nonce, setNonce] = useState(0);
  const fetcherRef = useRef(fetcher);
  useEffect(() => {
    fetcherRef.current = fetcher;
  });

  useEffect(() => {
    const f = fetcherRef.current;
    if (!f) return;
    let alive = true;
    setLoading(true);
    f()
      .then((d) => {
        if (!alive) return;
        setData(d);
        setError(null);
      })
      .catch((e) => {
        if (!alive) return;
        setError(toApiError(e));
      })
      .finally(() => alive && setLoading(false));
    return () => {
      alive = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [nonce, ...deps]);

  const reload = useCallback(() => setNonce((n) => n + 1), []);
  return { data, error, loading, reload };
}

/** Imperative action (e.g. "Run scan"). */
export function useAction<A extends unknown[], T>(fn: (...args: A) => Promise<T>) {
  const [data, setData] = useState<T | null>(null);
  const [error, setError] = useState<ApiError | null>(null);
  const [loading, setLoading] = useState(false);
  const run = useCallback(
    async (...args: A) => {
      setLoading(true);
      setError(null);
      try {
        const d = await fn(...args);
        setData(d);
        return d;
      } catch (e) {
        setError(toApiError(e));
        return null;
      } finally {
        setLoading(false);
      }
    },
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [],
  );
  const reset = useCallback(() => {
    setData(null);
    setError(null);
  }, []);
  return { data, error, loading, run, reset, setData };
}

export function usePrefersReducedMotion(): boolean {
  const [reduced, setReduced] = useState(false);
  useEffect(() => {
    const mq = window.matchMedia("(prefers-reduced-motion: reduce)");
    const update = () => setReduced(mq.matches);
    update();
    mq.addEventListener("change", update);
    return () => mq.removeEventListener("change", update);
  }, []);
  return reduced;
}

// ---------------------------------------------------------------------------
// Browser-only values via useSyncExternalStore (no setState-in-effect, no hydration mismatch).

const STORAGE_EVENT = "px-local-storage";
const memoryStore = new Map<string, string>();
const noopSubscribe = () => () => {};

function subscribeStorage(cb: () => void) {
  window.addEventListener("storage", cb);
  window.addEventListener(STORAGE_EVENT, cb);
  return () => {
    window.removeEventListener("storage", cb);
    window.removeEventListener(STORAGE_EVENT, cb);
  };
}

function readStorage(key: string): string | null {
  try {
    return window.localStorage.getItem(key);
  } catch {
    return memoryStore.get(key) ?? null;
  }
}

/** Write to localStorage (falling back to memory) and notify subscribers in this tab. */
export function writeStorage(key: string, value: string) {
  try {
    window.localStorage.setItem(key, value);
  } catch {
    memoryStore.set(key, value);
  }
  window.dispatchEvent(new Event(STORAGE_EVENT));
}

/** Raw stored string for `key`; null on the server and when unset. */
export function useStoredString(key: string): string | null {
  return useSyncExternalStore(subscribeStorage, () => readStorage(key), () => null);
}

/** A value only the browser knows (e.g. feature detection). `server` is used during SSR/hydration. */
export function useClientValue<T extends string | number | boolean | null>(get: () => T, server: T): T {
  return useSyncExternalStore(noopSubscribe, get, () => server);
}

export function useLocalStorage<T>(key: string, initial: T): [T, (v: T) => void] {
  const raw = useStoredString(key);
  const [fallback] = useState(initial);
  const value = useMemo(() => {
    if (raw === null) return fallback;
    try {
      return JSON.parse(raw) as T;
    } catch {
      return fallback;
    }
  }, [raw, fallback]);
  const set = useCallback((v: T) => writeStorage(key, JSON.stringify(v)), [key]);
  return [value, set];
}

export function downloadJSON(filename: string, data: unknown) {
  const blob = new Blob([JSON.stringify(data, null, 2)], { type: "application/json" });
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = filename;
  a.click();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}
