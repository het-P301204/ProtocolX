"use client";

import * as React from "react";
import Link from "next/link";
import {
  ClipboardCheck,
  Zap,
  Radio,
  Timer,
  Gauge,
  ShieldCheck,
  AlertTriangle,
  FlaskConical,
  ArrowRight,
} from "lucide-react";
import { api } from "@/lib/api";
import { useApi } from "@/lib/hooks";
import { NAV } from "@/lib/nav";
import type { Dashboard as DashboardData, Job } from "@/lib/types";
import { fmtDate, fmtMs, fmtNum, fmtPct, fmtRelative, humanize, protoLabel } from "@/lib/format";
import { protoColor } from "@/lib/protocols";
import { Card, CardBody, CardHeader } from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { Progress } from "@/components/ui/misc";
import { Table, THead, TBody, TR, TH, TD } from "@/components/ui/table";
import { KPI } from "@/components/px/kpi";
import { ErrorState, EmptyState } from "@/components/px/states";
import { CapStatusBadge, DemoBadge, SeverityBadge, StatusDot } from "@/components/px/badges";
import { useSystem } from "@/components/px/system-context";
import { SimpleBars, SimpleLine } from "@/components/viz/charts";
import { TopologyOverview } from "@/components/viz/topology";
import { Val } from "@/components/px/value";

export function Dashboard() {
  const dash = useApi(() => api.dashboard(), []);
  const d = dash.data;
  return (
    <div className="space-y-6">
      {d?.demo && (
        <div className="flex flex-wrap items-center gap-2 rounded-md border border-info/30 bg-info/5 px-3 py-2 text-xs text-fg-muted">
          <DemoBadge /> Some figures include labelled sample data. Disable it in <Link href="/settings" className="text-accent hover:underline">Settings</Link>.
        </div>
      )}
      {dash.error && <ErrorState error={dash.error} onRetry={dash.reload} compact />}
      <KpiGrid d={d} loading={dash.loading} />
      <FlagshipCards />
      <div className="grid gap-4 xl:grid-cols-[minmax(0,1fr)_340px]">
        <Card>
          <CardHeader title="Network topology" description="Deployment components, coloured by the capability status the API reports." />
          <CardBody>
            <TopologyOverview />
          </CardBody>
        </Card>
        <SystemIndicators />
      </div>
      {d && <Charts d={d} />}
      {d && (
        <div className="grid gap-4 lg:grid-cols-3">
          <RecentFindings d={d} />
          <JobsList title="Recent network experiments" jobs={d.recentExperiments} empty="No experiments have been run yet." />
          <JobsList title="Running laboratory jobs" jobs={d.runningJobs} empty="No jobs are running." showProgress />
        </div>
      )}
    </div>
  );
}

function KpiGrid({ d, loading }: { d: DashboardData | null; loading: boolean }) {
  const k = d?.kpis;
  const v = (x: number | undefined) => (loading && !d ? "…" : k ? fmtNum(x ?? null) : null);
  return (
    <div className="grid grid-cols-2 gap-3 md:grid-cols-4">
      <KPI label="Completed protocol assessments" value={v(k?.assessments)} icon={ClipboardCheck} />
      <KPI label="Confirmed HTTP/3 endpoints" value={v(k?.http3Endpoints)} icon={Zap} tone="accent" sub="Negotiated, not just advertised" />
      <KPI label="Successful QUIC connections" value={v(k?.quicConnections)} icon={Radio} />
      <KPI label="Completed benchmark experiments" value={v(k?.benchmarks)} icon={Timer} />
      <KPI label="Average measured response latency" value={k ? fmtMs(k.avgLatencyMs) : loading ? "…" : null} icon={Gauge} />
      <KPI label="Confirmed ECH sessions" value={v(k?.echSessions)} icon={ShieldCheck} tone="ok" sub="Acceptance verified by client" />
      <KPI label="Transport security findings" value={v(k?.findings)} icon={AlertTriangle} />
      <div className="rounded-lg border border-line bg-panel px-4 py-3">
        <div className="flex items-center justify-between">
          <p className="text-xs text-fg-muted">Laboratory capability status</p>
          <FlaskConical className="size-4 text-fg-faint" aria-hidden />
        </div>
        <div className="mt-2.5">{k ? <CapStatusBadge s={k.labStatus} /> : <Val v={loading ? "…" : null} compact />}</div>
        <Link href="/capabilities" className="mt-1.5 inline-block text-[11px] text-accent hover:underline">
          Capability Centre
        </Link>
      </div>
    </div>
  );
}

function FlagshipCards() {
  const sys = useSystem();
  const flagships = NAV.flatMap((g) => g.items).filter((i) => i.flagship);
  return (
    <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
      {flagships.map((f, i) => {
        const Icon = f.icon;
        const missing = (f.requires ?? []).filter((id) => sys.capability(id)?.status !== "available");
        return (
          <Link
            key={f.href}
            href={f.href}
            className="group flex flex-col rounded-lg border border-line bg-panel p-4 transition-colors hover:border-accent/60"
          >
            <div className="flex items-center justify-between">
              <span className="font-mono text-[11px] text-accent">Flagship {i + 1}</span>
              <Icon className="size-4 text-fg-faint group-hover:text-accent" aria-hidden />
            </div>
            <p className="mt-2 text-sm font-semibold text-fg">{f.label}</p>
            <p className="mt-1 flex-1 text-xs leading-relaxed text-fg-muted">{f.description}</p>
            <div className="mt-3 flex items-center justify-between text-[11px]">
              {sys.caps ? (
                missing.length === 0 ? (
                  <span className="flex items-center gap-1.5 text-ok">
                    <StatusDot s="available" /> Ready
                  </span>
                ) : (
                  <span className="flex items-center gap-1.5 text-fg-muted">
                    <StatusDot s="unavailable" /> Needs {missing.join(", ")}
                  </span>
                )
              ) : (
                <span className="text-fg-faint">Status unknown</span>
              )}
              <ArrowRight className="size-3.5 text-fg-faint transition-transform group-hover:translate-x-0.5 group-hover:text-accent" />
            </div>
          </Link>
        );
      })}
    </div>
  );
}

function SystemIndicators() {
  const sys = useSystem();
  const items: { label: string; s: "available" | "unavailable" | "degraded" | "unknown" | "offline"; detail?: string }[] = [
    {
      label: "API",
      s: sys.apiOnline === null ? "unknown" : sys.apiOnline ? "available" : "offline",
      detail: sys.health ? `${sys.health.version} · ${sys.health.profile}` : sys.healthError?.message,
    },
    {
      label: "Database",
      s: !sys.health ? (sys.apiOnline === false ? "offline" : "unknown") : sys.health.db === "up" ? "available" : sys.health.db === "memory" ? "degraded" : "unavailable",
      detail: sys.health ? (sys.health.db === "memory" ? "in-memory store (not persisted)" : sys.health.db) : undefined,
    },
    ...(
      [
        ["HTTP/3", "http3"],
        ["QUIC", "quic"],
        ["ECH", "ech"],
        ["Network simulation", "netem"],
        ["Packet capture", "pcap"],
      ] as const
    ).map(([label, id]) => {
      const c = sys.capability(id);
      return { label, s: sys.apiOnline === false ? ("offline" as const) : (c?.status ?? "unknown"), detail: c?.detail };
    }),
  ];
  return (
    <Card>
      <CardHeader title="System indicators" description="Checked against the running deployment every 30 s." />
      <CardBody className="space-y-2">
        {items.map((it) => (
          <div key={it.label} className="flex items-start gap-2.5 text-sm">
            <StatusDot s={it.s} className="mt-1.5" />
            <div className="min-w-0 flex-1">
              <div className="flex items-center justify-between gap-2">
                <span className="text-fg">{it.label}</span>
                <span className="text-[11px] text-fg-faint">{it.s}</span>
              </div>
              {it.detail && <p className="truncate text-[11px] text-fg-faint" title={it.detail}>{it.detail}</p>}
            </div>
          </div>
        ))}
        <div className="flex items-center justify-between border-t border-line pt-2 text-sm">
          <span className="text-fg">Available laboratory workers</span>
          <span className="font-mono text-fg">{sys.caps ? (sys.caps.labWorker.reachable ? sys.caps.labWorker.workers : 0) : "—"}</span>
        </div>
      </CardBody>
    </Card>
  );
}

function Charts({ d }: { d: DashboardData }) {
  const adoption = [
    { protocol: "HTTP/1.1", key: "h1", endpoints: d.adoption.http1 },
    { protocol: "HTTP/2", key: "h2", endpoints: d.adoption.http2 },
    { protocol: "HTTP/3", key: "h3", endpoints: d.adoption.http3 },
  ];
  const benchRows = [...d.benchmarkSummary]
    .slice(-8)
    .map((b) => {
      const row: Record<string, unknown> = { run: fmtDate(b.at)?.split(",")[0] ?? b.id.slice(0, 6) };
      for (const p of b.protocols) row[p.protocol] = p.medianMs;
      return row;
    });
  const benchProtos = [...new Set(d.benchmarkSummary.flatMap((b) => b.protocols.map((p) => p.protocol)))];
  const trendProtos = [...new Set(d.latencyTrend.map((p) => p.protocol))];
  const trend = React.useMemo(() => {
    const m = new Map<string, Record<string, unknown>>();
    for (const p of d.latencyTrend) {
      const k = p.at;
      if (!m.has(k)) m.set(k, { at: k });
      m.get(k)![p.protocol] = p.ms;
    }
    return [...m.values()].sort((a, b) => String(a.at).localeCompare(String(b.at)));
  }, [d.latencyTrend]);
  const ech = [
    { state: "Accepted", key: "accepted", n: d.echResults.accepted },
    { state: "Rejected", key: "rejected", n: d.echResults.rejected },
    { state: "Not offered", key: "notOffered", n: d.echResults.notOffered },
    { state: "Inconclusive", key: "inconclusive", n: d.echResults.inconclusive },
  ];
  const echColor: Record<string, string> = { accepted: "var(--ok)", rejected: "var(--bad)", notOffered: "var(--fg-faint)", inconclusive: "var(--warn)" };

  return (
    <div className="grid gap-4 lg:grid-cols-2">
      <Card>
        <CardHeader title="HTTP protocol adoption" description={`Observed support across ${d.adoption.total} assessed endpoints`} />
        <CardBody>
          {d.adoption.total === 0 ? (
            <EmptyState title="No endpoints assessed yet" action={<Link className="text-xs text-accent hover:underline" href="/inspect/scanner">Run a scan</Link>} />
          ) : (
            <SimpleBars data={adoption} x="protocol" series={[{ key: "endpoints", label: "endpoints", color: "var(--accent)" }]} colorByRow={(r) => protoColor(String(r.key))} height={220} label="Protocol adoption" />
          )}
        </CardBody>
      </Card>
      <Card>
        <CardHeader title="Benchmark comparison" description="Median total response time per run (ms)" />
        <CardBody>
          {benchRows.length === 0 ? (
            <EmptyState title="No benchmarks yet" action={<Link className="text-xs text-accent hover:underline" href="/labs/benchmark">Open Benchmark Lab</Link>} />
          ) : (
            <SimpleBars data={benchRows} x="run" series={benchProtos.map((p) => ({ key: p, label: protoLabel(p), color: protoColor(p) }))} height={220} yUnit=" ms" label="Benchmark medians per run" />
          )}
        </CardBody>
      </Card>
      <Card>
        <CardHeader title="Network latency trend" description="Measured latency over time, by protocol (ms)" />
        <CardBody>
          {trend.length < 2 ? (
            <EmptyState title="Not enough measurements for a trend" />
          ) : (
            <SimpleLine
              data={trend}
              x="at"
              series={trendProtos.map((p) => ({ key: p, label: protoLabel(p), color: protoColor(p) }))}
              height={220}
              yUnit=" ms"
              label="Latency trend"
              xFormatter={(v) => fmtRelative(String(v)) ?? String(v)}
            />
          )}
        </CardBody>
      </Card>
      <div className="grid gap-4 sm:grid-cols-2">
        <Card>
          <CardHeader title="Protocol negotiation" description="Requested → negotiated" />
          <CardBody className="p-0">
            {d.negotiation.length === 0 ? (
              <p className="p-4 text-sm text-fg-muted">No negotiation results yet.</p>
            ) : (
              <Table>
                <THead>
                  <TR>
                    <TH>Requested</TH>
                    <TH>Negotiated</TH>
                    <TH className="text-right">n</TH>
                  </TR>
                </THead>
                <TBody>
                  {d.negotiation.map((n) => (
                    <TR key={`${n.requested}-${n.negotiated}`}>
                      <TD>{protoLabel(n.requested)}</TD>
                      <TD className={n.requested !== n.negotiated ? "text-warn" : undefined}>{protoLabel(n.negotiated)}</TD>
                      <TD className="text-right font-mono text-xs">{n.count}</TD>
                    </TR>
                  ))}
                </TBody>
              </Table>
            )}
          </CardBody>
        </Card>
        <Card>
          <CardHeader title="ECH negotiation results" />
          <CardBody>
            <SimpleBars data={ech} x="state" series={[{ key: "n", label: "sessions", color: "var(--ok)" }]} colorByRow={(r) => echColor[String(r.key)]} height={180} label="ECH results" />
          </CardBody>
        </Card>
      </div>
    </div>
  );
}

function RecentFindings({ d }: { d: DashboardData }) {
  return (
    <Card>
      <CardHeader title="Recent security findings" actions={<Link className="text-xs text-accent hover:underline" href="/assurance/assessment">All</Link>} />
      <CardBody className="p-2">
        {d.recentFindings.length === 0 ? (
          <p className="p-2 text-sm text-fg-muted">No findings recorded.</p>
        ) : (
          <ul className="divide-y divide-line">
            {d.recentFindings.slice(0, 6).map((f) => (
              <li key={f.id} className="px-2 py-2">
                <div className="flex items-start justify-between gap-2">
                  <p className="text-sm text-fg">{f.title}</p>
                  <SeverityBadge s={f.severity} />
                </div>
                <p className="mt-0.5 truncate font-mono text-[11px] text-fg-faint">
                  {f.assetTarget} · {fmtRelative(f.timestamp)}
                </p>
              </li>
            ))}
          </ul>
        )}
      </CardBody>
    </Card>
  );
}

function JobsList({ title, jobs, empty, showProgress }: { title: string; jobs: Job[]; empty: string; showProgress?: boolean }) {
  return (
    <Card>
      <CardHeader title={title} />
      <CardBody className="p-2">
        {jobs.length === 0 ? (
          <p className="p-2 text-sm text-fg-muted">{empty}</p>
        ) : (
          <ul className="divide-y divide-line">
            {jobs.slice(0, 6).map((j) => (
              <li key={j.id} className="px-2 py-2">
                <div className="flex items-center justify-between gap-2">
                  <span className="text-sm text-fg">{humanize(j.kind)}</span>
                  <Badge tone={j.status === "completed" ? "ok" : j.status === "failed" ? "bad" : j.status === "running" ? "accent" : "neutral"}>{j.status}</Badge>
                </div>
                <p className="mt-0.5 font-mono text-[11px] text-fg-faint">
                  {j.id.slice(0, 8)} · {fmtRelative(j.createdAt)}
                  {showProgress ? ` · ${fmtPct(j.progress, 0, true)}` : ""}
                </p>
                {showProgress && <Progress value={j.progress} className="mt-1.5" />}
              </li>
            ))}
          </ul>
        )}
      </CardBody>
    </Card>
  );
}
