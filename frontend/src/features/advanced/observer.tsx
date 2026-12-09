"use client";

import * as React from "react";
import { Laptop, Radio, Server, Database, Lock, LockOpen, Loader2 } from "lucide-react";
import { api } from "@/lib/api";
import type { ObserverMatrix, ObserverRequest, PerspectiveId } from "@/lib/types";
import { ApiError } from "@/lib/api";
import { cn } from "@/lib/cn";
import { Card, CardBody, CardHeader } from "@/components/ui/card";
import { Switch } from "@/components/ui/switch";
import { Tabs } from "@/components/ui/tabs";
import { Badge } from "@/components/ui/badge";
import { Callout } from "@/components/ui/misc";
import { Table, THead, TBody, TR, TH, TD } from "@/components/ui/table";
import { ErrorState } from "@/components/px/states";
import { FieldVisibilityChip, FieldVisibilityLegend } from "@/components/px/badges";

const ENTITY_FOR: Record<string, PerspectiveId> = {
  observer: "local_network",
  resolver: "dns_resolver",
  destination: "destination",
};

export function ObserverMode() {
  const [req, setReq] = React.useState<ObserverRequest>({ https: true, ech: false, dns: "plain", http3: false });
  const [matrix, setMatrix] = React.useState<ObserverMatrix | null>(null);
  const [err, setErr] = React.useState<ApiError | null>(null);
  const [loading, setLoading] = React.useState(false);
  const [perspective, setPerspective] = React.useState<PerspectiveId>("local_network");

  React.useEffect(() => {
    let alive = true;
    const t = window.setTimeout(() => {
      setLoading(true);
      api
        .observerMatrix(req)
        .then((m) => {
          if (!alive) return;
          setMatrix(m);
          setErr(null);
        })
        .catch((e) => alive && setErr(e instanceof ApiError ? e : new ApiError("http", String(e), null, "internal")))
        .finally(() => alive && setLoading(false));
    }, 200);
    return () => {
      alive = false;
      window.clearTimeout(t);
    };
  }, [req]);

  const set = <K extends keyof ObserverRequest>(k: K, v: ObserverRequest[K]) => setReq((r) => ({ ...r, [k]: v, ...(k === "https" && !v ? { ech: false, http3: false } : {}) }));
  const p = matrix?.perspectives.find((x) => x.id === perspective) ?? matrix?.perspectives[0];

  return (
    <div className="space-y-6">
      <div className="grid gap-4 xl:grid-cols-[300px_minmax(0,1fr)]">
        <Card>
          <CardHeader title="Scenario" description="Toggle protections; the matrix updates from the API." />
          <CardBody className="space-y-4">
            <Switch checked={req.https} onChange={(v) => set("https", v)} label="HTTPS (TLS 1.3)" />
            <Switch checked={req.ech} onChange={(v) => set("ech", v)} label="Encrypted Client Hello" disabled={!req.https} />
            <Switch checked={req.http3} onChange={(v) => set("http3", v)} label="HTTP/3 (QUIC)" disabled={!req.https} />
            <div>
              <p className="mb-1.5 text-xs font-medium text-fg-muted">DNS transport</p>
              <Tabs
                size="sm"
                value={req.dns}
                onChange={(v) => set("dns", v)}
                items={[
                  { value: "plain", label: "Plaintext" },
                  { value: "doh", label: "DoH" },
                  { value: "dot", label: "DoT" },
                  { value: "doq", label: "DoQ" },
                ]}
              />
            </div>
            {matrix && (
              <Badge tone={matrix.evidence === "laboratory" ? "ok" : "warn"}>
                {matrix.evidence === "laboratory" ? "Backed by laboratory evidence" : "Protocol model — not measured evidence"}
              </Badge>
            )}
          </CardBody>
        </Card>
        <Card>
          <CardHeader title="Who sits where" description="Click an entity to view its perspective." actions={loading ? <Loader2 className="size-4 animate-spin text-fg-faint" /> : null} />
          <CardBody>
            <ObserverDiagram req={req} active={perspective} onSelect={(e) => setPerspective(ENTITY_FOR[e] ?? perspective)} />
          </CardBody>
        </Card>
      </div>
      {err && <ErrorState error={err} />}
      {matrix && p && (
        <Card>
          <CardHeader
            title="Visibility by perspective"
            actions={
              <Tabs
                size="sm"
                value={p.id}
                onChange={setPerspective}
                items={matrix.perspectives.map((x) => ({ value: x.id, label: x.name }))}
                ariaLabel="Observer perspective"
              />
            }
          />
          <CardBody className="space-y-3">
            <FieldVisibilityLegend />
            <Table>
              <THead>
                <TR>
                  <TH>Metadata</TH>
                  <TH>{p.name}</TH>
                  <TH>Why</TH>
                </TR>
              </THead>
              <TBody>
                {p.fields.map((f) => (
                  <TR key={f.field}>
                    <TD className="font-medium">{f.field}</TD>
                    <TD><FieldVisibilityChip v={f.visibility} /></TD>
                    <TD className="text-xs text-fg-muted">{f.explanation}</TD>
                  </TR>
                ))}
              </TBody>
            </Table>
            {matrix.notes.length > 0 && (
              <ul className="list-disc space-y-1 pl-4 text-xs text-fg-muted">
                {matrix.notes.map((n, i) => (
                  <li key={i}>{n}</li>
                ))}
              </ul>
            )}
          </CardBody>
        </Card>
      )}
      <div className="grid gap-4 md:grid-cols-3">
        <Callout tone="info" title="Destination IP addresses">
          Packets must be routed, so the destination IP is always visible on the path. If an IP hosts one site, it identifies the site regardless of ECH.
        </Callout>
        <Callout tone="info" title="Timing and volume">
          Encryption hides content, not shape. Sizes, bursts and timing can fingerprint pages or applications through traffic analysis.
        </Callout>
        <Callout tone="info" title="No anonymity claim">
          HTTPS, ECH and encrypted DNS reduce what specific observers learn. None of them provides anonymity or guarantees against traffic analysis.
        </Callout>
      </div>
    </div>
  );
}

function ObserverDiagram({ req, active, onSelect }: { req: ObserverRequest; active: PerspectiveId; onSelect: (entity: string) => void }) {
  const dnsEncrypted = req.dns !== "plain";
  const tlsEncrypted = req.https;
  const nodes = [
    { id: "user", label: "User", sub: "browser / client", icon: Laptop, x: 2 },
    { id: "observer", label: "Network observer", sub: "Wi-Fi · access provider", icon: Radio, x: 37 },
    { id: "resolver", label: "DNS resolver", sub: req.dns === "plain" ? "UDP/53" : req.dns.toUpperCase(), icon: Database, x: 72, y: "top" },
    { id: "destination", label: "Destination server", sub: req.http3 ? "HTTP/3 · QUIC" : req.https ? "HTTPS · TCP" : "HTTP", icon: Server, x: 72, y: "bottom" },
  ] as const;
  const isActive = (id: string) => ENTITY_FOR[id] === active;
  return (
    <div className="relative grid gap-4 md:block md:h-64">
      <svg className="pointer-events-none absolute inset-0 hidden h-full w-full md:block" viewBox="0 0 100 100" preserveAspectRatio="none" aria-hidden>
        <line x1="28" y1="50" x2="37" y2="50" stroke="var(--line-strong)" strokeWidth="0.6" />
        <path d="M63 50 C 68 50, 67 18, 72 18" fill="none" stroke={dnsEncrypted ? "var(--ok)" : "var(--bad)"} strokeWidth="0.6" strokeDasharray={dnsEncrypted ? undefined : "2 1.5"} />
        <path d="M63 50 C 68 50, 67 82, 72 82" fill="none" stroke={tlsEncrypted ? "var(--ok)" : "var(--bad)"} strokeWidth="0.6" strokeDasharray={tlsEncrypted ? undefined : "2 1.5"} />
      </svg>
      {nodes.map((n) => {
        const Icon = n.icon;
        const pos = "y" in n ? (n.y === "top" ? "md:top-2" : "md:bottom-2") : "md:top-1/2 md:-translate-y-1/2";
        return (
          <button
            key={n.id}
            onClick={() => onSelect(n.id)}
            disabled={n.id === "user"}
            style={{ left: `${n.x}%` }}
            className={cn(
              "flex items-center gap-3 rounded-lg border bg-panel p-3 text-left md:absolute md:w-[26%]",
              pos,
              isActive(n.id) ? "border-accent" : "border-line-strong hover:border-fg-faint",
              n.id === "user" && "cursor-default",
            )}
          >
            <Icon className={cn("size-5 shrink-0", isActive(n.id) ? "text-accent" : "text-fg-muted")} />
            <span className="min-w-0">
              <span className="block truncate text-sm font-medium text-fg">{n.label}</span>
              <span className="block truncate font-mono text-[10px] text-fg-faint">{n.sub}</span>
            </span>
          </button>
        );
      })}
      <div className="flex flex-wrap gap-3 text-[11px] text-fg-muted md:absolute md:-bottom-6 md:left-0">
        <span className="flex items-center gap-1">{dnsEncrypted ? <Lock className="size-3 text-ok" /> : <LockOpen className="size-3 text-bad" />} DNS path</span>
        <span className="flex items-center gap-1">{tlsEncrypted ? <Lock className="size-3 text-ok" /> : <LockOpen className="size-3 text-bad" />} Web traffic path</span>
        {req.ech && <span className="flex items-center gap-1"><Lock className="size-3 text-ok" /> Hostname in inner ClientHello</span>}
      </div>
    </div>
  );
}
