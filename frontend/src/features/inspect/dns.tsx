"use client";

import * as React from "react";
import { Server, Loader2, Search, GitCompare } from "lucide-react";
import { api } from "@/lib/api";
import { useAction, useApi } from "@/lib/hooks";
import { fmtBytes, fmtMs } from "@/lib/format";
import type { DNSTransport } from "@/lib/types";
import { Card, CardBody, CardHeader } from "@/components/ui/card";
import { Button } from "@/components/ui/button";
import { Field, Input, Select } from "@/components/ui/form";
import { Badge } from "@/components/ui/badge";
import { Callout } from "@/components/ui/misc";
import { Table, THead, TBody, TR, TH, TD } from "@/components/ui/table";
import { ErrorState, EmptyState } from "@/components/px/states";
import { Val } from "@/components/px/value";
import { SimpleBars } from "@/components/viz/charts";
import { validateTarget } from "@/components/px/target-form";

const TYPES = ["A", "AAAA", "CNAME", "MX", "NS", "TXT", "CAA", "HTTPS", "SVCB", "DS", "DNSKEY", "RRSIG"];
const TRANSPORTS: { v: DNSTransport; label: string; desc: string }[] = [
  { v: "udp", label: "UDP/53", desc: "Conventional DNS, plaintext" },
  { v: "tcp", label: "TCP/53", desc: "Conventional DNS over TCP, plaintext" },
  { v: "dot", label: "DoT", desc: "DNS over TLS, port 853 (RFC 7858)" },
  { v: "doh", label: "DoH", desc: "DNS over HTTPS (RFC 8484)" },
  { v: "doq", label: "DoQ", desc: "DNS over QUIC, port 853 (RFC 9250)" },
];

const DNSSEC_META = {
  secure: { tone: "ok", label: "Validated secure response" },
  insecure: { tone: "neutral", label: "Insecure (unsigned) response" },
  bogus: { tone: "bad", label: "Bogus — validation failed" },
  indeterminate: { tone: "warn", label: "Indeterminate validation status" },
  not_requested: { tone: "neutral", label: "DNSSEC validation not requested" },
} as const;

export function DNSCentre() {
  const resolvers = useApi(() => api.resolvers(), []);
  const [name, setName] = React.useState("cloudflare.com");
  const [type, setType] = React.useState("HTTPS");
  const [transport, setTransport] = React.useState<DNSTransport>("doh");
  const [resolverSel, setResolver] = React.useState("");
  const [nameErr, setNameErr] = React.useState<string | null>(null);
  const resolver = resolverSel || resolvers.data?.[0]?.id || "";
  const query = useAction(() => api.dnsQuery({ name, type, transport, resolver }));
  const compare = useAction(() => api.dnsCompare({ name, type, resolver }));


  const res = resolvers.data?.find((r) => r.id === resolver);
  const supports = (t: DNSTransport) => {
    if (!res) return false;
    if (t === "udp" || t === "tcp") return !!res.udp;
    return !!res[t];
  };
  const check = () => {
    const e = validateTarget(name);
    setNameErr(e);
    return !e;
  };

  return (
    <div className="space-y-6">
      {resolvers.error && <ErrorState error={resolvers.error} onRetry={resolvers.reload} />}
      <Card>
        <CardHeader title="Query" description="Bounded queries to approved resolvers only." />
        <CardBody>
          <form
            className="grid gap-3 md:grid-cols-[1fr_120px_160px_200px_auto] md:items-end"
            onSubmit={(e) => {
              e.preventDefault();
              if (check()) query.run();
            }}
          >
            <Field label="Name" htmlFor="dns-name">
              <Input id="dns-name" value={name} onChange={(e) => setName(e.target.value)} className="font-mono" spellCheck={false} />
            </Field>
            <Field label="Type" htmlFor="dns-type">
              <Select id="dns-type" value={type} onChange={(e) => setType(e.target.value)}>
                {TYPES.map((t) => (
                  <option key={t}>{t}</option>
                ))}
              </Select>
            </Field>
            <Field label="Transport" htmlFor="dns-tr">
              <Select id="dns-tr" value={transport} onChange={(e) => setTransport(e.target.value as DNSTransport)}>
                {TRANSPORTS.map((t) => (
                  <option key={t.v} value={t.v} disabled={!!res && !supports(t.v)}>
                    {t.label}
                    {res && !supports(t.v) ? " (not offered)" : ""}
                  </option>
                ))}
              </Select>
            </Field>
            <Field label="Resolver" htmlFor="dns-res">
              <Select id="dns-res" value={resolver} onChange={(e) => setResolver(e.target.value)} disabled={!resolvers.data}>
                {resolvers.data?.map((r) => (
                  <option key={r.id} value={r.id}>
                    {r.name}
                  </option>
                ))}
              </Select>
            </Field>
            <div className="flex gap-2">
              <Button type="submit" variant="primary" disabled={query.loading || !resolver}>
                {query.loading ? <Loader2 className="animate-spin" /> : <Search />} Query
              </Button>
              <Button onClick={() => check() && compare.run()} disabled={compare.loading || !resolver}>
                {compare.loading ? <Loader2 className="animate-spin" /> : <GitCompare />} Compare transports
              </Button>
            </div>
          </form>
          {nameErr && <p className="mt-2 text-xs text-bad">{nameErr}</p>}
        </CardBody>
      </Card>

      {query.error && <ErrorState error={query.error} compact />}
      {query.data && (
        <Card>
          <CardHeader
            title={`${name} ${type}`}
            description={`${query.data.transport.toUpperCase()} via ${query.data.resolver} · ${fmtMs(query.data.durationMs)} · ${fmtBytes(query.data.sizeBytes)} · rcode ${query.data.rcode}`}
            actions={
              <>
                <Badge tone={DNSSEC_META[query.data.dnssec].tone}>{DNSSEC_META[query.data.dnssec].label}</Badge>
                {query.data.ad && <Badge tone="ok">AD flag set</Badge>}
              </>
            }
          />
          <CardBody>
            {query.data.answers.length === 0 ? (
              <p className="text-sm text-fg-muted">No answers.</p>
            ) : (
              <Table>
                <THead>
                  <TR>
                    <TH>Name</TH>
                    <TH>Type</TH>
                    <TH className="text-right">TTL</TH>
                    <TH>Data</TH>
                  </TR>
                </THead>
                <TBody>
                  {query.data.answers.map((a, i) => (
                    <TR key={i}>
                      <TD className="font-mono text-xs">{a.name}</TD>
                      <TD className="font-mono text-xs">{a.type}</TD>
                      <TD className="text-right font-mono text-xs">{a.ttl}</TD>
                      <TD className="break-all font-mono text-xs">
                        {a.data}
                        {(a.type === "HTTPS" || a.type === "SVCB") && /\bech=/.test(a.data) && <Badge tone="ok" className="ml-2">ECH config</Badge>}
                      </TD>
                    </TR>
                  ))}
                </TBody>
              </Table>
            )}
            <p className="mt-3 text-[11px] text-fg-faint">
              The AD flag reflects the resolver&apos;s claim. DNSSEC records existing is not the same as a validated response. An ECH configuration in an HTTPS
              record is a discovery result, not proof that ECH is accepted in TLS.
            </p>
          </CardBody>
        </Card>
      )}

      {compare.error && <ErrorState error={compare.error} compact />}
      {compare.data && (
        <Card>
          <CardHeader title="Transport comparison" description="Single measurement per transport; includes connection setup for encrypted transports. Caching at the resolver affects results." />
          <CardBody className="grid gap-4 lg:grid-cols-2">
            <SimpleBars
              data={compare.data.results.map((r) => ({ transport: r.transport.toUpperCase(), ms: r.durationMs }))}
              x="transport"
              series={[{ key: "ms", label: "ms", color: "var(--p-dns)" }]}
              yUnit=" ms"
              height={220}
              label="DNS resolution time by transport"
            />
            <Table>
              <THead>
                <TR>
                  <TH>Transport</TH>
                  <TH className="text-right">Duration</TH>
                  <TH className="text-right">Size</TH>
                  <TH>Result</TH>
                </TR>
              </THead>
              <TBody>
                {compare.data.results.map((r) => (
                  <TR key={r.transport}>
                    <TD className="font-mono text-xs">{r.transport.toUpperCase()}</TD>
                    <TD className="text-right font-mono text-xs"><Val v={fmtMs(r.durationMs)} compact /></TD>
                    <TD className="text-right font-mono text-xs"><Val v={fmtBytes(r.sizeBytes)} compact /></TD>
                    <TD className="text-xs">{r.ok ? <span className="text-ok">ok</span> : <span className="text-bad">{r.error ?? "failed"}</span>}</TD>
                  </TR>
                ))}
              </TBody>
            </Table>
          </CardBody>
        </Card>
      )}

      {!query.data && !compare.data && !query.error && <EmptyState icon={Server} title="Run a query or compare DNS transports" />}

      <div className="grid gap-4 md:grid-cols-2">
        <Callout tone="info" title="What encrypted DNS protects">
          DoT, DoH and DoQ hide queries from on-path observers between you and the resolver. The resolver itself still sees every query, so you are moving
          trust, not removing it.
        </Callout>
        <Callout tone="info" title="DNSSEC states">
          Secure (validated chain of trust), insecure (provably unsigned), bogus (signatures fail), indeterminate (validation could not complete).
          ProtocolX relies on a validating resolver&apos;s result and says so.
        </Callout>
      </div>
    </div>
  );
}
