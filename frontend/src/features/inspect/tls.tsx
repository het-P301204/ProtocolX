"use client";

import * as React from "react";
import { Lock, Loader2, Atom } from "lucide-react";
import { api } from "@/lib/api";
import { useAction } from "@/lib/hooks";
import { Card, CardBody, CardHeader } from "@/components/ui/card";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { Callout, KV } from "@/components/ui/misc";
import { TargetForm } from "@/components/px/target-form";
import { ErrorState, EmptyState } from "@/components/px/states";
import { ConfidenceBadge } from "@/components/px/badges";
import { Val } from "@/components/px/value";
import { TLSSummary, CertificateChain, CertificateDetail } from "@/components/px/assessment";

export function TLSInspector() {
  const run = useAction((t: string) => api.inspectTLS(t));
  const pq = useAction((t: string) => api.inspectPQ(t));
  const [target, setTarget] = React.useState<string | null>(null);
  const [cert, setCert] = React.useState(0);
  return (
    <div className="space-y-6">
      <Card>
        <CardBody>
          <TargetForm
            onSubmit={(t) => {
              setTarget(t);
              setCert(0);
              pq.reset();
              run.run(t);
            }}
            loading={run.loading}
            submitLabel="Inspect TLS"
            allowLab
          />
        </CardBody>
      </Card>
      {run.error && <ErrorState error={run.error} />}
      {run.data ? (
        <div className="space-y-4">
          <Card>
            <CardHeader title="Negotiated TLS" actions={<ConfidenceBadge c={run.data.confidence} />} />
            <CardBody>
              <TLSSummary tls={run.data} />
            </CardBody>
          </Card>
          <Card>
            <CardHeader
              title="Hybrid post-quantum key establishment"
              description="Offers X25519MLKEM768, SecP256r1MLKEM768 and SecP384r1MLKEM1024 and records which group the server selects."
              actions={
                <Button size="sm" onClick={() => target && pq.run(target)} disabled={pq.loading || !target}>
                  {pq.loading ? <Loader2 className="animate-spin" /> : <Atom />} Test hybrid groups
                </Button>
              }
            />
            <CardBody>
              {pq.error && <ErrorState error={pq.error} compact />}
              {pq.data ? (
                <div className="space-y-3">
                  <Badge tone={pq.data.state === "hybrid_confirmed" ? "ok" : pq.data.state === "classical_confirmed" ? "neutral" : "warn"}>
                    {pq.data.state.replace(/_/g, " ")}
                  </Badge>
                  <KV
                    items={[
                      ["Offered groups", <span key="o" className="font-mono text-xs">{pq.data.offered.join(", ") || "—"}</span>],
                      ["Negotiated group", <Val key="n" v={pq.data.negotiated} />],
                      ["TLS version", <Val key="v" v={pq.data.tlsVersion} />],
                      ["Certificate authentication", <Val key="c" v={pq.data.certificateAlgorithm} />],
                    ]}
                  />
                  <p className="text-xs text-fg-muted">{pq.data.note}</p>
                  <p className="text-[11px] text-fg-faint">
                    Hybrid key establishment protects session keys against future quantum decryption of recorded traffic. It does not make certificate
                    authentication, the website or the whole connection &quot;quantum-safe&quot;.
                  </p>
                </div>
              ) : (
                !pq.loading && <p className="text-sm text-fg-muted">Not tested yet.</p>
              )}
            </CardBody>
          </Card>
          {run.data.chain.length > 0 && (
            <Card>
              <CardHeader title="Certificate chain" />
              <CardBody className="grid gap-4 lg:grid-cols-2">
                <CertificateChain chain={run.data.chain} selected={cert} onSelect={setCert} />
                {run.data.chain[cert] && <CertificateDetail c={run.data.chain[cert]} />}
              </CardBody>
            </Card>
          )}
          <Callout tone="info" title="How this was tested">
            Method: {run.data.method}. Cipher and group support are only reported where a handshake actually negotiated them — never inferred from
            server software banners or assumptions.
          </Callout>
        </div>
      ) : (
        !run.loading && !run.error && <EmptyState icon={Lock} title="Inspect a server's TLS configuration" />
      )}
    </div>
  );
}
