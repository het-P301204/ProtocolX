"use client";

import * as React from "react";
import { FileBadge, Download, Check, X } from "lucide-react";
import { api } from "@/lib/api";
import { useAction, downloadJSON } from "@/lib/hooks";
import { Card, CardBody, CardHeader } from "@/components/ui/card";
import { Button } from "@/components/ui/button";
import { Table, THead, TBody, TR, TH, TD } from "@/components/ui/table";
import { TargetForm } from "@/components/px/target-form";
import { ErrorState, EmptyState } from "@/components/px/states";
import { Bool } from "@/components/px/value";
import { CertificateChain, CertificateDetail, ExpiryTimeline } from "@/components/px/assessment";

export function CertificateExplorer() {
  const run = useAction((t: string) => api.inspectCertificates(t));
  const [sel, setSel] = React.useState(0);
  const [compare, setCompare] = React.useState<number | null>(null);
  const d = run.data;
  return (
    <div className="space-y-6">
      <Card>
        <CardBody>
          <TargetForm onSubmit={(t) => { setSel(0); setCompare(null); run.run(t); }} loading={run.loading} submitLabel="Fetch chain" allowLab />
        </CardBody>
      </Card>
      {run.error && <ErrorState error={run.error} />}
      {d ? (
        <div className="space-y-4">
          <div className="flex flex-wrap items-center gap-4 text-sm">
            <span className={d.verified ? "flex items-center gap-1 text-ok" : "flex items-center gap-1 text-bad"}>
              {d.verified ? <Check className="size-4" /> : <X className="size-4" />}
              {d.verified ? "Chain verified against the scanner's trust store" : `Not verified: ${d.verifyError ?? "unknown reason"}`}
            </span>
            <span className="text-fg-muted">OCSP stapled: <Bool v={d.ocspStapled} /></span>
            <span className="text-fg-muted">SCTs observed: <span className="font-mono text-fg">{d.sctCount}</span></span>
            <Button
              size="sm"
              className="ml-auto"
              onClick={() => downloadJSON("certificate-chain.json", d.chain)}
            >
              <Download /> Export public certificate data
            </Button>
          </div>
          <div className="grid gap-4 lg:grid-cols-[minmax(0,380px)_1fr]">
            <Card>
              <CardHeader title="Chain" description="Select a certificate to inspect it." />
              <CardBody>
                <CertificateChain chain={d.chain} selected={sel} onSelect={(i) => { setSel(i); if (compare === i) setCompare(null); }} />
                <div className="mt-3">
                  <label className="text-xs text-fg-muted">
                    Compare with{" "}
                    <select className="ml-1 h-7 rounded border border-line-strong bg-bg-sunken px-1 text-xs text-fg" value={compare ?? ""} onChange={(e) => setCompare(e.target.value === "" ? null : Number(e.target.value))}>
                      <option value="">—</option>
                      {d.chain.map((c, i) => (
                        <option key={i} value={i} disabled={i === sel}>
                          #{i} {c.subject.slice(0, 40)}
                        </option>
                      ))}
                    </select>
                  </label>
                </div>
              </CardBody>
            </Card>
            <Card>
              <CardHeader title={compare === null ? "Certificate" : "Comparison"} />
              <CardBody>
                {compare === null ? (
                  d.chain[sel] && <CertificateDetail c={d.chain[sel]} />
                ) : (
                  <CompareCerts a={d.chain[sel]} b={d.chain[compare]} />
                )}
              </CardBody>
            </Card>
          </div>
          <Card>
            <CardHeader title="Expiration timeline" />
            <CardBody>
              <ExpiryTimeline chain={d.chain} />
            </CardBody>
          </Card>
          <p className="text-[11px] text-fg-faint">
            ProtocolX reports OCSP stapling and SCT presence as observed. It does not claim comprehensive revocation checking.
          </p>
        </div>
      ) : (
        !run.loading && !run.error && <EmptyState icon={FileBadge} title="Fetch a certificate chain to explore it" />
      )}
    </div>
  );
}

function CompareCerts({ a, b }: { a: import("@/lib/types").Certificate; b: import("@/lib/types").Certificate }) {
  const rows: [string, (c: typeof a) => string][] = [
    ["Subject", (c) => c.subject],
    ["Issuer", (c) => c.issuer],
    ["Valid until", (c) => c.notAfter],
    ["Public key", (c) => `${c.publicKeyAlgorithm} ${c.publicKeyBits ?? ""}`],
    ["Signature", (c) => c.signatureAlgorithm],
    ["Key usage", (c) => c.keyUsage.join(", ")],
    ["EKU", (c) => c.extKeyUsage.join(", ")],
    ["CA", (c) => (c.isCA ? "yes" : "no")],
    ["SANs", (c) => String(c.sans.length)],
  ];
  return (
    <Table>
      <THead>
        <TR>
          <TH>Attribute</TH>
          <TH>Selected</TH>
          <TH>Compared</TH>
        </TR>
      </THead>
      <TBody>
        {rows.map(([k, f]) => (
          <TR key={k}>
            <TD className="text-xs text-fg-muted">{k}</TD>
            <TD className={`break-all font-mono text-xs ${f(a) !== f(b) ? "text-accent" : ""}`}>{f(a)}</TD>
            <TD className={`break-all font-mono text-xs ${f(a) !== f(b) ? "text-accent" : ""}`}>{f(b)}</TD>
          </TR>
        ))}
      </TBody>
    </Table>
  );
}
