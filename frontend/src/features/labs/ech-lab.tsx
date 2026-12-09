"use client";

import * as React from "react";
import { Loader2, Play, ShieldCheck, ShieldOff, Globe, Lock, ListChecks } from "lucide-react";
import { api } from "@/lib/api";
import { useAction } from "@/lib/hooks";
import type { ECHLabResult, ECHMode } from "@/lib/types";
import { fmtDate } from "@/lib/format";
import { cn } from "@/lib/cn";
import { Card, CardBody, CardHeader } from "@/components/ui/card";
import { Button } from "@/components/ui/button";
import { Tabs } from "@/components/ui/tabs";
import { Callout } from "@/components/ui/misc";
import { Badge } from "@/components/ui/badge";
import { Table, THead, TBody, TR, TH, TD } from "@/components/ui/table";
import { CapabilityGate } from "@/components/px/capability-gate";
import { ErrorState, EmptyState } from "@/components/px/states";
import { Val } from "@/components/px/value";
import { FieldVisibilityChip, FieldVisibilityLegend } from "@/components/px/badges";
import { SequenceDiagram } from "@/components/viz/handshake-views";
import { sortByTime } from "@/lib/events";

const MODES: { value: ECHMode; title: string; desc: string; icon: React.ComponentType<{ className?: string }> }[] = [
  { value: "conventional", title: "Conventional HTTPS", desc: "Standard TLS 1.3 with the hostname in the clear SNI, and plaintext DNS.", icon: Globe },
  { value: "ech", title: "HTTPS with ECH", desc: "Real ECH: the true hostname travels in an encrypted inner ClientHello; the outer ClientHello carries a public name.", icon: ShieldCheck },
  { value: "encrypted-dns", title: "HTTPS + encrypted DNS", desc: "DNS over DoH or DoT to the laboratory resolver; TLS SNI still in the clear.", icon: Lock },
  { value: "ech-encrypted-dns", title: "ECH + encrypted DNS", desc: "Both protections combined; evaluates what metadata still remains.", icon: ShieldOff },
];

/** All ECH assessment states from the specification, in display order. */
export const ECH_STATES: { id: string; label: string; tone: "ok" | "bad" | "warn" | "neutral" }[] = [
  { id: "config_discovered", label: "ECH configuration discovered", tone: "neutral" },
  { id: "config_valid", label: "ECH configuration valid", tone: "ok" },
  { id: "not_offered", label: "ECH not offered (conventional ClientHello)", tone: "neutral" },
  { id: "offered", label: "ECH offered", tone: "neutral" },
  { id: "accepted", label: "ECH accepted", tone: "ok" },
  { id: "rejected", label: "ECH rejected", tone: "bad" },
  { id: "retry_config_received", label: "Retry configuration received", tone: "warn" },
  { id: "connection_failed", label: "Connection failed", tone: "bad" },
  { id: "unsupported_client", label: "Unsupported by selected client", tone: "warn" },
  { id: "unsupported_server", label: "Unsupported by selected server", tone: "warn" },
  { id: "inconclusive", label: "Assessment inconclusive", tone: "neutral" },
];

function normaliseState(s: string) {
  return s.toLowerCase().replace(/^ech[_\s-]*/, "").replace(/[\s-]+/g, "_");
}

export function ECHLab() {
  return (
    <CapabilityGate capability="ech" feature="The ECH Privacy Laboratory">
      <ECHInner />
    </CapabilityGate>
  );
}

function ECHInner() {
  const [mode, setMode] = React.useState<ECHMode>("ech");
  const [dnsT, setDnsT] = React.useState<"doh" | "dot">("doh");
  const [results, setResults] = React.useState<Partial<Record<ECHMode, ECHLabResult>>>({});
  const run = useAction((m: ECHMode, d?: "doh" | "dot") => api.runECH(m, d));
  const [runningAll, setRunningAll] = React.useState(false);

  const needsDns = mode === "encrypted-dns" || mode === "ech-encrypted-dns";
  const runOne = async (m: ECHMode) => {
    const r = await run.run(m, m === "encrypted-dns" || m === "ech-encrypted-dns" ? dnsT : undefined);
    if (r) setResults((x) => ({ ...x, [m]: r }));
    return r;
  };
  const runAll = async () => {
    setRunningAll(true);
    for (const m of MODES) {
      const r = await runOne(m.value);
      if (!r) break;
    }
    setRunningAll(false);
  };
  const current = results[mode];

  return (
    <div className="space-y-6">
      <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
        {MODES.map((m, i) => {
          const Icon = m.icon;
          const r = results[m.value];
          return (
            <button
              key={m.value}
              onClick={() => setMode(m.value)}
              aria-pressed={mode === m.value}
              className={cn(
                "rounded-lg border p-4 text-left transition-colors",
                mode === m.value ? "border-accent bg-accent-soft" : "border-line bg-panel hover:border-line-strong",
              )}
            >
              <div className="flex items-center justify-between">
                <span className="font-mono text-[11px] text-fg-faint">Mode {i + 1}</span>
                <Icon className={cn("size-4", mode === m.value ? "text-accent" : "text-fg-faint")} />
              </div>
              <p className="mt-1 text-sm font-semibold text-fg">{m.title}</p>
              <p className="mt-1 text-xs leading-relaxed text-fg-muted">{m.desc}</p>
              {r && (
                <div className="mt-2 flex flex-wrap gap-1">
                  {r.echAccepted ? <Badge tone="ok">ECH accepted</Badge> : r.echOffered ? <Badge tone="warn">ECH offered, not accepted</Badge> : <Badge>ECH not offered</Badge>}
                  <Badge>{r.dnsTransport} DNS</Badge>
                </div>
              )}
            </button>
          );
        })}
      </div>

      <Card>
        <CardBody className="flex flex-wrap items-center gap-3">
          {needsDns && (
            <div className="flex items-center gap-2">
              <span className="text-xs text-fg-muted">Encrypted DNS transport</span>
              <Tabs size="sm" value={dnsT} onChange={setDnsT} items={[{ value: "doh", label: "DoH" }, { value: "dot", label: "DoT" }]} />
            </div>
          )}
          <Button variant="primary" onClick={() => runOne(mode)} disabled={run.loading}>
            {run.loading && !runningAll ? <Loader2 className="animate-spin" /> : <Play />} Run {MODES.find((m) => m.value === mode)?.title}
          </Button>
          <Button onClick={runAll} disabled={run.loading}>
            {runningAll ? <Loader2 className="animate-spin" /> : <ListChecks />} Run all four modes
          </Button>
          <p className="text-[11px] text-fg-faint">Synthetic traffic between laboratory hosts with reserved names, trusted only via the laboratory CA.</p>
        </CardBody>
      </Card>
      {run.error && <ErrorState error={run.error} compact />}

      {current ? <ECHResultView r={current} /> : <EmptyState icon={ShieldCheck} title="Run a mode to see what a network observer can see" />}

      {Object.keys(results).length > 1 && <ModeComparison results={results} />}

      <Card>
        <CardHeader title="What ECH does and does not protect" />
        <CardBody className="grid gap-4 text-sm leading-relaxed text-fg-muted md:grid-cols-3">
          <p>
            <strong className="text-fg">Protected:</strong> the intended hostname and other sensitive ClientHello extensions, which move into an inner
            ClientHello encrypted to the server&apos;s ECH public key.
          </p>
          <p>
            <strong className="text-fg">Still visible:</strong> source and destination IP addresses, ports, the outer (public) server name, packet sizes,
            timing and volume. If many sites share one IP and public name, the hostname is hidden among them; otherwise the IP may reveal it.
          </p>
          <p>
            <strong className="text-fg">Encrypted DNS</strong> protects the DNS transport from on-path observers, but the chosen resolver still sees every
            query. Neither ECH nor encrypted DNS provides anonymity or protection against traffic analysis.
          </p>
        </CardBody>
      </Card>
    </div>
  );
}

function ECHResultView({ r }: { r: ECHLabResult }) {
  const present = new Set(r.states.map(normaliseState));
  const unknownStates = r.states.filter((s) => !ECH_STATES.some((x) => x.id === normaliseState(s)));
  return (
    <div className="space-y-4">
      <Card>
        <CardHeader title="ECH assessment states" description={`${MODES.find((m) => m.value === r.mode)?.title} · ${fmtDate(r.createdAt)}`} />
        <CardBody className="space-y-4">
          <ol className="flex flex-wrap gap-2">
            {ECH_STATES.map((s) => {
              const on = present.has(s.id);
              return (
                <li key={s.id}>
                  <Badge tone={on ? s.tone : "neutral"} className={cn(!on && "opacity-40")}>
                    {on ? "●" : "○"} {s.label}
                  </Badge>
                </li>
              );
            })}
            {unknownStates.map((s) => (
              <li key={s}>
                <Badge tone="info">{s}</Badge>
              </li>
            ))}
          </ol>
          {r.echOffered && !r.echAccepted && (
            <Callout tone="warn" title="ECH was offered but not accepted">
              A GREASE ECH extension or an offered configuration is not proof of successful negotiation. Acceptance is only reported when the client&apos;s
              TLS stack confirms it.
            </Callout>
          )}
          <p className="text-xs text-fg-muted">Evidence: {r.evidence}</p>
        </CardBody>
      </Card>

      <div className="grid gap-4 md:grid-cols-2">
        <SNIPanel title="Outer ClientHello (visible on the wire)" value={r.outerSNI} tone="visible" note="Readable by any on-path observer." />
        <SNIPanel
          title="Inner ClientHello (encrypted)"
          value={r.innerSNI}
          tone={r.echAccepted ? "protected" : "absent"}
          note={
            r.echAccepted
              ? "Shown here from client-side telemetry only; a passive observer cannot read it."
              : r.innerSNI
                ? "ECH was not accepted, so the server used the outer ClientHello."
                : "No inner ClientHello in this mode."
          }
        />
      </div>

      <Card>
        <CardHeader title="Network observer view" description={`DNS transport: ${r.dnsTransport}${r.dnsQueryVisible ? " — DNS query visible on the wire" : ""}`} actions={<FieldVisibilityLegend />} />
        <CardBody>
          <Table>
            <THead>
              <TR>
                <TH>Metadata</TH>
                <TH>Visibility to on-path observer</TH>
                <TH>Observed value</TH>
                <TH>Explanation</TH>
              </TR>
            </THead>
            <TBody>
              {r.observations.map((o) => (
                <TR key={o.field}>
                  <TD className="font-medium">{o.field}</TD>
                  <TD>
                    <FieldVisibilityChip v={o.visibility} />
                  </TD>
                  <TD className="max-w-[220px] break-all font-mono text-xs">
                    <Val v={o.value} compact />
                  </TD>
                  <TD className="text-xs text-fg-muted">{o.explanation}</TD>
                </TR>
              ))}
            </TBody>
          </Table>
        </CardBody>
      </Card>

      {r.events.length > 0 && (
        <Card>
          <CardHeader title="Recorded handshake" />
          <CardBody>
            <SequenceDiagram events={sortByTime(r.events)} cursor={r.events.length - 1} />
          </CardBody>
        </Card>
      )}
      {r.limitations.length > 0 && (
        <Callout tone="info" title="Limitations">
          <ul className="list-disc pl-4">
            {r.limitations.map((l, i) => (
              <li key={i}>{l}</li>
            ))}
          </ul>
        </Callout>
      )}
    </div>
  );
}

function SNIPanel({ title, value, tone, note }: { title: string; value: string | null; tone: "visible" | "protected" | "absent"; note: string }) {
  return (
    <div className={cn("rounded-lg border p-4", tone === "visible" ? "border-bad/30 bg-bad/5" : tone === "protected" ? "border-ok/30 bg-ok/5" : "border-line bg-panel")}>
      <p className="text-xs font-medium text-fg-muted">{title}</p>
      <p className="mt-2 break-all font-mono text-lg text-fg">
        <Val v={value} />
      </p>
      <p className="mt-1 text-[11px] text-fg-muted">{note}</p>
    </div>
  );
}

function ModeComparison({ results }: { results: Partial<Record<ECHMode, ECHLabResult>> }) {
  const modes = MODES.filter((m) => results[m.value]);
  const fields = [...new Set(modes.flatMap((m) => results[m.value]!.observations.map((o) => o.field)))];
  return (
    <Card>
      <CardHeader title="Mode comparison" description="Observer visibility per metadata field across the modes you have run." />
      <CardBody>
        <Table>
          <THead>
            <TR>
              <TH>Metadata</TH>
              {modes.map((m) => (
                <TH key={m.value}>{m.title}</TH>
              ))}
            </TR>
          </THead>
          <TBody>
            {fields.map((f) => (
              <TR key={f}>
                <TD className="font-medium">{f}</TD>
                {modes.map((m) => {
                  const o = results[m.value]!.observations.find((x) => x.field === f);
                  return <TD key={m.value}>{o ? <FieldVisibilityChip v={o.visibility} /> : <FieldVisibilityChip v="not_assessed" />}</TD>;
                })}
              </TR>
            ))}
          </TBody>
        </Table>
      </CardBody>
    </Card>
  );
}
