import type { Metadata } from "next";
import { PageHeader, Section } from "@/components/px/page-header";
import { Card } from "@/components/ui/card";
import { Code, Callout } from "@/components/ui/misc";
import { Table, THead, TBody, TR, TH, TD } from "@/components/ui/table";

export const metadata: Metadata = { title: "CLI Documentation" };

const benchFlags: [string, string][] = [
  ["--target URL", "Controlled endpoint URL (e.g. https://10.77.2.2:8443). Hosts that resolve to public addresses are refused: external sites are not load-testing targets."],
  ["--protocol h1|h2|h3", "Protocol to measure. HTTP/3 always uses real QUIC over UDP; fallback is reported, never relabelled."],
  ["--requests N", "Measured requests (1–1000)."],
  ["--concurrency C", "Requests in flight (1–64)."],
  ["--payload BYTES", "Deterministic response size requested from /payload?bytes=N (up to 50 MiB)."],
  ["--warmup W", "Warm-up requests excluded from statistics (0–50)."],
  ["--reuse", "Reuse connections between requests."],
  ["--ca PEM", "Trust this laboratory CA explicitly (no system trust store changes, no skipped verification)."],
  ["--server-name NAME", "TLS server name to verify against."],
  ["--jsonl", "Emit one JSON object per line (sample …, then summary)."],
];

export default function Page() {
  return (
    <>
      <PageHeader
        eyebrow="Research and resources"
        title="CLI Documentation"
        description="The protocolx command-line tool shares its measurement code with the API and is the instrumented client inside the laboratory."
      />
      <Section title="Commands">
        <Card>
          <Table>
            <THead>
              <TR>
                <TH>Command</TH>
                <TH>Purpose</TH>
              </TR>
            </THead>
            <TBody>
              {[
                ["protocolx scan", "Low-impact transport assessment of a website (same checks as the Website Protocol Scanner)."],
                ["protocolx bench", "Measure HTTP/1.1, HTTP/2 or HTTP/3 against a laboratory endpoint."],
                ["protocolx handshake", "Capture a handshake session as normalised protocol events."],
                ["protocolx migrate", "QUIC connection migration between two local addresses (--mode quic), or the TCP comparison (--mode tcp)."],
                ["protocolx ech", "Run an ECH laboratory mode locally (conventional, ech, encrypted-dns, ech-encrypted-dns)."],
                ["protocolx version", "Print the version."],
              ].map(([c, d]) => (
                <TR key={c}>
                  <TD className="whitespace-nowrap font-mono text-xs">{c}</TD>
                  <TD className="text-sm text-fg-muted">{d}</TD>
                </TR>
              ))}
            </TBody>
          </Table>
        </Card>
        <p className="mt-2 text-xs text-fg-muted">Run <span className="font-mono">protocolx &lt;command&gt; -h</span> for every flag.</p>
      </Section>
      <Section title="protocolx bench">
        <Code>{`protocolx bench --target https://10.77.2.2:8443 --protocol h3 \\
  --requests 200 --concurrency 4 --payload 65536 --warmup 10 --reuse \\
  --ca /data/lab-ca.pem --server-name lab.protocolx.test --jsonl`}</Code>
        <Card className="mt-3">
          <Table>
            <TBody>
              {benchFlags.map(([f, d]) => (
                <TR key={f}>
                  <TD className="whitespace-nowrap font-mono text-xs">{f}</TD>
                  <TD className="text-sm text-fg-muted">{d}</TD>
                </TR>
              ))}
            </TBody>
          </Table>
        </Card>
        <p className="mb-2 mt-4 text-xs font-medium text-fg-muted">JSONL output</p>
        <Code>{`{"type":"sample","i":0,"t":12.3,"protocol":"h3","negotiated":"HTTP/3.0","ok":true,"connectMs":1.2,"tlsMs":0.9,"ttfbMs":3.1,"totalMs":4.0,"bytes":1024,"reused":false,"error":""}
{"type":"summary","result":{ ...per-protocol statistics... }}`}</Code>
        <p className="mt-2 text-xs text-fg-muted"><span className="font-mono">null</span> means the value was not observable — never zero.</p>
      </Section>
      <Section title="protocolx handshake">
        <Code>{`protocolx handshake --mode h3 --target https://10.77.2.2:8443 \\
  --ca /data/lab-ca.pem --server-name lab.protocolx.test --jsonl`}</Code>
        <p className="mt-2 text-sm text-fg-muted">
          Modes: <span className="font-mono text-xs">tcp-tls12, tcp-tls13, h2-tls13, h3, tls13-resumed, h3-resumed, pq-hybrid, classical</span>. Output: a single{" "}
          <span className="font-mono text-xs">{`{"type":"session","session":{…}}`}</span> line holding every normalised protocol event. Run from the CLI, the capture is client-side only.
        </p>
      </Section>
      <Section title="protocolx-testserver">
        <Code>{`protocolx-testserver --addr :8443 --cert lab.pem --key lab-key.pem [--qlog-dir /data/qlog] [--ech-public-name public.protocolx.test]
protocolx-testserver --addr 127.0.0.1:8443 --cert-dir .data/certs   # create or reuse a local lab CA`}</Code>
        <p className="mt-2 text-sm text-fg-muted">
          Serves HTTP/1.1 and HTTP/2 on TCP and HTTP/3 on UDP from the same handler. Paths: <span className="font-mono text-xs">/payload?bytes=N</span>,{" "}
          <span className="font-mono text-xs">/health</span>, <span className="font-mono text-xs">/echo-proto</span>. A QUIC migration endpoint listens on port + 1. It prints a line containing <span className="font-mono text-xs">listening</span> when ready.
        </p>
      </Section>
      <Callout tone="info" title="Safety">
        <span className="font-mono">scan</span> applies the same SSRF safeguards as the API. <span className="font-mono">bench</span>,{" "}
        <span className="font-mono">handshake</span> and <span className="font-mono">migrate</span> only accept loopback or private-network endpoints, such
        as the ProtocolX laboratory or a test server you run yourself.
      </Callout>
    </>
  );
}
