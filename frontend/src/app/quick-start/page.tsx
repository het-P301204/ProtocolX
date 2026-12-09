import type { Metadata } from "next";
import Link from "next/link";
import { PageHeader, Section } from "@/components/px/page-header";
import { Card, CardBody, CardHeader } from "@/components/ui/card";
import { Code, Callout } from "@/components/ui/misc";
import { Table, THead, TBody, TR, TH, TD } from "@/components/ui/table";

export const metadata: Metadata = { title: "Quick Start" };

export default function Page() {
  return (
    <>
      <PageHeader
        eyebrow="Overview"
        title="Quick Start"
        description="ProtocolX is self-hosted with Docker. Pick the profile that matches what your machine can do, start it, and run your first measurement."
      />
      <Section title="1 · Choose a deployment profile">
        <Card>
          <Table>
            <THead>
              <TR>
                <TH>Profile</TH>
                <TH>What you get</TH>
                <TH>Needs</TH>
              </TR>
            </THead>
            <TBody>
              <TR>
                <TD className="font-medium">A · Core</TD>
                <TD className="text-sm text-fg-muted">Frontend, API, database, scanner and inspectors, loopback benchmarks and handshake captures, reports.</TD>
                <TD className="text-sm text-fg-muted">Docker. No extra privileges. Works on Docker Desktop (macOS, Windows/WSL2).</TD>
              </TR>
              <TR>
                <TD className="font-medium">B · Full Laboratory</TD>
                <TD className="text-sm text-fg-muted">Everything in Core plus netns/netem network simulation, packet capture, ECH and encrypted-DNS lab, migration and congestion labs.</TD>
                <TD className="text-sm text-fg-muted">Linux host (or Linux VM). The lab worker container gets NET_ADMIN, NET_RAW and SYS_ADMIN only.</TD>
              </TR>
              <TR>
                <TD className="font-medium">C · Restricted demo</TD>
                <TD className="text-sm text-fg-muted">Educational views, labelled prerecorded captures, read-only sample results, fixed scanner targets, strict rate limits.</TD>
                <TD className="text-sm text-fg-muted">Docker. Never deployed publicly automatically.</TD>
              </TR>
            </TBody>
          </Table>
        </Card>
      </Section>
      <Section title="2 · Start it">
        <div className="grid gap-4 lg:grid-cols-3">
          <Card>
            <CardHeader title="Core" />
            <CardBody>
              <Code>{`git clone <your-fork>/ProtocolX.git
cd ProtocolX
docker compose --profile core up -d`}</Code>
            </CardBody>
          </Card>
          <Card>
            <CardHeader title="Full Laboratory (Linux)" />
            <CardBody>
              <Code>{`docker compose --profile lab up -d`}</Code>
            </CardBody>
          </Card>
          <Card>
            <CardHeader title="Demo" />
            <CardBody>
              <Code>{`docker compose --profile demo up -d`}</Code>
            </CardBody>
          </Card>
        </div>
        <p className="mt-3 text-sm text-fg-muted">
          Then open <span className="font-mono">http://localhost:3000</span> and check the <Link href="/capabilities" className="text-accent hover:underline">Capability Centre</Link>.
        </p>
      </Section>
      <Section title="3 · Frontend development">
        <Code>{`cd frontend
npm ci
PX_API_INTERNAL_URL=http://localhost:8080 npm run dev`}</Code>
        <p className="mt-2 text-xs text-fg-muted">
          The frontend proxies <span className="font-mono">/api/*</span> to <span className="font-mono">PX_API_INTERNAL_URL</span>. Set <span className="font-mono">NEXT_PUBLIC_API_URL</span> to call the API directly instead.
        </p>
      </Section>
      <Section title="4 · First experiments">
        <ol className="list-decimal space-y-2 pl-5 text-sm text-fg-muted">
          <li><Link href="/inspect/scanner" className="text-accent hover:underline">Assess a public website</Link> and read why HTTP/3 was or was not negotiated.</li>
          <li><Link href="/labs/handshakes" className="text-accent hover:underline">Capture a TCP+TLS 1.3 session and an HTTP/3 session</Link>, then compare them side by side.</li>
          <li><Link href="/labs/benchmark" className="text-accent hover:underline">Benchmark HTTP/1.1 vs HTTP/2 vs HTTP/3</Link> on loopback, then under a lossy profile in the Full Laboratory.</li>
          <li><Link href="/labs/ech" className="text-accent hover:underline">Run all four ECH modes</Link> and compare what the network observer sees.</li>
        </ol>
      </Section>
      <Callout tone="info" title="Windows">
        Use Docker Desktop with the WSL2 backend for Core. If netns, netem or packet capture show as unavailable, run the Full Laboratory inside a Linux VM
        (for example an Ubuntu VM with Docker Engine) — ProtocolX will not fake those measurements.
      </Callout>
    </>
  );
}
