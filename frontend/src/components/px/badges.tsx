import * as React from "react";
import { Badge } from "@/components/ui/badge";
import type { CapabilityStatus, Confidence, Evidence, FieldVisibility, Severity, Visibility } from "@/lib/types";
import { Eye, EyeOff, Lock, Radio, Server, Laptop, FlaskConical, Film, PenTool, HelpCircle, Minus, Sparkles } from "lucide-react";
import { cn } from "@/lib/cn";

export function IllustratedBadge({ className }: { className?: string }) {
  return (
    <Badge tone="warn" className={className} title="Illustration, not a measurement">
      <PenTool aria-hidden /> Illustrated
    </Badge>
  );
}

export function PrerecordedBadge({ className }: { className?: string }) {
  return (
    <Badge tone="info" className={className} title="Recorded in an earlier laboratory run, replayed here">
      <Film aria-hidden /> Prerecorded
    </Badge>
  );
}

export function DemoBadge() {
  return (
    <Badge tone="info" title="Labelled sample data; can be disabled in Settings">
      <Sparkles aria-hidden /> Sample data
    </Badge>
  );
}

const evidenceLabel: Record<Evidence, string> = {
  observed: "Observed",
  "endpoint-telemetry": "Endpoint telemetry",
  qlog: "qlog",
  pcap: "Packet capture",
  dns: "DNS",
  illustrated: "Illustrated",
  prerecorded: "Prerecorded",
};

export function EvidenceBadge({ evidence }: { evidence: Evidence }) {
  if (evidence === "illustrated") return <IllustratedBadge />;
  if (evidence === "prerecorded") return <PrerecordedBadge />;
  return (
    <Badge tone="ok" title="Derived from collected evidence">
      <FlaskConical aria-hidden /> {evidenceLabel[evidence]}
    </Badge>
  );
}

export function ConfidenceBadge({ c }: { c: Confidence }) {
  return (
    <Badge tone={c === "high" ? "ok" : c === "medium" ? "warn" : "neutral"} title="Confidence in this observation">
      {c} confidence
    </Badge>
  );
}

export const severityTone: Record<Severity, "neutral" | "info" | "warn" | "bad"> = {
  informational: "neutral",
  low: "info",
  medium: "warn",
  high: "bad",
  critical: "bad",
};

export function SeverityBadge({ s }: { s: Severity }) {
  return (
    <Badge tone={severityTone[s]} className={cn(s === "critical" && "font-semibold uppercase")}>
      {s}
    </Badge>
  );
}

export function CapStatusBadge({ s }: { s: CapabilityStatus }) {
  const tone = s === "available" ? "ok" : s === "degraded" ? "warn" : s === "unavailable" ? "bad" : "neutral";
  return <Badge tone={tone}>{s}</Badge>;
}

export function StatusDot({ s, className }: { s: CapabilityStatus | "offline"; className?: string }) {
  const color =
    s === "available" ? "bg-ok" : s === "degraded" ? "bg-warn" : s === "unavailable" || s === "offline" ? "bg-bad" : "bg-fg-faint";
  return <span aria-hidden className={cn("inline-block size-2 shrink-0 rounded-full", color, className)} />;
}

export const visibilityMeta: Record<Visibility, { label: string; icon: React.ComponentType<{ className?: string }>; desc: string }> = {
  passive: { label: "Passive observer", icon: Radio, desc: "What anyone on the path can see without keys." },
  client: { label: "Client-side", icon: Laptop, desc: "Seen by the instrumented client endpoint." },
  server: { label: "Server-side", icon: Server, desc: "Seen by the instrumented server endpoint." },
  "decrypted-lab": { label: "Decrypted lab capture", icon: Lock, desc: "Visible only because lab session secrets were used." },
};

export function VisibilityBadge({ v }: { v: Visibility }) {
  const m = visibilityMeta[v];
  const Icon = m.icon;
  return (
    <Badge tone={v === "passive" ? "neutral" : v === "decrypted-lab" ? "warn" : "info"} title={m.desc}>
      <Icon className="size-3" aria-hidden /> {m.label}
    </Badge>
  );
}

export const fieldVisibilityMeta: Record<
  FieldVisibility,
  { label: string; tone: "bad" | "ok" | "warn" | "info" | "neutral"; icon: React.ComponentType<{ className?: string }>; desc: string }
> = {
  visible: { label: "Directly visible", tone: "bad", icon: Eye, desc: "Readable in clear by this party." },
  encrypted: { label: "Encrypted", tone: "ok", icon: EyeOff, desc: "Present but encrypted to this party." },
  indirect: { label: "Observable indirectly", tone: "warn", icon: Radio, desc: "Not in clear, but exposed through side information." },
  inferable: { label: "Potentially inferable", tone: "info", icon: HelpCircle, desc: "Could be guessed via traffic analysis or correlation." },
  not_assessed: { label: "Not assessed", tone: "neutral", icon: HelpCircle, desc: "No evidence was collected for this field." },
  not_applicable: { label: "Not applicable", tone: "neutral", icon: Minus, desc: "This party is not in a position to see this field." },
};

export function FieldVisibilityChip({ v }: { v: FieldVisibility }) {
  const m = fieldVisibilityMeta[v];
  const Icon = m.icon;
  return (
    <Badge tone={m.tone} title={m.desc}>
      <Icon className="size-3" aria-hidden /> {m.label}
    </Badge>
  );
}

export function FieldVisibilityLegend() {
  return (
    <div className="flex flex-wrap gap-2" aria-label="Visibility legend">
      {(Object.keys(fieldVisibilityMeta) as FieldVisibility[]).map((k) => (
        <FieldVisibilityChip key={k} v={k} />
      ))}
    </div>
  );
}
