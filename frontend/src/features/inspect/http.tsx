"use client";

import * as React from "react";
import { Globe } from "lucide-react";
import { api } from "@/lib/api";
import { useAction } from "@/lib/hooks";
import { fmtBytes, fmtMs } from "@/lib/format";
import type { HTTPReport } from "@/lib/types";
import { Card, CardBody, CardHeader } from "@/components/ui/card";
import { Select } from "@/components/ui/form";
import { KV } from "@/components/ui/misc";
import { Badge } from "@/components/ui/badge";
import { Table, TBody, TR, TD, THead, TH } from "@/components/ui/table";
import { TargetForm } from "@/components/px/target-form";
import { ErrorState, EmptyState } from "@/components/px/states";
import { Val, Bool } from "@/components/px/value";
import { SimpleBars } from "@/components/viz/charts";

export function HTTPInspector() {
  const [method, setMethod] = React.useState<"GET" | "HEAD">("HEAD");
  const [protocol, setProtocol] = React.useState<"auto" | "h1" | "h2" | "h3">("auto");
  const run = useAction((t: string) => api.inspectHTTP(t, method, protocol));
  return (
    <div className="space-y-6">
      <Card>
        <CardBody className="space-y-2">
          <TargetForm
            onSubmit={(t) => run.run(t)}
            loading={run.loading}
            submitLabel="Inspect"
            allowLab
            extra={
              <>
                <Select aria-label="Method" value={method} onChange={(e) => setMethod(e.target.value as "GET" | "HEAD")} className="sm:w-24">
                  <option>HEAD</option>
                  <option>GET</option>
                </Select>
                <Select aria-label="Protocol" value={protocol} onChange={(e) => setProtocol(e.target.value as typeof protocol)} className="sm:w-36">
                  <option value="auto">Auto (ALPN)</option>
                  <option value="h1">Force HTTP/1.1</option>
                  <option value="h2">Force HTTP/2</option>
                  <option value="h3">Force HTTP/3</option>
                </Select>
              </>
            }
          />
          <p className="text-[11px] text-fg-faint">Bounded GET/HEAD only; responses are size-capped. Cookies, Authorization and session tokens are redacted.</p>
        </CardBody>
      </Card>
      {run.error && <ErrorState error={run.error} />}
      {run.data ? <HTTPReportView r={run.data} /> : !run.loading && !run.error && <EmptyState icon={Globe} title="Inspect a URL to see the negotiated HTTP version and timing" />}
      <HTTPComparison />
    </div>
  );
}

function HTTPReportView({ r }: { r: HTTPReport }) {
  const timing = [
    { phase: "DNS", ms: r.timing.dnsMs },
    { phase: "Connect", ms: r.timing.connectMs },
    { phase: "TLS", ms: r.timing.tlsMs },
    { phase: "TTFB", ms: r.timing.ttfbMs },
    { phase: "Total", ms: r.timing.totalMs },
  ];
  return (
    <div className="grid gap-4 lg:grid-cols-2">
      <Card>
        <CardHeader title="Response" />
        <CardBody>
          <KV
            items={[
              ["URL", <span key="u" className="break-all font-mono text-xs">{r.url}</span>],
              ["Negotiated", r.protocol ? <Badge key="p" tone="accent">{r.protocol}</Badge> : <Val key="p" v={null} />],
              ["Method", r.method],
              ["Status", <Val key="s" v={r.statusCode} />],
              ["Size", <Val key="z" v={fmtBytes(r.sizeBytes)} />],
              ["Compression", <Val key="c" v={r.compressed} />],
              ["Connection reused", <Bool key="r" v={r.reused} />],
              ["Alt-Svc", <Val key="a" v={r.altSvc} />],
            ]}
          />
          {r.redirects.length > 0 && (
            <div className="mt-4">
              <p className="mb-1 text-xs font-medium text-fg-muted">Redirects (each re-validated)</p>
              <ol className="space-y-1 text-xs">
                {r.redirects.map((x, i) => (
                  <li key={i} className="break-all font-mono text-fg-muted">
                    {x.status} {x.from} → {x.to}
                  </li>
                ))}
              </ol>
            </div>
          )}
        </CardBody>
      </Card>
      <Card>
        <CardHeader title="Timing" description="Phases not observable for this protocol are shown as —" />
        <CardBody>
          <SimpleBars data={timing} x="phase" series={[{ key: "ms", label: "ms", color: "var(--accent)" }]} height={200} yUnit=" ms" label="Request timing phases" />
          <div className="mt-2 grid grid-cols-5 gap-1 text-center font-mono text-[11px]">
            {timing.map((t) => (
              <span key={t.phase}>
                <Val v={fmtMs(t.ms)} compact />
              </span>
            ))}
          </div>
        </CardBody>
      </Card>
      <Card className="lg:col-span-2">
        <CardHeader title="Response headers" />
        <CardBody>
          <Table>
            <TBody>
              {Object.entries(r.responseHeaders).map(([k, v]) => (
                <TR key={k}>
                  <TD className="w-1/3 font-mono text-xs text-fg-muted">{k}</TD>
                  <TD className="break-all font-mono text-xs">{v}</TD>
                </TR>
              ))}
            </TBody>
          </Table>
        </CardBody>
      </Card>
    </div>
  );
}

function HTTPComparison() {
  const rows = [
    ["Connections", "Persistent connections; one request at a time per connection (pipelining unused in practice)", "One TCP connection, many multiplexed streams", "One QUIC connection, many independent streams"],
    ["Header compression", "None (text headers)", "HPACK (RFC 7541)", "QPACK (RFC 9204) — tolerates out-of-order delivery"],
    ["Transport", "TCP (+ TLS)", "TCP + TLS", "QUIC over UDP with TLS 1.3 built in"],
    ["Head-of-line blocking", "Per connection (application level)", "Transport level: one lost TCP segment stalls all streams", "Removed between streams at the transport level; a loss only stalls affected streams"],
    ["Handshake (fresh)", "TCP 1 RTT + TLS 1.3 1 RTT", "TCP 1 RTT + TLS 1.3 1 RTT", "Combined 1 RTT (plus Retry when used)"],
    ["Connection migration", "No", "No", "Yes, via connection IDs (endpoint support required)"],
  ];
  return (
    <Card>
      <CardHeader title="HTTP/1.1 vs HTTP/2 vs HTTP/3" description="Reference; use the Benchmark Lab for measured comparisons." />
      <CardBody>
        <Table>
          <THead>
            <TR>
              <TH>Property</TH>
              <TH>HTTP/1.1</TH>
              <TH>HTTP/2</TH>
              <TH>HTTP/3</TH>
            </TR>
          </THead>
          <TBody>
            {rows.map((r) => (
              <TR key={r[0]}>
                <TD className="font-medium">{r[0]}</TD>
                <TD className="text-xs text-fg-muted">{r[1]}</TD>
                <TD className="text-xs text-fg-muted">{r[2]}</TD>
                <TD className="text-xs text-fg-muted">{r[3]}</TD>
              </TR>
            ))}
          </TBody>
        </Table>
      </CardBody>
    </Card>
  );
}
