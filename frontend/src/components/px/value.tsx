import * as React from "react";
import { cn } from "@/lib/cn";
import { NOT_OBSERVABLE } from "@/lib/format";

/**
 * Renders a formatted value, or an explicit "not observable" marker for null.
 * Never renders a null as 0.
 */
export function Val({
  v,
  className,
  compact,
}: {
  v: React.ReactNode | null | undefined;
  className?: string;
  compact?: boolean;
}) {
  if (v === null || v === undefined || v === "") {
    return (
      <span className={cn("text-fg-faint", className)} title="Not observable with the evidence collected">
        —{compact ? null : <span className="ml-1 text-[11px]">{NOT_OBSERVABLE}</span>}
      </span>
    );
  }
  return <span className={cn("tabular", className)}>{v}</span>;
}

export function Bool({ v, yes = "Yes", no = "No" }: { v: boolean | null | undefined; yes?: string; no?: string }) {
  if (v === null || v === undefined) return <Val v={null} />;
  return <span className={v ? "text-ok" : "text-fg-muted"}>{v ? yes : no}</span>;
}
