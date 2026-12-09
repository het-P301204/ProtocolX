"use client";

import * as React from "react";
import Link from "next/link";
import { PlugZap, ShieldAlert, Ban, Clock, SearchX, CircleX, Inbox, Lock } from "lucide-react";
import type { ApiError } from "@/lib/api";
import { Button } from "@/components/ui/button";
import { cn } from "@/lib/cn";

export function EmptyState({
  icon: Icon = Inbox,
  title,
  children,
  action,
  className,
}: {
  icon?: React.ComponentType<{ className?: string }>;
  title: string;
  children?: React.ReactNode;
  action?: React.ReactNode;
  className?: string;
}) {
  return (
    <div className={cn("flex flex-col items-center justify-center rounded-lg border border-dashed border-line px-6 py-10 text-center", className)}>
      <Icon className="mb-3 size-6 text-fg-faint" aria-hidden />
      <p className="text-sm font-medium text-fg">{title}</p>
      {children && <div className="mt-1 max-w-md text-xs leading-relaxed text-fg-muted">{children}</div>}
      {action && <div className="mt-4">{action}</div>}
    </div>
  );
}

const codeMeta: Record<string, { icon: React.ComponentType<{ className?: string }>; title: string }> = {
  offline: { icon: PlugZap, title: "ProtocolX API is offline" },
  capability_unavailable: { icon: Lock, title: "Capability not available in this deployment" },
  blocked_target: { icon: ShieldAlert, title: "Target blocked by scanner safeguards" },
  rate_limited: { icon: Clock, title: "Rate limit reached" },
  timeout: { icon: Clock, title: "The operation timed out" },
  not_found: { icon: SearchX, title: "Not found" },
  invalid_input: { icon: Ban, title: "Invalid input" },
  internal: { icon: CircleX, title: "The API reported an error" },
};

export function ErrorState({ error, onRetry, compact }: { error: ApiError; onRetry?: () => void; compact?: boolean }) {
  const meta = codeMeta[error.code] ?? codeMeta.internal;
  const Icon = meta.icon;
  const body = (
    <>
      <p>{error.message}</p>
      {error.isOffline && (
        <p className="mt-2">
          Start the backend (<code className="font-mono">docker compose --profile core up</code>) or set{" "}
          <code className="font-mono">PX_API_INTERNAL_URL</code>. No data is shown while the API is unreachable — ProtocolX never substitutes
          simulated values.
        </p>
      )}
      {error.code === "capability_unavailable" && (
        <p className="mt-2">
          See the <Link href="/capabilities" className="text-accent underline-offset-2 hover:underline">Capability Centre</Link> for what this deployment can run.
        </p>
      )}
      {error.code === "blocked_target" && (
        <p className="mt-2">Loopback, private, link-local, metadata and reserved addresses are refused by design (SSRF protection).</p>
      )}
    </>
  );
  if (compact) {
    return (
      <div role="alert" className="flex items-start gap-2 rounded-md border border-bad/30 bg-bad/5 px-3 py-2 text-xs text-fg-muted">
        <Icon className="mt-0.5 size-4 shrink-0 text-bad" aria-hidden />
        <div>
          <span className="font-medium text-fg">{meta.title}. </span>
          {error.message}
        </div>
      </div>
    );
  }
  return (
    <div role="alert">
      <EmptyState
        icon={Icon}
        title={meta.title}
        action={onRetry ? <Button size="sm" onClick={onRetry}>Retry</Button> : undefined}
      >
        {body}
      </EmptyState>
    </div>
  );
}

/** Render loading / error / content for an async state. */
export function Async<T>({
  state,
  children,
  loading,
  empty,
}: {
  state: { data: T | null; error: ApiError | null; loading: boolean; reload: () => void };
  children: (data: T) => React.ReactNode;
  loading?: React.ReactNode;
  empty?: (data: T) => boolean;
  emptyNode?: React.ReactNode;
}) {
  if (state.error) return <ErrorState error={state.error} onRetry={state.reload} />;
  if (state.loading && state.data === null)
    return (
      loading ?? (
        <div className="space-y-2" aria-busy>
          <div className="h-4 w-1/3 animate-pulse rounded bg-panel-2" />
          <div className="h-24 animate-pulse rounded bg-panel-2" />
        </div>
      )
    );
  if (state.data === null) return null;
  if (empty && empty(state.data)) return null;
  return <>{children(state.data)}</>;
}
