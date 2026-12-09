"use client";

import * as React from "react";
import { Download, Loader2, Radar, Filter } from "lucide-react";
import { api, exportUrls } from "@/lib/api";
import { useAction, useApi, downloadJSON } from "@/lib/hooks";
import type { HandshakeMode, HandshakeSession, ProtocolEvent } from "@/lib/types";
import { filterEvents, sortByTime } from "@/lib/events";
import { usePlayback } from "@/lib/use-playback";
import { fmtBytes, fmtDate, fmtMs, protoLabel } from "@/lib/format";
import { protoColor } from "@/lib/protocols";
import { Card, CardBody, CardHeader } from "@/components/ui/card";
import { Button, buttonVariants } from "@/components/ui/button";
import { Select, Field, Input } from "@/components/ui/form";
import { Tabs } from "@/components/ui/tabs";
import { Callout } from "@/components/ui/misc";
import { Badge } from "@/components/ui/badge";
import { Table, THead, TBody, TR, TH, TD } from "@/components/ui/table";
import { ErrorState, EmptyState } from "@/components/px/states";
import { Val, Bool } from "@/components/px/value";
import { EvidenceBadge, visibilityMeta } from "@/components/px/badges";
import { DataTable, columnHelper } from "@/components/px/data-table";
import {
  SequenceDiagram,
  PacketFlow,
  EventTimeline,
  ConnectionStateView,
  StreamView,
  EventDetail,
} from "@/components/viz/handshake-views";
import { PlaybackControls } from "@/components/viz/playback-controls";
import type { Visibility } from "@/lib/types";

export const HANDSHAKE_MODES: { value: HandshakeMode; label: string; desc: string }[] = [
  { value: "tcp-tls12", label: "TCP + TLS 1.2", desc: "Three-way handshake, then a two round-trip TLS 1.2 handshake." },
  { value: "tcp-tls13", label: "TCP + TLS 1.3", desc: "Three-way handshake, then a one round-trip TLS 1.3 handshake." },
  { value: "h2-tls13", label: "HTTP/2 over TLS 1.3", desc: "ALPN h2, SETTINGS exchange and first request." },
  { value: "h3", label: "HTTP/3 over QUIC", desc: "QUIC Initial/Handshake packets carry TLS 1.3; transport and crypto handshakes combined." },
  { value: "tls13-resumed", label: "TLS 1.3 resumed", desc: "PSK resumption using a ticket from an earlier connection." },
  { value: "h3-resumed", label: "HTTP/3 resumed", desc: "QUIC with session resumption (0-RTT only where the server accepts it)." },
  { value: "pq-hybrid", label: "Hybrid PQ key exchange", desc: "TLS 1.3 offering X25519MLKEM768; larger ClientHello key share." },
  { value: "classical", label: "Classical key exchange", desc: "TLS 1.3 restricted to X25519 for comparison." },
];

const modeLabel = (m: string) => HANDSHAKE_MODES.find((x) => x.value === m)?.label ?? m;

type View = "sequence" | "flow" | "timeline" | "table" | "state" | "streams";

const col = columnHelper<ProtocolEvent>();
const eventColumns = [
  col.accessor("t", { header: "t (ms)", cell: (c) => <span className="font-mono text-xs">{c.getValue().toFixed(3)}</span> }),
  col.accessor("protocol", {
    header: "Protocol",
    cell: (c) => <span style={{ color: protoColor(c.getValue()) }}>{protoLabel(c.getValue())}</span>,
  }),
  col.accessor("type", { header: "Event", cell: (c) => <span className="font-mono text-xs">{c.getValue()}</span> }),
  col.accessor("direction", {
    header: "Dir",
    cell: (c) => (c.getValue() === "client_to_server" ? "C → S" : c.getValue() === "server_to_client" ? "S → C" : "local"),
  }),
  col.accessor((r) => r.packetType ?? null, { id: "packetType", header: "Packet", cell: (c) => <Val v={c.getValue()} compact /> }),
  col.accessor((r) => r.packetNumber ?? null, { id: "pn", header: "PN", cell: (c) => <Val v={c.getValue()} compact /> }),
  col.accessor((r) => r.streamId ?? null, { id: "stream", header: "Stream", cell: (c) => <Val v={c.getValue()} compact /> }),
  col.accessor((r) => r.size ?? null, { id: "size", header: "Size", cell: (c) => <Val v={fmtBytes(c.getValue())} compact /> }),
  col.accessor("evidence", { header: "Evidence", cell: (c) => <EvidenceBadge evidence={c.getValue()} /> }),
];

export function HandshakeLab() {
  const [tab, setTab] = React.useState<"inspect" | "compare">("inspect");
  const sessions = useApi(() => api.sessions(), []);
  const capture = useAction((mode: HandshakeMode) => api.captureHandshake(mode));
  const [mode, setMode] = React.useState<HandshakeMode>("h3");
  const [selected, setSelected] = React.useState<HandshakeSession | null>(null);
  const loadOne = useAction((id: string) => api.session(id));

  const current = selected ?? capture.data ?? null;

  const onCapture = async () => {
    const s = await capture.run(mode);
    if (s) {
      setSelected(s);
      sessions.reload();
    }
  };

  return (
    <div className="space-y-6">
      <Tabs
        value={tab}
        onChange={setTab}
        items={[
          { value: "inspect", label: "Capture & replay" },
          { value: "compare", label: "Side-by-side comparison" },
        ]}
        ariaLabel="Visualizer mode"
      />

      {tab === "inspect" ? (
        <>
          <div className="grid gap-4 lg:grid-cols-[minmax(0,1fr)_320px]">
            <Card>
              <CardHeader
                title="Capture a controlled session"
                description="Runs a real connection against the laboratory test server and records qlog, endpoint telemetry and (in the Full Laboratory) a packet capture."
              />
              <CardBody className="grid gap-4 sm:grid-cols-[1fr_auto] sm:items-end">
                <Field label="Handshake scenario" htmlFor="hs-mode" hint={HANDSHAKE_MODES.find((m) => m.value === mode)?.desc}>
                  <Select id="hs-mode" value={mode} onChange={(e) => setMode(e.target.value as HandshakeMode)}>
                    {HANDSHAKE_MODES.map((m) => (
                      <option key={m.value} value={m.value}>
                        {m.label}
                      </option>
                    ))}
                  </Select>
                </Field>
                <Button variant="primary" onClick={onCapture} disabled={capture.loading}>
                  {capture.loading ? <Loader2 className="animate-spin" /> : <Radar />}
                  Capture session
                </Button>
                {capture.error && (
                  <div className="sm:col-span-2">
                    <ErrorState error={capture.error} compact />
                  </div>
                )}
              </CardBody>
            </Card>
            <Card>
              <CardHeader title="Recorded sessions" description="Stored captures from this deployment." />
              <CardBody className="max-h-56 overflow-y-auto p-2">
                {sessions.error ? (
                  <ErrorState error={sessions.error} compact />
                ) : sessions.loading && !sessions.data ? (
                  <p className="p-2 text-xs text-fg-muted">Loading…</p>
                ) : !sessions.data || sessions.data.length === 0 ? (
                  <p className="p-2 text-xs text-fg-muted">No sessions recorded yet.</p>
                ) : (
                  <ul>
                    {sessions.data.map((s) => (
                      <li key={s.id}>
                        <button
                          className="flex w-full items-center justify-between gap-2 rounded px-2 py-1.5 text-left text-xs hover:bg-panel-2"
                          onClick={async () => {
                            const full = s.events?.length ? s : await loadOne.run(s.id);
                            if (full) setSelected(full);
                          }}
                        >
                          <span className="truncate text-fg">{modeLabel(s.mode)}</span>
                          <span className="shrink-0 text-fg-faint">{fmtDate(s.createdAt)}</span>
                        </button>
                      </li>
                    ))}
                  </ul>
                )}
              </CardBody>
            </Card>
          </div>
          {current ? (
            <SessionInspector session={current} />
          ) : (
            <EmptyState icon={Radar} title="No session loaded">
              Capture a session or choose a recorded one. Every arrow in the visualiser comes from a recorded event; nothing is
              animated from theory.
            </EmptyState>
          )}
        </>
      ) : (
        <CompareSessions sessions={sessions.data ?? []} loadError={sessions.error} />
      )}
    </div>
  );
}

function SessionInspector({ session }: { session: HandshakeSession }) {
  const [view, setView] = React.useState<View>("sequence");
  const [protoFilter, setProtoFilter] = React.useState<Set<string>>(new Set());
  const [text, setText] = React.useState("");
  const [timeScaled, setTimeScaled] = React.useState(false);
  const sorted = React.useMemo(() => sortByTime(session.events), [session.events]);
  const events = React.useMemo(() => filterEvents(sorted, { protocols: protoFilter, text }), [sorted, protoFilter, text]);
  const times = React.useMemo(() => events.map((e) => e.t), [events]);
  const pb = usePlayback(times);
  const protocols = React.useMemo(() => [...new Set(sorted.map((e) => e.protocol))], [sorted]);
  const visibilities = React.useMemo(() => [...new Set(sorted.map((e) => e.visibility))] as Visibility[], [sorted]);
  const s = session.summary;
  const illustrated = sorted.some((e) => e.evidence === "illustrated");
  const prerecorded = session.sources.includes("prerecorded");

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-base font-semibold text-fg">{modeLabel(session.mode)}</h2>
          <p className="text-xs text-fg-muted">
            {fmtDate(session.createdAt)} · observation point: <span className="font-mono">{s.observationPoint}</span>
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          {session.sources.map((src) => (
            <EvidenceBadge key={src} evidence={src} />
          ))}
          <a className={buttonVariants({ size: "sm" })} href={exportUrls.sessionTrace(session.id)} download>
            <Download /> Raw trace
          </a>
          <Button size="sm" onClick={() => downloadJSON(`protocolx-session-${session.id}.json`, session)}>
            <Download /> Session JSON
          </Button>
        </div>
      </div>

      {(illustrated || prerecorded) && (
        <Callout tone="warn" title={prerecorded ? "Prerecorded capture" : "Contains illustrated events"}>
          {prerecorded
            ? "This session was recorded in an earlier laboratory run and is replayed here."
            : "Dashed events were added for explanation and were not observed."}
        </Callout>
      )}

      <div className="grid grid-cols-2 gap-2 sm:grid-cols-4 xl:grid-cols-8">
        <Mini label="Total" v={fmtMs(s.totalMs)} />
        <Mini label="Flights" v={s.flights} />
        <Mini label="Packets" v={s.packets} />
        <Mini label="Bytes" v={fmtBytes(s.bytes)} />
        <Mini label="Protocol" v={s.negotiatedProtocol} />
        <Mini label="TLS" v={s.tlsVersion} />
        <Mini label="Group" v={s.group} />
        <Mini label="1st response" v={fmtMs(s.timeToFirstResponseMs)} />
      </div>

      <Card>
        <CardHeader
          title="Replay"
          actions={
            <Tabs
              size="sm"
              value={view}
              onChange={setView}
              ariaLabel="Visual mode"
              items={[
                { value: "sequence", label: "Sequence" },
                { value: "flow", label: "Packet flow" },
                { value: "timeline", label: "Timeline" },
                { value: "table", label: "Event table" },
                { value: "state", label: "Connection state" },
                { value: "streams", label: "Streams" },
              ]}
            />
          }
        />
        <CardBody className="space-y-4">
          <PlaybackControls pb={pb} total={events.length} times={times} />
          <div className="flex flex-wrap items-center gap-2">
            <Filter className="size-4 text-fg-faint" aria-hidden />
            {protocols.map((p) => {
              const on = protoFilter.size === 0 || protoFilter.has(p);
              return (
                <button
                  key={p}
                  aria-pressed={protoFilter.has(p)}
                  onClick={() => {
                    const n = new Set(protoFilter);
                    if (n.has(p)) n.delete(p);
                    else n.add(p);
                    setProtoFilter(n);
                  }}
                  className="rounded border px-2 py-0.5 text-xs"
                  style={{ borderColor: on ? protoColor(p) : "var(--line)", color: on ? protoColor(p) : "var(--fg-faint)" }}
                >
                  {protoLabel(p)}
                </button>
              );
            })}
            <Input value={text} onChange={(e) => setText(e.target.value)} placeholder="Filter events…" className="h-8 w-44 text-xs" aria-label="Filter events by text" />
            {view === "sequence" && (
              <label className="ml-auto flex items-center gap-1.5 text-xs text-fg-muted">
                <input type="checkbox" checked={timeScaled} onChange={(e) => setTimeScaled(e.target.checked)} /> Zoom: time-scaled
              </label>
            )}
          </div>
          <div className="grid gap-4 xl:grid-cols-[minmax(0,1fr)_300px]">
            <div className="min-w-0">
              {events.length === 0 ? (
                <p className="text-sm text-fg-muted">No events match the filter.</p>
              ) : view === "sequence" ? (
                <SequenceDiagram events={events} cursor={pb.cursor} onSelect={pb.seek} timeScaled={timeScaled} />
              ) : view === "flow" ? (
                <PacketFlow events={events} cursor={pb.cursor} speed={pb.speed} />
              ) : view === "timeline" ? (
                <EventTimeline events={events} cursor={pb.cursor} onSeek={pb.seek} />
              ) : view === "table" ? (
                <DataTable
                  data={events}
                  columns={eventColumns}
                  maxHeight={460}
                  dense
                  getRowId={(r) => r.id}
                  onRowClick={(r) => pb.seek(events.indexOf(r))}
                />
              ) : view === "state" ? (
                <ConnectionStateView events={events} cursor={pb.cursor} />
              ) : (
                <StreamView events={events} cursor={pb.cursor} />
              )}
              <p className="mt-2 text-[11px] text-fg-faint">
                Playback is time-dilated for readability; event order and recorded timestamps are unchanged.
              </p>
            </div>
            <div className="rounded-md border border-line bg-bg-sunken p-3">
              <p className="mb-2 text-xs font-semibold text-fg">Event detail</p>
              <EventDetail e={events[pb.cursor]} />
            </div>
          </div>
        </CardBody>
      </Card>

      <div className="grid gap-4 lg:grid-cols-2">
        <Card>
          <CardHeader title="Visibility legend" description="Who could see each event." />
          <CardBody>
            <ul className="space-y-2 text-xs">
              {(Object.keys(visibilityMeta) as Visibility[]).map((v) => {
                const m = visibilityMeta[v];
                const Icon = m.icon;
                return (
                  <li key={v} className={visibilities.includes(v) ? "text-fg" : "text-fg-faint"}>
                    <Icon className="mr-1.5 inline size-3.5" aria-hidden />
                    <span className="font-medium">{m.label}</span> — {m.desc}
                    {visibilities.includes(v) ? "" : " (none in this session)"}
                  </li>
                );
              })}
            </ul>
            <p className="mt-3 text-[11px] text-fg-faint">
              Encrypted application payloads are never shown as readable to a passive observer. Decrypted views only exist for
              laboratory sessions whose secrets ProtocolX generated.
            </p>
          </CardBody>
        </Card>
        <Card>
          <CardHeader title="Session notes" />
          <CardBody>
            {session.notes.length === 0 ? (
              <p className="text-xs text-fg-muted">No notes.</p>
            ) : (
              <ul className="list-disc space-y-1 pl-4 text-xs text-fg-muted">
                {session.notes.map((n, i) => (
                  <li key={i}>{n}</li>
                ))}
              </ul>
            )}
          </CardBody>
        </Card>
      </div>
    </div>
  );
}

function Mini({ label, v }: { label: string; v: React.ReactNode | null }) {
  return (
    <div className="rounded-md border border-line bg-panel px-3 py-2">
      <p className="text-[11px] text-fg-muted">{label}</p>
      <p className="truncate font-mono text-sm text-fg">
        <Val v={v} compact />
      </p>
    </div>
  );
}

function CompareSessions({ sessions, loadError }: { sessions: HandshakeSession[]; loadError: ReturnType<typeof useApi>["error"] }) {
  const [a, setA] = React.useState<string>("");
  const [b, setB] = React.useState<string>("");
  const loadA = useApi(a ? () => api.session(a) : null, [a]);
  const loadB = useApi(b ? () => api.session(b) : null, [b]);

  if (loadError) return <ErrorState error={loadError} />;
  if (sessions.length < 2)
    return (
      <EmptyState title="At least two recorded sessions are needed">
        Capture, for example, <em>TCP + TLS 1.3</em> and <em>HTTP/3 over QUIC</em> under the same network profile, then compare them here.
      </EmptyState>
    );

  const A = loadA.data;
  const B = loadB.data;
  const rows: [string, (s: HandshakeSession) => React.ReactNode][] = [
    ["Connection establishment", (s) => fmtMs(s.summary.totalMs)],
    ["Handshake flights", (s) => s.summary.flights],
    ["Observed packets", (s) => s.summary.packets],
    ["Bytes transmitted", (s) => fmtBytes(s.summary.bytes)],
    ["Negotiated protocol", (s) => s.summary.negotiatedProtocol],
    ["TLS version", (s) => s.summary.tlsVersion],
    ["Key establishment group", (s) => s.summary.group],
    ["Certificate algorithm", (s) => s.summary.certAlgorithm],
    ["Session resumed", (s) => <Bool v={s.summary.resumed} />],
    ["Time to first request", (s) => fmtMs(s.summary.timeToFirstRequestMs)],
    ["Time to first response", (s) => fmtMs(s.summary.timeToFirstResponseMs)],
    ["Observation point", (s) => <span className="font-mono text-xs">{s.summary.observationPoint}</span>],
  ];
  const differentPoints = A && B && A.summary.observationPoint !== B.summary.observationPoint;

  return (
    <div className="space-y-4">
      <div className="grid gap-3 sm:grid-cols-2">
        {[
          { v: a, set: setA, label: "Session A" },
          { v: b, set: setB, label: "Session B" },
        ].map((x) => (
          <Field key={x.label} label={x.label}>
            <Select value={x.v} onChange={(e) => x.set(e.target.value)}>
              <option value="">Choose a session…</option>
              {sessions.map((s) => (
                <option key={s.id} value={s.id}>
                  {modeLabel(s.mode)} — {fmtDate(s.createdAt)}
                </option>
              ))}
            </Select>
          </Field>
        ))}
      </div>
      {differentPoints && (
        <Callout tone="warn" title="Different observation points">
          These sessions were timed at different observation points ({A!.summary.observationPoint} vs {B!.summary.observationPoint}). Absolute
          timings are not directly comparable; compare flights and packet counts instead.
        </Callout>
      )}
      {A && B ? (
        <>
          <Card>
            <Table>
              <THead>
                <TR>
                  <TH>Metric</TH>
                  <TH>{modeLabel(A.mode)}</TH>
                  <TH>{modeLabel(B.mode)}</TH>
                </TR>
              </THead>
              <TBody>
                {rows.map(([k, f]) => (
                  <TR key={k}>
                    <TD className="text-fg-muted">{k}</TD>
                    <TD>
                      <Val v={f(A)} compact />
                    </TD>
                    <TD>
                      <Val v={f(B)} compact />
                    </TD>
                  </TR>
                ))}
              </TBody>
            </Table>
          </Card>
          <div className="grid gap-4 xl:grid-cols-2">
            {[A, B].map((s) => (
              <Card key={s.id}>
                <CardHeader title={modeLabel(s.mode)} actions={<Badge>{s.events.length} events</Badge>} />
                <CardBody>
                  <SequenceDiagram events={sortByTime(s.events)} cursor={s.events.length - 1} />
                </CardBody>
              </Card>
            ))}
          </div>
        </>
      ) : (
        (loadA.error || loadB.error) && <ErrorState error={(loadA.error ?? loadB.error)!} compact />
      )}
      <Card>
        <CardHeader title="Why QUIC and TCP-based connections behave differently" />
        <CardBody className="grid gap-4 text-sm leading-relaxed text-fg-muted md:grid-cols-2">
          <p>
            <strong className="text-fg">Combined handshake.</strong> TCP needs its own round trip before TLS can start; QUIC carries the TLS 1.3
            handshake inside its first packets, so a fresh HTTP/3 connection typically needs one round trip before the request instead of two.
          </p>
          <p>
            <strong className="text-fg">Loss and retransmission.</strong> QUIC numbers every packet uniquely and retransmits frames rather than
            bytes, so a lost packet only stalls the streams whose data it carried. TCP delivers one ordered byte stream, so a single loss stalls
            every HTTP/2 stream on the connection.
          </p>
          <p>
            <strong className="text-fg">Retry.</strong> A server may answer a QUIC Initial with a Retry to validate the client address, which adds a
            round trip. TCP has no direct equivalent; SYN cookies work differently.
          </p>
          <p>
            <strong className="text-fg">Resumption and 0-RTT.</strong> Both TLS-over-TCP and QUIC can resume with a PSK. 0-RTT data is only sent when
            the server accepts it, and it is replayable, so servers limit it to safe requests.
          </p>
        </CardBody>
      </Card>
    </div>
  );
}
