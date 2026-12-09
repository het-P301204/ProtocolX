"use client";

import * as React from "react";
import Link from "next/link";
import { Columns2 } from "lucide-react";
import { api } from "@/lib/api";
import { useApi } from "@/lib/hooks";
import type { BenchResult } from "@/lib/types";
import { fmtDate, fmtMs, protoLabel } from "@/lib/format";
import { protoColor } from "@/lib/protocols";
import { Card, CardBody, CardHeader } from "@/components/ui/card";
import { Field, Select } from "@/components/ui/form";
import { Callout } from "@/components/ui/misc";
import { Tabs } from "@/components/ui/tabs";
import { Table, THead, TBody, TR, TH, TD } from "@/components/ui/table";
import { ErrorState, EmptyState } from "@/components/px/states";
import { Val } from "@/components/px/value";
import { SimpleBars } from "@/components/viz/charts";
import { HandshakeLab } from "@/features/labs/handshake-lab";

export function ComparisonStudio() {
  const [tab, setTab] = React.useState<"bench" | "handshake">("bench");
  return (
    <div className="space-y-6">
      <Tabs
        value={tab}
        onChange={setTab}
        items={[
          { value: "bench", label: "Benchmark runs" },
          { value: "handshake", label: "Handshake sessions" },
        ]}
      />
      {tab === "bench" ? <BenchCompare /> : <HandshakeLab />}
    </div>
  );
}

const label = (b: BenchResult) => `${b.request.protocols.map(protoLabel).join("/")} · ${b.request.scenario} · ${b.environment.network} · ${fmtDate(b.startedAt)}`;

function BenchCompare() {
  const runs = useApi(() => api.benches(), []);
  const [a, setA] = React.useState("");
  const [b, setB] = React.useState("");
  if (runs.error) return <ErrorState error={runs.error} onRetry={runs.reload} />;
  if (runs.loading && !runs.data) return <p className="text-sm text-fg-muted">Loading…</p>;
  const list = runs.data ?? [];
  if (list.length < 2)
    return (
      <EmptyState icon={Columns2} title="Two or more benchmark runs are needed" action={<Link className="text-xs text-accent hover:underline" href="/labs/benchmark">Open Benchmark Lab</Link>}>
        For a meaningful comparison, change one variable at a time — for example the same plan under two network profiles.
      </EmptyState>
    );
  const A = list.find((x) => x.id === a);
  const B = list.find((x) => x.id === b);
  const differences: string[] = [];
  if (A && B) {
    const ra = A.request;
    const rb = B.request;
    (["scenario", "iterations", "concurrency", "payloadBytes", "reuseConnections", "profileId", "order"] as const).forEach((k) => {
      if (String(ra[k]) !== String(rb[k])) differences.push(`${k}: ${String(ra[k] ?? "—")} vs ${String(rb[k] ?? "—")}`);
    });
    if (A.environment.network !== B.environment.network) differences.push(`network: ${A.environment.network} vs ${B.environment.network}`);
    if (A.environment.quicGo !== B.environment.quicGo) differences.push(`quic-go: ${A.environment.quicGo} vs ${B.environment.quicGo}`);
  }
  const protos = A && B ? [...new Set([...A.protocols, ...B.protocols].map((p) => p.protocol))] : [];
  const chart = protos.map((p) => ({
    protocol: protoLabel(p),
    A: A?.protocols.find((x) => x.protocol === p)?.total.median ?? null,
    B: B?.protocols.find((x) => x.protocol === p)?.total.median ?? null,
  }));

  return (
    <div className="space-y-4">
      <div className="grid gap-3 md:grid-cols-2">
        <Field label="Run A">
          <Select value={a} onChange={(e) => setA(e.target.value)}>
            <option value="">Choose…</option>
            {list.map((r) => (
              <option key={r.id} value={r.id}>{label(r)}</option>
            ))}
          </Select>
        </Field>
        <Field label="Run B">
          <Select value={b} onChange={(e) => setB(e.target.value)}>
            <option value="">Choose…</option>
            {list.map((r) => (
              <option key={r.id} value={r.id}>{label(r)}</option>
            ))}
          </Select>
        </Field>
      </div>
      {A && B && (
        <>
          {differences.length > 0 ? (
            <Callout tone={differences.length > 1 ? "warn" : "info"} title={differences.length > 1 ? "More than one variable differs" : "One variable differs"}>
              {differences.join(" · ")}
            </Callout>
          ) : (
            <Callout tone="info" title="Identical plans">Differences reflect run-to-run variance.</Callout>
          )}
          <Card>
            <CardHeader title="Median total response time" description="ms" />
            <CardBody>
              <SimpleBars data={chart} x="protocol" series={[{ key: "A", label: "Run A", color: "var(--accent)" }, { key: "B", label: "Run B", color: "var(--info)" }]} yUnit=" ms" label="Median comparison between runs" />
            </CardBody>
          </Card>
          <Card>
            <Table>
              <THead>
                <TR>
                  <TH>Protocol</TH>
                  <TH className="text-right">A median</TH>
                  <TH className="text-right">B median</TH>
                  <TH className="text-right">A p95</TH>
                  <TH className="text-right">B p95</TH>
                  <TH className="text-right">A n</TH>
                  <TH className="text-right">B n</TH>
                </TR>
              </THead>
              <TBody>
                {protos.map((p) => {
                  const pa = A.protocols.find((x) => x.protocol === p);
                  const pb = B.protocols.find((x) => x.protocol === p);
                  return (
                    <TR key={p}>
                      <TD style={{ color: protoColor(p) }}>{protoLabel(p)}</TD>
                      <TD className="text-right font-mono text-xs"><Val v={fmtMs(pa?.total.median)} compact /></TD>
                      <TD className="text-right font-mono text-xs"><Val v={fmtMs(pb?.total.median)} compact /></TD>
                      <TD className="text-right font-mono text-xs"><Val v={pa && pa.total.n >= 10 ? fmtMs(pa.total.p95) : null} compact /></TD>
                      <TD className="text-right font-mono text-xs"><Val v={pb && pb.total.n >= 10 ? fmtMs(pb.total.p95) : null} compact /></TD>
                      <TD className="text-right font-mono text-xs">{pa?.samples ?? "—"}</TD>
                      <TD className="text-right font-mono text-xs">{pb?.samples ?? "—"}</TD>
                    </TR>
                  );
                })}
              </TBody>
            </Table>
          </Card>
        </>
      )}
    </div>
  );
}
