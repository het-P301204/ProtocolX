"use client";

import * as React from "react";
import { ChevronDown, Check, X, Minus } from "lucide-react";
import type { Finding, HTTP3Probe, HTTP3State, HTTPProbe, Score, Severity, TLSReport, Certificate } from "@/lib/types";
import { fmtDate, fmtMs, fmtPct } from "@/lib/format";
import { cn } from "@/lib/cn";
import { Badge } from "@/components/ui/badge";
import { Table, THead, TBody, TR, TH, TD } from "@/components/ui/table";
import { KV } from "@/components/ui/misc";
import { Val, Bool } from "./value";
import { ConfidenceBadge, SeverityBadge } from "./badges";

/* ---------------- Scores ---------------- */

export function ScoreCard({ title, score, description }: { title: string; score: Score; description?: string }) {
  const [open, setOpen] = React.useState(false);
  const v = score.value;
  const tone = v === null ? "text-fg-faint" : v >= 80 ? "text-ok" : v >= 50 ? "text-warn" : "text-bad";
  return (
    <div className="rounded-lg border border-line bg-panel">
      <div className="p-4">
        <div className="flex items-start justify-between gap-2">
          <div>
            <p className="text-xs text-fg-muted">{title}</p>
            {description && <p className="text-[11px] text-fg-faint">{description}</p>}
          </div>
          <ConfidenceBadge c={score.confidence} />
        </div>
        <div className="mt-2 flex items-end gap-3">
          <p className={cn("font-mono text-3xl font-medium tabular", tone)}>{v === null ? "—" : Math.round(v)}</p>
          <p className="pb-1 text-xs text-fg-muted">{v === null ? "insufficient coverage to score" : "/ 100"}</p>
        </div>
        <div className="mt-3">
          <div className="flex justify-between text-[11px] text-fg-muted">
            <span>Assessment coverage</span>
            <span className="font-mono">{fmtPct(score.coverage, 0, true)}</span>
          </div>
          <div className="mt-1 h-1.5 overflow-hidden rounded-full bg-line">
            <div className="h-full bg-info" style={{ width: `${score.coverage * 100}%` }} />
          </div>
        </div>
      </div>
      <button
        onClick={() => setOpen((o) => !o)}
        aria-expanded={open}
        className="flex w-full items-center justify-between border-t border-line px-4 py-2 text-xs text-fg-muted hover:bg-panel-2"
      >
        Criteria and evidence
        <ChevronDown className={cn("size-4 transition-transform", open && "rotate-180")} />
      </button>
      {open && (
        <div className="border-t border-line">
          <Table>
            <THead>
              <TR>
                <TH>Criterion</TH>
                <TH className="text-right">Weight</TH>
                <TH className="text-right">Points</TH>
                <TH>Evidence</TH>
              </TR>
            </THead>
            <TBody>
              {score.criteria.map((c) => (
                <TR key={c.id}>
                  <TD className="text-xs">{c.name}</TD>
                  <TD className="text-right font-mono text-xs">{fmtPct(c.weight <= 1 ? c.weight * 100 : c.weight, 0)}</TD>
                  <TD className="text-right font-mono text-xs">
                    {c.assessed ? (
                      `${c.points ?? 0}/${c.maxPoints}`
                    ) : (
                      <span className="text-fg-faint" title="Not assessed — earns no points and is excluded from coverage">
                        not assessed
                      </span>
                    )}
                  </TD>
                  <TD className="text-xs text-fg-muted">{c.evidence}</TD>
                </TR>
              ))}
            </TBody>
          </Table>
          <p className="px-4 py-2 text-[11px] text-fg-faint">
            Methodology {score.methodologyVersion}. A custom ProtocolX methodology — not an official or regulatory score. Unknown criteria never earn points
            and are not treated as failures.
          </p>
        </div>
      )}
    </div>
  );
}

/* ---------------- HTTP/3 state ladder ---------------- */

const LADDER: { id: HTTP3State; label: string }[] = [
  { id: "advertised", label: "Advertised (Alt-Svc / HTTPS RR)" },
  { id: "attempted", label: "QUIC connection attempted" },
  { id: "negotiated", label: "HTTP/3 negotiated" },
];

export function HTTP3Ladder({ probe }: { probe: HTTP3Probe }) {
  const reached = (id: HTTP3State) => {
    if (id === "advertised") return probe.advertised;
    if (id === "attempted") return ["attempted", "negotiated", "failed", "inconclusive"].includes(probe.state);
    return probe.state === "negotiated";
  };
  const terminal: Record<string, { label: string; tone: "ok" | "bad" | "warn" | "neutral" }> = {
    negotiated: { label: "HTTP/3 successfully negotiated", tone: "ok" },
    failed: { label: "HTTP/3 failed under tested conditions", tone: "bad" },
    unsupported_by_scanner: { label: "HTTP/3 unsupported by scanner (e.g. UDP blocked)", tone: "warn" },
    inconclusive: { label: "Assessment inconclusive", tone: "warn" },
    not_advertised: { label: "HTTP/3 not advertised", tone: "neutral" },
    advertised: { label: "Advertised only — not proven", tone: "warn" },
    attempted: { label: "Attempted", tone: "neutral" },
  };
  const t = terminal[probe.state];
  return (
    <div>
      <ol className="flex flex-col gap-1.5 sm:flex-row sm:items-center">
        {LADDER.map((s, i) => {
          const on = reached(s.id);
          return (
            <li key={s.id} className="flex items-center gap-1.5">
              <span
                className={cn(
                  "flex items-center gap-1.5 rounded border px-2 py-1 text-xs",
                  on ? "border-accent/50 bg-accent-soft text-fg" : "border-line text-fg-faint",
                )}
              >
                {on ? <Check className="size-3 text-accent" /> : <Minus className="size-3" />} {s.label}
              </span>
              {i < LADDER.length - 1 && <span className="hidden text-fg-faint sm:inline">→</span>}
            </li>
          );
        })}
      </ol>
      <div className="mt-2 flex flex-wrap items-center gap-2 text-xs">
        <Badge tone={t?.tone ?? "neutral"}>{t?.label ?? probe.state}</Badge>
        {probe.quicVersion && <span className="font-mono text-fg-muted">QUIC {probe.quicVersion}</span>}
        {probe.error && <span className="text-bad">{probe.error}</span>}
      </div>
      <p className="mt-1 text-[11px] text-fg-faint">An Alt-Svc header alone is not proof of HTTP/3 support; ProtocolX attempts a real QUIC connection.</p>
    </div>
  );
}

/* ---------------- Protocol probes table ---------------- */

export function ProbeTable({ h1, h2, h3 }: { h1: HTTPProbe; h2: HTTPProbe; h3: HTTP3Probe }) {
  const rows: [string, HTTPProbe][] = [
    ["HTTP/1.1", h1],
    ["HTTP/2", h2],
    ["HTTP/3", h3],
  ];
  return (
    <Table>
      <THead>
        <TR>
          <TH>Requested</TH>
          <TH>Status</TH>
          <TH>Negotiated</TH>
          <TH className="text-right">Code</TH>
          <TH className="text-right">Connect</TH>
          <TH className="text-right">TLS</TH>
          <TH className="text-right">TTFB</TH>
          <TH className="text-right">Total</TH>
        </TR>
      </THead>
      <TBody>
        {rows.map(([label, p]) => (
          <TR key={label}>
            <TD className="font-medium">{label}</TD>
            <TD>
              <Badge tone={p.status === "negotiated" ? "ok" : p.status === "failed" ? "bad" : "neutral"}>{p.status.replace(/_/g, " ")}</Badge>
            </TD>
            <TD className="font-mono text-xs">
              <Val v={p.negotiated} compact />
            </TD>
            <TD className="text-right font-mono text-xs"><Val v={p.statusCode} compact /></TD>
            <TD className="text-right font-mono text-xs"><Val v={fmtMs(p.connectMs)} compact /></TD>
            <TD className="text-right font-mono text-xs"><Val v={fmtMs(p.tlsMs)} compact /></TD>
            <TD className="text-right font-mono text-xs"><Val v={fmtMs(p.ttfbMs)} compact /></TD>
            <TD className="text-right font-mono text-xs"><Val v={fmtMs(p.totalMs)} compact /></TD>
          </TR>
        ))}
      </TBody>
    </Table>
  );
}

/* ---------------- Findings ---------------- */

const SEV_ORDER: Severity[] = ["critical", "high", "medium", "low", "informational"];

export function FindingsList({ findings, empty = "No findings." }: { findings: Finding[]; empty?: string }) {
  const [filter, setFilter] = React.useState<"all" | Finding["category"]>("all");
  const sorted = [...findings]
    .filter((f) => filter === "all" || f.category === filter)
    .sort((a, b) => SEV_ORDER.indexOf(a.severity) - SEV_ORDER.indexOf(b.severity));
  if (findings.length === 0) return <p className="text-sm text-fg-muted">{empty}</p>;
  return (
    <div className="space-y-2">
      <div className="flex flex-wrap gap-1.5 text-xs">
        {(["all", "security", "modernisation", "privacy"] as const).map((c) => (
          <button
            key={c}
            onClick={() => setFilter(c)}
            aria-pressed={filter === c}
            className={cn("rounded border px-2 py-0.5", filter === c ? "border-accent text-accent" : "border-line text-fg-muted hover:text-fg")}
          >
            {c} {c === "all" ? findings.length : findings.filter((f) => f.category === c).length}
          </button>
        ))}
      </div>
      <p className="text-[11px] text-fg-faint">
        Security requirements and optional modernisation are separated: missing HTTP/3 or ECH is not by itself a vulnerability or non-compliance.
      </p>
      {sorted.map((f) => (
        <FindingItem key={f.id} f={f} />
      ))}
    </div>
  );
}

function FindingItem({ f }: { f: Finding }) {
  const [open, setOpen] = React.useState(false);
  return (
    <div className="rounded-md border border-line bg-bg-sunken">
      <button onClick={() => setOpen((o) => !o)} aria-expanded={open} className="flex w-full items-start gap-3 px-3 py-2.5 text-left">
        <SeverityBadge s={f.severity} />
        <div className="min-w-0 flex-1">
          <p className="text-sm text-fg">{f.title}</p>
          <p className="mt-0.5 text-xs text-fg-muted">{f.observation}</p>
        </div>
        <Badge>{f.category}</Badge>
        <ChevronDown className={cn("mt-0.5 size-4 shrink-0 text-fg-faint transition-transform", open && "rotate-180")} />
      </button>
      {open && (
        <div className="border-t border-line px-3 py-3">
          <KV
            items={[
              ["Finding ID", <span key="id" className="font-mono text-xs">{f.id}</span>],
              ["Target asset", f.assetTarget],
              ["Test method", f.testMethod],
              ["Evidence", <span key="ev" className="font-mono text-xs">{f.evidence}</span>],
              ["Expected", f.expected],
              ["Actual", f.actual],
              ["Security impact", f.securityImpact],
              ["Business implications", f.businessImplications],
              ["Confidence", f.confidence],
              ["Standards", f.standards.join(", ") || "—"],
              ["Controls", f.controls.join(", ") || "—"],
              ["Recommendation", f.recommendation],
              ["Verification", f.verification],
              ["Limitations", f.limitations],
              ["Timestamp", fmtDate(f.timestamp)],
            ]}
          />
        </div>
      )}
    </div>
  );
}

/* ---------------- TLS ---------------- */

export function TLSSummary({ tls }: { tls: TLSReport }) {
  return (
    <div className="grid gap-4 md:grid-cols-2">
      <KV
        items={[
          ["TLS version", <span key="v" className="font-mono">{tls.version}</span>],
          ["Cipher suite", <span key="c" className="font-mono text-xs">{tls.cipherSuite}</span>],
          ["ALPN", <Val key="a" v={tls.alpn} />],
          [
            "Key exchange group",
            <span key="g" className="flex flex-wrap items-center gap-1.5">
              <Val v={tls.group} />
              {tls.groupIsHybridPQ && <Badge tone="ok">hybrid post-quantum</Badge>}
            </span>,
          ],
          ["Server name", <span key="s" className="font-mono text-xs">{tls.serverName}</span>],
          ["Session resumed", <Bool key="r" v={tls.resumed} />],
          ["Handshake", <Val key="h" v={fmtMs(tls.handshakeMs)} />],
        ]}
      />
      <KV
        items={[
          [
            "Chain trust",
            tls.verified ? (
              <span key="t" className="flex items-center gap-1 text-ok"><Check className="size-4" /> verified</span>
            ) : (
              <span key="t" className="flex items-center gap-1 text-bad"><X className="size-4" /> {tls.verifyError ?? "not verified"}</span>
            ),
          ],
          ["OCSP stapled", <Bool key="o" v={tls.ocspStapled} />],
          ["SCTs observed", tls.sctCount],
          ["Leaf key", tls.chain[0] ? `${tls.chain[0].publicKeyAlgorithm}${tls.chain[0].publicKeyBits ? ` ${tls.chain[0].publicKeyBits}` : ""}` : null],
          ["Leaf signature", tls.chain[0]?.signatureAlgorithm ?? null],
          ["Test method", tls.method],
          ["Observed", fmtDate(tls.observedAt)],
        ].map(([k, v]) => [k, <Val key={String(k)} v={v as React.ReactNode} />] as [React.ReactNode, React.ReactNode])}
      />
      {tls.supportedVersions.length > 0 && (
        <div className="md:col-span-2">
          <p className="mb-1 text-xs font-medium text-fg-muted">Protocol versions tested</p>
          <div className="flex flex-wrap gap-1.5">
            {tls.supportedVersions.map((v) => (
              <Badge key={v.version} tone={v.supported === null ? "neutral" : v.supported ? (/1\.[01]$/.test(v.version) ? "bad" : "ok") : "neutral"}>
                {v.version}: {v.supported === null ? "not tested" : v.supported ? "supported" : "not supported"}
              </Badge>
            ))}
          </div>
        </div>
      )}
      {tls.limitations.length > 0 && (
        <ul className="list-disc space-y-0.5 pl-4 text-[11px] text-fg-faint md:col-span-2">
          {tls.limitations.map((l, i) => (
            <li key={i}>{l}</li>
          ))}
        </ul>
      )}
    </div>
  );
}

/* ---------------- Certificates ---------------- */

export function CertificateChain({ chain, onSelect, selected }: { chain: Certificate[]; onSelect?: (i: number) => void; selected?: number }) {
  return (
    <ol className="space-y-2">
      {chain.map((c, i) => (
        <li key={c.fingerprintSHA256 || i}>
          <button
            onClick={() => onSelect?.(i)}
            className={cn(
              "w-full rounded-md border p-3 text-left transition-colors",
              selected === i ? "border-accent bg-accent-soft" : "border-line bg-bg-sunken hover:border-line-strong",
            )}
            style={{ marginLeft: `${Math.min(i, 3) * 14}px`, width: `calc(100% - ${Math.min(i, 3) * 14}px)` }}
          >
            <div className="flex flex-wrap items-center justify-between gap-2">
              <span className="text-xs text-fg-faint">{i === 0 ? "Leaf" : c.isCA ? (i === chain.length - 1 ? "Root / top of presented chain" : "Intermediate CA") : `Certificate ${i}`}</span>
              <ExpiryBadge days={c.daysRemaining} />
            </div>
            <p className="mt-1 break-all font-mono text-xs text-fg">{c.subject}</p>
            <p className="break-all text-[11px] text-fg-muted">issued by {c.issuer}</p>
          </button>
        </li>
      ))}
    </ol>
  );
}

export function ExpiryBadge({ days }: { days: number }) {
  if (days < 0) return <Badge tone="bad">expired {Math.abs(days)}d ago</Badge>;
  if (days < 14) return <Badge tone="bad">{days}d left</Badge>;
  if (days < 30) return <Badge tone="warn">{days}d left</Badge>;
  return <Badge tone="ok">{days}d left</Badge>;
}

export function CertificateDetail({ c }: { c: Certificate }) {
  return (
    <div className="space-y-3">
      <KV
        items={[
          ["Subject", <span key="s" className="break-all font-mono text-xs">{c.subject}</span>],
          ["Issuer", <span key="i" className="break-all font-mono text-xs">{c.issuer}</span>],
          ["Serial", <span key="n" className="break-all font-mono text-xs">{c.serial}</span>],
          ["Valid from", fmtDate(c.notBefore)],
          ["Valid until", fmtDate(c.notAfter)],
          ["Public key", `${c.publicKeyAlgorithm}${c.publicKeyBits ? ` (${c.publicKeyBits} bits)` : ""}`],
          ["Signature", c.signatureAlgorithm],
          ["Key usage", c.keyUsage.join(", ") || "—"],
          ["Extended key usage", c.extKeyUsage.join(", ") || "—"],
          ["Basic constraints", c.isCA ? `CA${c.pathLen !== null ? `, pathlen ${c.pathLen}` : ""}` : "end entity"],
          ["SHA-256", <span key="f" className="break-all font-mono text-[11px]">{c.fingerprintSHA256}</span>],
        ]}
      />
      {c.sans.length > 0 && (
        <div>
          <p className="mb-1 text-xs font-medium text-fg-muted">Subject Alternative Names ({c.sans.length})</p>
          <div className="flex max-h-32 flex-wrap gap-1 overflow-y-auto">
            {c.sans.map((s) => (
              <span key={s} className="rounded border border-line bg-bg-sunken px-1.5 py-0.5 font-mono text-[11px] text-fg">
                {s}
              </span>
            ))}
          </div>
        </div>
      )}
    </div>
  );
}

/** Expiry timeline: horizontal bars for each certificate's validity window, with a "today" marker. */
export function ExpiryTimeline({ chain, now: nowProp }: { chain: Certificate[]; now?: number }) {
  const [mountedAt] = React.useState(() => Date.now());
  const now = nowProp ?? mountedAt;
  const valid = chain.filter((c) => !Number.isNaN(new Date(c.notBefore).getTime()));
  if (valid.length === 0) return null;
  const starts = valid.map((c) => new Date(c.notBefore).getTime());
  const ends = valid.map((c) => new Date(c.notAfter).getTime());
  const min = Math.min(...starts, now);
  const max = Math.max(...ends, now);
  const pos = (t: number) => ((t - min) / (max - min || 1)) * 100;
  return (
    <div className="space-y-2">
      {valid.map((c, i) => {
        const s = pos(new Date(c.notBefore).getTime());
        const e = pos(new Date(c.notAfter).getTime());
        return (
          <div key={i} className="grid grid-cols-[minmax(0,140px)_1fr] items-center gap-3">
            <span className="truncate text-[11px] text-fg-muted" title={c.subject}>
              {i === 0 ? "Leaf" : c.subject.replace(/^.*CN=/, "").slice(0, 28)}
            </span>
            <div className="relative h-4 rounded bg-bg-sunken">
              <div
                className={cn("absolute inset-y-0 rounded", c.daysRemaining < 0 ? "bg-bad/60" : c.daysRemaining < 30 ? "bg-warn/60" : "bg-ok/50")}
                style={{ left: `${s}%`, width: `${Math.max(0.5, e - s)}%` }}
              />
              <div className="absolute inset-y-[-3px] w-px bg-accent" style={{ left: `${pos(now)}%` }} />
            </div>
          </div>
        );
      })}
      <div className="grid grid-cols-[minmax(0,140px)_1fr] gap-3 text-[10px] text-fg-faint">
        <span />
        <div className="flex justify-between">
          <span>{new Date(min).getFullYear()}</span>
          <span className="text-accent">today</span>
          <span>{new Date(max).getFullYear()}</span>
        </div>
      </div>
    </div>
  );
}
