"use client";

import * as React from "react";
import { api, ApiError } from "@/lib/api";
import type { CapabilitiesResponse, Capability, Health } from "@/lib/types";

interface SystemState {
  health: Health | null;
  caps: CapabilitiesResponse | null;
  healthError: ApiError | null;
  capsError: ApiError | null;
  loading: boolean;
  reload: () => void;
  capability: (id: string) => Capability | undefined;
  apiOnline: boolean | null; // null = still checking
}

const SystemContext = React.createContext<SystemState | null>(null);

export function SystemProvider({ children }: { children: React.ReactNode }) {
  const [health, setHealth] = React.useState<Health | null>(null);
  const [caps, setCaps] = React.useState<CapabilitiesResponse | null>(null);
  const [healthError, setHealthError] = React.useState<ApiError | null>(null);
  const [capsError, setCapsError] = React.useState<ApiError | null>(null);
  const [loading, setLoading] = React.useState(true);
  const [nonce, setNonce] = React.useState(0);

  React.useEffect(() => {
    let alive = true;
    const load = async () => {
      const [h, c] = await Promise.allSettled([api.health(), api.capabilities()]);
      if (!alive) return;
      if (h.status === "fulfilled") {
        setHealth(h.value);
        setHealthError(null);
      } else {
        setHealth(null);
        setHealthError(h.reason instanceof ApiError ? h.reason : new ApiError("offline", String(h.reason), null, "offline"));
      }
      if (c.status === "fulfilled") {
        setCaps(c.value);
        setCapsError(null);
      } else {
        setCaps(null);
        setCapsError(c.reason instanceof ApiError ? c.reason : new ApiError("offline", String(c.reason), null, "offline"));
      }
      setLoading(false);
    };
    load();
    // Real status polling (not synthetic telemetry): re-check every 30 s.
    const t = window.setInterval(load, 30_000);
    return () => {
      alive = false;
      window.clearInterval(t);
    };
  }, [nonce]);

  const value = React.useMemo<SystemState>(
    () => ({
      health,
      caps,
      healthError,
      capsError,
      loading,
      reload: () => setNonce((n) => n + 1),
      capability: (id) => caps?.items.find((c) => c.id === id),
      apiOnline: loading ? null : health !== null,
    }),
    [health, caps, healthError, capsError, loading],
  );

  return <SystemContext.Provider value={value}>{children}</SystemContext.Provider>;
}

export function useSystem(): SystemState {
  const ctx = React.useContext(SystemContext);
  if (!ctx) throw new Error("useSystem must be used inside <SystemProvider>");
  return ctx;
}
