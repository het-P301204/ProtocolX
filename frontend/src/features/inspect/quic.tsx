"use client";

import * as React from "react";
import { Zap } from "lucide-react";
import { api } from "@/lib/api";
import { useAction } from "@/lib/hooks";
import { fmtMs } from "@/lib/format";
import { sortByTime } from "@/lib/events";
import type { QUICReport } from "@/lib/types";
import { Card, CardBody, CardHeader } from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { Callout, KV } from "@/components/ui/misc";
import { Table, THead, TBody, TR, TH, TD } from "@/components/ui/table";
import { TargetForm } from "@/components/px/target-form";
import { ErrorState, EmptyState } from "@/components/px/states";
import { Val } from "@/components/px/value";
import { SequenceDiagram, StreamView } from "@/components/viz/handshake-views";

const PACKET_TYPES = [
  { id: "initial", name: "Initial", header: "Long", visible: "Version, DCID, SCID, token length, (protected) packet number", note: "Payload protected with keys derived from the DCID — anyone who sees the packet can derive them, so treat Initial contents as observable (e.g. the ClientHello)." },
  { id: "0rtt", name: "0-RTT", header: "Long", visible: "Version, DCID, SCID", note: "Early data under resumption keys; replayable, used only when the server accepts it." },
  { id: "handshake", name: "Handshake", header: "Long", visible: "Version, DCID, SCID", note: "Carries the rest of the TLS handshake under handshake keys (not derivable by observers)." },
  { id: "retry", name: "Retry", header: "Long", visible: "Version, DCID, SCID, retry token, integrity tag", note: "Sent by a server to validate the client address; costs one round trip." },
  { id: "version_negotiation", name: "Version Negotiation", header: "Long (version 0)", visible: "Supported versions list", note: "Unprotected; lists versions the server supports." },
  { id: "1rtt", name: "1-RTT", header: "Short", visible: "DCID, spin bit (if enabled), protected key phase and packet number", note: "Application data; payload and most header bits are encrypted/protected." },
];

export function QUICInspector() {
  const run = useAction((t: string) => api.inspectQUIC(t));
  return (
    <div className="space-y-6">
      <Card>
        <CardBody>
          <TargetForm onSubmit={(t) => run.run(t)} loading={run.loading} submitLabel="Open QUIC connection" allowLab />
        </CardBody>
      </Card>
      {run.error && <ErrorState error={run.error} />}
      {run.data ? <QUICReportView r={run.data} /> : !run.loading && !run.error && <EmptyState icon={Zap} title="Open a real QUIC connection to inspect it" />}
      <PacketTypeReference />
    </div>
  );
}

function QUICReportView({ r }: { r: QUICReport }) {
  const events = sortByTime(r.events);
  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center gap-2">
        <Badge tone={r.negotiated ? "ok" : r.attempted ? "bad" : "neutral"}>
          {r.negotiated ? "QUIC handshake completed" : r.attempted ? "QUIC attempted, not completed" : "Not attempted"}
        </Badge>
        {r.error && <span className="text-xs text-bad">{r.error}</span>}
      </div>
      <div className="grid gap-4 lg:grid-cols-2">
        <Card>
          <CardHeader title="Connection" description="Endpoint telemetry from the ProtocolX client (not passively observable)." />
          <CardBody>
            <KV
              items={[
                ["Target", <span key="t" className="font-mono text-xs">{r.target}</span>],
                ["QUIC version", <Val key="v" v={r.version} />],
                ["ALPN", <Val key="a" v={r.alpn} />],
                ["Handshake", <Val key="h" v={fmtMs(r.handshakeMs)} />],
                ["Min RTT", <Val key="m" v={fmtMs(r.minRttMs)} />],
                ["Smoothed RTT", <Val key="s" v={fmtMs(r.smoothedRttMs)} />],
                ["Packets sent / received", <Val key="p" v={r.packetsSent !== null || r.packetsReceived !== null ? `${r.packetsSent ?? "—"} / ${r.packetsReceived ?? "—"}` : null} />],
                ["Packets lost", <Val key="l" v={r.packetsLost} />],
                ["Close reason", <Val key="c" v={r.closeReason} />],
              ]}
            />
          </CardBody>
        </Card>
        <Card>
          <CardHeader title="Server transport parameters" description="Decrypted by the client endpoint; hidden from passive observers." />
          <CardBody>
            {r.transportParameters ? (
              <Table>
                <TBody>
                  {Object.entries(r.transportParameters).map(([k, v]) => (
                    <TR key={k}>
                      <TD className="font-mono text-xs text-fg-muted">{k}</TD>
                      <TD className="font-mono text-xs">{String(v)}</TD>
                    </TR>
                  ))}
                </TBody>
              </Table>
            ) : (
              <Val v={null} />
            )}
          </CardBody>
        </Card>
      </div>
      {events.length > 0 && (
        <div className="grid gap-4 xl:grid-cols-2">
          <Card>
            <CardHeader title="qlog events" description={`${events.length} events`} />
            <CardBody>
              <SequenceDiagram events={events} cursor={events.length - 1} />
            </CardBody>
          </Card>
          <Card>
            <CardHeader title="Streams" description="Independent streams share the connection; loss on one stream does not stall the others at the transport layer." />
            <CardBody>
              <StreamView events={events} cursor={events.length - 1} />
            </CardBody>
          </Card>
        </div>
      )}
      {r.limitations.length > 0 && (
        <Callout tone="info" title="Limitations">
          <ul className="list-disc pl-4">
            {r.limitations.map((l, i) => (
              <li key={i}>{l}</li>
            ))}
          </ul>
        </Callout>
      )}
    </div>
  );
}

function PacketTypeReference() {
  return (
    <Card>
      <CardHeader title="QUIC packet explorer — what is observable" description="RFC 9000 §17. Header protection hides the packet number and some header bits even in long headers." />
      <CardBody>
        <Table>
          <THead>
            <TR>
              <TH>Packet type</TH>
              <TH>Header</TH>
              <TH>Visible to an observer</TH>
              <TH>Notes</TH>
            </TR>
          </THead>
          <TBody>
            {PACKET_TYPES.map((p) => (
              <TR key={p.id}>
                <TD className="font-medium">{p.name}</TD>
                <TD className="text-xs">{p.header}</TD>
                <TD className="text-xs text-fg-muted">{p.visible}</TD>
                <TD className="text-xs text-fg-muted">{p.note}</TD>
              </TR>
            ))}
          </TBody>
        </Table>
        <p className="mt-3 text-[11px] text-fg-faint">
          QUIC removes transport-level head-of-line blocking between independent streams; packet loss still delays the streams whose frames were in the
          lost packet and still reduces the congestion window.
        </p>
      </CardBody>
    </Card>
  );
}
