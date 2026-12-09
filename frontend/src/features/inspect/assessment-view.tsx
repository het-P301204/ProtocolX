"use client";

import * as React from "react";
import Link from "next/link";
import { Download } from "lucide-react";
import type { Assessment } from "@/lib/types";
import { exportUrls } from "@/lib/api";
import { fmtDate, fmtMs } from "@/lib/format";
import { Card, CardBody, CardHeader } from "@/components/ui/card";
import { buttonVariants } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { Callout, KV } from "@/components/ui/misc";
import { Table, THead, TBody, TR, TH, TD } from "@/components/ui/table";
import { Val, Bool } from "@/components/px/value";
import { ScoreCard, HTTP3Ladder, ProbeTable, FindingsList, TLSSummary, CertificateChain, CertificateDetail } from "@/components/px/assessment";

export function AssessmentView({ a }: { a: Assessment }) {
  const [cert, setCert] = React.useState(0);
  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="break-all font-mono text-base font-semibold text-fg">{a.host}</h2>
          <p className="text-xs text-fg-muted">
            {fmtDate(a.startedAt)} · {fmtMs(a.durationMs)} · scanner {a.scannerVersion} · id <span className="font-mono">{a.id.slice(0, 8)}</span>
          </p>
        </div>
        <div className="flex flex-wrap gap-2">
          {(["json", "markdown", "csv", "risklattice"] as const).map((f) => (
            <a key={f} className={buttonVariants({ size: "sm" })} href={exportUrls.assessment(a.id, f)} download>
              <Download /> {f === "risklattice" ? "RiskLattice JSON" : f.toUpperCase()}
            </a>
          ))}
        </div>
      </div>

      <div className="grid gap-3 lg:grid-cols-3">
        <ScoreCard title="Score A — Transport Security" description="TLS, certificates, crypto, HTTPS enforcement" score={a.scores.transportSecurity} />
        <ScoreCard title="Score B — Protocol Modernisation" description="HTTP/2, HTTP/3, modern TLS, hybrid PQ" score={a.scores.modernisation} />
        <ScoreCard title="Score C — Network Privacy" description="ECH, DNS transport, TLS privacy" score={a.scores.privacy} />
      </div>

      <Card>
        <CardHeader title="HTTP protocol support" description={a.altSvc ? `Alt-Svc: ${a.altSvc}` : "No Alt-Svc header observed"} />
        <CardBody className="space-y-4">
          <HTTP3Ladder probe={a.http.h3} />
          <ProbeTable h1={a.http.h1} h2={a.http.h2} h3={a.http.h3} />
        </CardBody>
      </Card>

      <div className="grid gap-4 lg:grid-cols-2">
        <Card>
          <CardHeader title="TLS" actions={<Link href="/inspect/tls" className="text-xs text-accent hover:underline">TLS Inspector</Link>} />
          <CardBody>{a.tls ? <TLSSummary tls={a.tls} /> : <p className="text-sm text-fg-muted">No TLS connection could be established.</p>}</CardBody>
        </Card>
        <Card>
          <CardHeader title="DNS & ECH discovery" />
          <CardBody className="space-y-4">
            <KV
              items={[
                ["A", a.dns.a.length ? <span key="a" className="font-mono text-xs">{a.dns.a.join(", ")}</span> : <Val key="a" v={null} />],
                ["AAAA", a.dns.aaaa.length ? <span key="aaaa" className="font-mono text-xs">{a.dns.aaaa.join(", ")}</span> : <Val key="aaaa" v={null} />],
                ["CNAME", <Val key="c" v={a.dns.cname} />],
                ["Resolver", <span key="r" className="font-mono text-xs">{a.dns.resolver}</span>],
                ["Resolution", <Val key="d" v={fmtMs(a.dns.durationMs)} />],
              ]}
            />
            {a.dns.https.length > 0 && (
              <Table>
                <THead>
                  <TR>
                    <TH>HTTPS RR</TH>
                    <TH>Target</TH>
                    <TH>ALPN</TH>
                    <TH>ECH</TH>
                  </TR>
                </THead>
                <TBody>
                  {a.dns.https.map((r, i) => (
                    <TR key={i}>
                      <TD className="font-mono text-xs">{r.priority}</TD>
                      <TD className="font-mono text-xs">{r.target}</TD>
                      <TD className="font-mono text-xs">{r.alpn.join(", ") || "—"}</TD>
                      <TD>{r.hasECH ? <Badge tone="ok">{r.echConfigBytes ?? "?"} B</Badge> : <Badge>none</Badge>}</TD>
                    </TR>
                  ))}
                </TBody>
              </Table>
            )}
            <div className="rounded-md border border-line bg-bg-sunken p-3 text-xs">
              <div className="flex flex-wrap items-center gap-2">
                <span className="font-medium text-fg">ECH configuration:</span>
                <Badge tone={a.ech.state === "valid" ? "ok" : a.ech.state === "invalid" ? "bad" : a.ech.state === "discovered" ? "info" : "neutral"}>{a.ech.state.replace(/_/g, " ")}</Badge>
                {a.ech.publicName && <span className="font-mono text-fg-muted">public name {a.ech.publicName}</span>}
              </div>
              <p className="mt-1 text-fg-muted">{a.ech.note}</p>
              <p className="mt-1 text-fg-faint">DNS discovery is not proof that ECH is accepted in a TLS handshake.</p>
            </div>
            {a.pq && (
              <div className="rounded-md border border-line bg-bg-sunken p-3 text-xs">
                <div className="flex flex-wrap items-center gap-2">
                  <span className="font-medium text-fg">Hybrid PQ key exchange:</span>
                  <Badge tone={a.pq.state === "hybrid_confirmed" ? "ok" : a.pq.state === "classical_confirmed" ? "neutral" : "warn"}>{a.pq.state.replace(/_/g, " ")}</Badge>
                  {a.pq.negotiated && <span className="font-mono text-fg-muted">{a.pq.negotiated}</span>}
                </div>
                <p className="mt-1 text-fg-muted">{a.pq.note}</p>
              </div>
            )}
          </CardBody>
        </Card>
      </div>

      <div className="grid gap-4 lg:grid-cols-2">
        <Card>
          <CardHeader title="HTTP security headers" />
          <CardBody>
            <KV
              items={[
                [
                  "HSTS",
                  a.headers.hsts.present ? (
                    <span key="h" className="text-ok">
                      max-age={a.headers.hsts.maxAge ?? "?"}
                      {a.headers.hsts.includeSubDomains ? "; includeSubDomains" : ""}
                      {a.headers.hsts.preload ? "; preload" : ""}
                    </span>
                  ) : (
                    <span key="h" className="text-warn">absent</span>
                  ),
                ],
                ["Content-Security-Policy", <Bool key="csp" v={a.headers.csp} yes="present" no="absent" />],
                ["X-Content-Type-Options", <Bool key="xcto" v={a.headers.xContentTypeOptions} yes="present" no="absent" />],
                ["X-Frame-Options", <Bool key="xfo" v={a.headers.xFrameOptions} yes="present" no="absent" />],
                ["Referrer-Policy", <Bool key="rp" v={a.headers.referrerPolicy} yes="present" no="absent" />],
                ["Permissions-Policy", <Bool key="pp" v={a.headers.permissionsPolicy} yes="present" no="absent" />],
              ]}
            />
          </CardBody>
        </Card>
        <Card>
          <CardHeader title="Certificate chain" actions={<Link href="/inspect/certificates" className="text-xs text-accent hover:underline">Certificate Explorer</Link>} />
          <CardBody className="grid gap-4">
            {a.tls && a.tls.chain.length > 0 ? (
              <>
                <CertificateChain chain={a.tls.chain} selected={cert} onSelect={setCert} />
                {a.tls.chain[cert] && <CertificateDetail c={a.tls.chain[cert]} />}
              </>
            ) : (
              <p className="text-sm text-fg-muted">No certificate chain was observed.</p>
            )}
          </CardBody>
        </Card>
      </div>

      <Card>
        <CardHeader title={`Findings (${a.findings.length})`} />
        <CardBody>
          <FindingsList findings={a.findings} empty="No findings were raised by the checks that ran." />
        </CardBody>
      </Card>

      <Callout tone="info" title="Assessment limitations">
        <ul className="list-disc pl-4">
          {a.limitations.map((l, i) => (
            <li key={i}>{l}</li>
          ))}
          <li>A CDN may terminate the observed connection; edge configuration may differ from the origin.</li>
          <li>External assessments cannot establish complete internal compliance.</li>
        </ul>
      </Callout>
    </div>
  );
}
