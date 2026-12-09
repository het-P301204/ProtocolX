import * as React from "react";
import { cn } from "@/lib/cn";
import { Val } from "./value";

export function KPI({
  label,
  value,
  sub,
  icon: Icon,
  className,
  tone,
}: {
  label: string;
  value: React.ReactNode | null;
  sub?: React.ReactNode;
  icon?: React.ComponentType<{ className?: string }>;
  className?: string;
  tone?: "accent" | "ok" | "warn" | "bad";
}) {
  return (
    <div className={cn("rounded-lg border border-line bg-panel px-4 py-3", className)}>
      <div className="flex items-center justify-between gap-2">
        <p className="text-xs text-fg-muted">{label}</p>
        {Icon && <Icon className="size-4 text-fg-faint" aria-hidden />}
      </div>
      <p
        className={cn(
          "mt-1.5 font-mono text-2xl font-medium tabular",
          tone === "accent" && "text-accent",
          tone === "ok" && "text-ok",
          tone === "warn" && "text-warn",
          tone === "bad" && "text-bad",
        )}
      >
        <Val v={value} compact />
      </p>
      {sub && <p className="mt-0.5 text-[11px] text-fg-faint">{sub}</p>}
    </div>
  );
}
