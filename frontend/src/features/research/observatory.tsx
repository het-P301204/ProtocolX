"use client";

import * as React from "react";
import Link from "next/link";
import { api } from "@/lib/api";
import { useApi } from "@/lib/hooks";
import { fmtPct } from "@/lib/format";
import { Card, CardBody, CardHeader } from "@/components/ui/card";
import { Callout } from "@/components/ui/misc";
import { KPI } from "@/components/px/kpi";
import { Async, EmptyState } from "@/components/px/states";
import { SimpleBars } from "@/components/viz/charts";

export function Observatory() {
  const obs = useApi(() => api.observatory(), []);
  return (
    <div className="space-y-6">
      <Callout tone="info" title="Scope">
        These aggregates cover only the endpoints assessed by this ProtocolX deployment. They are not a measurement of the internet as a whole.
      </Callout>
      <Async state={obs}>
        {(o) =>
          o.total === 0 ? (
            <EmptyState title="No assessments to aggregate yet" action={<Link className="text-xs text-accent hover:underline" href="/inspect/scanner">Run a scan</Link>} />
          ) : (
            <>
              <div className="grid grid-cols-2 gap-3 md:grid-cols-5">
                <KPI label="Assessed endpoints" value={o.total} />
                <KPI label="HTTP/3 negotiated" value={fmtPct(o.http3Pct)} tone="accent" />
                <KPI label="TLS 1.3" value={fmtPct(o.tls13Pct)} />
                <KPI label="Hybrid PQ key exchange" value={fmtPct(o.pqPct)} />
                <KPI label="ECH configuration published" value={fmtPct(o.echPct)} tone="ok" />
              </div>
              <Card>
                <CardHeader title="Negotiated TLS versions" />
                <CardBody>
                  <SimpleBars
                    data={Object.entries(o.byVersion).map(([v, n]) => ({ version: v, endpoints: n }))}
                    x="version"
                    series={[{ key: "endpoints", label: "endpoints", color: "var(--p-tls)" }]}
                    height={240}
                    label="TLS versions across assessed endpoints"
                  />
                </CardBody>
              </Card>
            </>
          )
        }
      </Async>
    </div>
  );
}
