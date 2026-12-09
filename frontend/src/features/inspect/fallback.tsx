"use client";

import * as React from "react";
import { GitBranch, ArrowDown } from "lucide-react";
import { api } from "@/lib/api";
import { useAction } from "@/lib/hooks";
import { Card, CardBody, CardHeader } from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { Callout } from "@/components/ui/misc";
import { TargetForm } from "@/components/px/target-form";
import { ErrorState, EmptyState } from "@/components/px/states";
import { Val } from "@/components/px/value";
import { cn } from "@/lib/cn";

export function FallbackInspector() {
  const run = useAction((t: string) => api.inspectFallback(t));
  const r = run.data;
  return (
    <div className="space-y-6">
      <Card>
        <CardBody>
          <TargetForm onSubmit={(t) => run.run(t)} loading={run.loading} submitLabel="Trace negotiation" allowLab />
        </CardBody>
      </Card>
      {run.error && <ErrorState error={run.error} />}
      {r ? (
        <div className="space-y-4">
          <Card>
            <CardHeader title="Negotiation trace" description={r.summary} />
            <CardBody>
              <ol className="space-y-1">
                {r.steps.map((s, i) => (
                  <li key={i}>
                    <div
                      className={cn(
                        "rounded-md border p-3",
                        s.result === "success" ? "border-ok/40 bg-ok/5" : s.result === "fallback" ? "border-warn/40 bg-warn/5" : "border-bad/40 bg-bad/5",
                      )}
                    >
                      <div className="flex flex-wrap items-center justify-between gap-2">
                        <span className="text-sm font-medium text-fg">Step {i + 1}: attempt {s.attempted}</span>
                        <Badge tone={s.result === "success" ? "ok" : s.result === "fallback" ? "warn" : "bad"}>{s.result}</Badge>
                      </div>
                      <dl className="mt-2 grid grid-cols-2 gap-x-4 gap-y-1 text-xs sm:grid-cols-4">
                        <div><dt className="text-fg-muted">Requested</dt><dd className="font-mono">{s.requested}</dd></div>
                        <div><dt className="text-fg-muted">Offered</dt><dd className="font-mono"><Val v={s.offered} compact /></dd></div>
                        <div><dt className="text-fg-muted">Attempted</dt><dd className="font-mono">{s.attempted}</dd></div>
                        <div><dt className="text-fg-muted">Negotiated</dt><dd className="font-mono"><Val v={s.negotiated} compact /></dd></div>
                      </dl>
                      {s.reason && <p className="mt-2 text-xs text-fg-muted">Reason: {s.reason}</p>}
                      <p className="mt-1 font-mono text-[11px] text-fg-faint">{s.evidence}</p>
                    </div>
                    {i < r.steps.length - 1 && (
                      <div className="flex justify-center py-1 text-fg-faint">
                        <ArrowDown className="size-4" />
                      </div>
                    )}
                  </li>
                ))}
              </ol>
            </CardBody>
          </Card>
          {r.troubleshooting.length > 0 && (
            <Card>
              <CardHeader title="Recommended troubleshooting" />
              <CardBody>
                <ul className="list-disc space-y-1 pl-4 text-sm text-fg-muted">
                  {r.troubleshooting.map((t, i) => (
                    <li key={i}>{t}</li>
                  ))}
                </ul>
              </CardBody>
            </Card>
          )}
          <Callout tone="info" title="Fallback is not a downgrade attack">
            Falling back from HTTP/3 to HTTP/2 when UDP is blocked is normal compatibility behaviour. ProtocolX reports observed fallback; it does not
            classify it as a vulnerability unless there is separate evidence of tampering.
          </Callout>
        </div>
      ) : (
        !run.loading && !run.error && (
          <EmptyState icon={GitBranch} title="Trace how a client negotiates with a server">
            Covers HTTP/3 advertised but unreachable, UDP failure, HTTP/3 → HTTP/2 fallback, unsupported ALPN, TLS constraints, ECH retry and QUIC version
            negotiation where observable.
          </EmptyState>
        )
      )}
    </div>
  );
}
