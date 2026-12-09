"use client";

import * as React from "react";
import Link from "next/link";
import { Lock } from "lucide-react";
import { useSystem } from "./system-context";
import { CapStatusBadge } from "./badges";
import { ErrorState } from "./states";
import { Skeleton } from "@/components/ui/misc";

/**
 * Renders children only when every listed capability is `available` (or `degraded` when allowDegraded).
 * Otherwise shows exactly which requirement is missing — never a broken control.
 */
export function CapabilityGate({
  capability,
  children,
  feature,
  allowDegraded = true,
  fallback,
}: {
  capability: string | string[];
  children: React.ReactNode;
  feature?: string;
  allowDegraded?: boolean;
  fallback?: React.ReactNode;
}) {
  const sys = useSystem();
  const ids = Array.isArray(capability) ? capability : [capability];

  if (sys.loading && !sys.caps) return <Skeleton className="h-40 w-full" />;
  if (sys.capsError && !sys.caps) return <ErrorState error={sys.capsError} onRetry={sys.reload} />;

  const missing = ids
    .map((id) => ({ id, cap: sys.capability(id) }))
    .filter(({ cap }) => !cap || !(cap.status === "available" || (allowDegraded && cap.status === "degraded")));

  if (missing.length === 0) return <>{children}</>;

  return (
    <div className="rounded-lg border border-line bg-panel p-5">
      <div className="flex items-start gap-3">
        <Lock className="mt-0.5 size-5 shrink-0 text-fg-faint" aria-hidden />
        <div className="min-w-0 flex-1">
          <p className="text-sm font-semibold text-fg">
            {feature ?? "This laboratory"} needs capabilities this deployment does not currently provide
          </p>
          <p className="mt-1 text-xs text-fg-muted">
            Controls are hidden rather than shown broken. Results are never estimated in place of a measurement.
            Profile: <span className="font-mono">{sys.caps?.profile ?? "unknown"}</span>.
          </p>
          <ul className="mt-3 space-y-2">
            {missing.map(({ id, cap }) => (
              <li key={id} className="rounded-md border border-line bg-bg-sunken px-3 py-2 text-xs">
                <div className="flex flex-wrap items-center gap-2">
                  <span className="font-mono text-fg">{id}</span>
                  {cap ? <CapStatusBadge s={cap.status} /> : <CapStatusBadge s="unknown" />}
                  {cap && <span className="text-fg-muted">{cap.name}</span>}
                </div>
                <p className="mt-1 text-fg-muted">{cap?.detail ?? "The API did not report this capability."}</p>
                {cap?.requirement && <p className="mt-1 text-fg-faint">Requirement: {cap.requirement}</p>}
              </li>
            ))}
          </ul>
          <p className="mt-3 text-xs text-fg-muted">
            Run the Full Laboratory profile on Linux (<code className="font-mono">docker compose --profile lab up</code>). See{" "}
            <Link className="text-accent hover:underline" href="/capabilities">Capability Centre</Link> and{" "}
            <Link className="text-accent hover:underline" href="/quick-start">Quick Start</Link>.
          </p>
          {fallback && <div className="mt-4">{fallback}</div>}
        </div>
      </div>
    </div>
  );
}
