"use client";

import * as React from "react";
import { RefreshCw } from "lucide-react";
import { useSystem } from "@/components/px/system-context";
import { fmtRelative } from "@/lib/format";
import { Card, CardBody, CardHeader } from "@/components/ui/card";
import { Button } from "@/components/ui/button";
import { Callout, KV } from "@/components/ui/misc";
import { Table, THead, TBody, TR, TH, TD } from "@/components/ui/table";
import { ErrorState } from "@/components/px/states";
import { CapStatusBadge, StatusDot } from "@/components/px/badges";

const GROUPS: { title: string; ids: string[] }[] = [
  { title: "Core", ids: ["api", "database", "udp"] },
  { title: "Protocols", ids: ["http3", "quic", "ech", "pq_tls", "webtransport", "doq", "dnssec"] },
  { title: "Laboratory", ids: ["lab_worker", "netns", "netem", "pcap"] },
];

export function CapabilityCentre() {
  const sys = useSystem();
  const items = sys.caps?.items ?? [];
  const known = new Set(GROUPS.flatMap((g) => g.ids));
  const other = items.filter((i) => !known.has(i.id));
  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <KV
          items={[
            ["Profile", <span key="p" className="font-mono">{sys.caps?.profile ?? "—"}</span>],
            ["API", sys.health ? `${sys.health.version} · up ${Math.round(sys.health.uptimeSec / 60)} min` : sys.apiOnline === false ? "offline" : "checking…"],
            ["Lab worker", sys.caps ? (sys.caps.labWorker.reachable ? `${sys.caps.labWorker.workers} reachable${sys.caps.labWorker.url ? ` at ${sys.caps.labWorker.url}` : ""}` : "not reachable") : "—"],
          ]}
        />
        <Button size="sm" onClick={sys.reload}>
          <RefreshCw /> Re-check now
        </Button>
      </div>
      {sys.capsError && !sys.caps && <ErrorState error={sys.capsError} onRetry={sys.reload} />}
      {[...GROUPS, ...(other.length ? [{ title: "Other", ids: other.map((o) => o.id) }] : [])].map((g) => (
        <Card key={g.title}>
          <CardHeader title={g.title} />
          <CardBody className="p-0">
            <Table>
              <THead>
                <TR>
                  <TH>Capability</TH>
                  <TH>Status</TH>
                  <TH>What was checked</TH>
                  <TH>Requirement</TH>
                  <TH>Checked</TH>
                </TR>
              </THead>
              <TBody>
                {g.ids.map((id) => {
                  const c = items.find((i) => i.id === id);
                  return (
                    <TR key={id}>
                      <TD>
                        <span className="flex items-center gap-2">
                          <StatusDot s={c?.status ?? "unknown"} />
                          <span>{c?.name ?? id}</span>
                        </span>
                        <span className="font-mono text-[11px] text-fg-faint">{id}</span>
                      </TD>
                      <TD><CapStatusBadge s={c?.status ?? "unknown"} /></TD>
                      <TD className="max-w-md text-xs text-fg-muted">{c?.detail ?? "Not reported by the API."}</TD>
                      <TD className="max-w-xs text-xs text-fg-muted">{c?.requirement ?? "—"}</TD>
                      <TD className="whitespace-nowrap text-xs text-fg-faint">{c ? fmtRelative(c.checkedAt) : "—"}</TD>
                    </TR>
                  );
                })}
              </TBody>
            </Table>
          </CardBody>
        </Card>
      ))}
      <div className="grid gap-4 md:grid-cols-2">
        <Callout tone="info" title="Windows and macOS">
          Docker Desktop (WSL2 on Windows) runs the Core profile well. Network namespaces, tc netem and packet capture may not be exposed inside Docker
          Desktop&apos;s VM; if these show unavailable, run the Full Laboratory in a Linux VM or on native Linux. ProtocolX never substitutes simulated
          measurements for missing capabilities.
        </Callout>
        <Callout tone="info" title="Least privilege">
          Only the lab worker receives NET_ADMIN / NET_RAW (and SYS_ADMIN for namespace creation). The frontend and API run unprivileged, and no container
          has access to the Docker socket.
        </Callout>
      </div>
    </div>
  );
}
