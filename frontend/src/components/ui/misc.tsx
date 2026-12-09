import * as React from "react";
import { cn } from "@/lib/cn";
import { AlertTriangle, Info, CircleX, CheckCircle2 } from "lucide-react";

export function Progress({ value, className, label }: { value: number; className?: string; label?: string }) {
  const v = Math.max(0, Math.min(1, value));
  return (
    <div
      role="progressbar"
      aria-label={label ?? "Progress"}
      aria-valuemin={0}
      aria-valuemax={100}
      aria-valuenow={Math.round(v * 100)}
      className={cn("h-1.5 w-full overflow-hidden rounded-full bg-line", className)}
    >
      <div className="h-full bg-accent transition-[width] duration-300" style={{ width: `${v * 100}%` }} />
    </div>
  );
}

export function Skeleton({ className }: { className?: string }) {
  return <div className={cn("animate-pulse rounded bg-panel-2", className)} aria-hidden />;
}

const calloutTone = {
  info: { cls: "border-info/30 bg-info/5", icon: Info, iconCls: "text-info" },
  warn: { cls: "border-warn/30 bg-warn/5", icon: AlertTriangle, iconCls: "text-warn" },
  bad: { cls: "border-bad/30 bg-bad/5", icon: CircleX, iconCls: "text-bad" },
  ok: { cls: "border-ok/30 bg-ok/5", icon: CheckCircle2, iconCls: "text-ok" },
};

export function Callout({
  tone = "info",
  title,
  children,
  className,
  action,
}: {
  tone?: keyof typeof calloutTone;
  title?: React.ReactNode;
  children?: React.ReactNode;
  className?: string;
  action?: React.ReactNode;
}) {
  const t = calloutTone[tone];
  const Icon = t.icon;
  return (
    <div className={cn("flex gap-3 rounded-md border px-3 py-2.5 text-sm", t.cls, className)} role={tone === "bad" ? "alert" : undefined}>
      <Icon className={cn("mt-0.5 size-4 shrink-0", t.iconCls)} aria-hidden />
      <div className="min-w-0 flex-1">
        {title && <div className="font-medium text-fg">{title}</div>}
        {children && <div className="text-fg-muted [&_a]:text-accent [&_code]:font-mono [&_code]:text-xs">{children}</div>}
      </div>
      {action && <div className="shrink-0">{action}</div>}
    </div>
  );
}

export function KV({ items, className }: { items: [React.ReactNode, React.ReactNode][]; className?: string }) {
  return (
    <dl className={cn("grid grid-cols-[minmax(110px,max-content)_1fr] gap-x-4 gap-y-1.5 text-sm", className)}>
      {items.map(([k, v], i) => (
        <React.Fragment key={i}>
          <dt className="text-fg-muted">{k}</dt>
          <dd className="min-w-0 break-words text-fg">{v}</dd>
        </React.Fragment>
      ))}
    </dl>
  );
}

export function Code({ children, className }: { children: React.ReactNode; className?: string }) {
  return (
    <pre className={cn("overflow-x-auto rounded-md border border-line bg-bg-sunken p-3 font-mono text-xs leading-relaxed text-fg", className)}>
      <code>{children}</code>
    </pre>
  );
}
