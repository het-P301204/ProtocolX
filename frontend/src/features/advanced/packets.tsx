"use client";

import * as React from "react";
import { useVirtualizer } from "@tanstack/react-virtual";
import { Upload, Binary, Download, Loader2, Play } from "lucide-react";
import { api, ApiError } from "@/lib/api";
import { useAction, downloadJSON } from "@/lib/hooks";
import type { CaptureSummary, PacketRow, ProtocolEvent } from "@/lib/types";
import { fmtBytes, fmtMs } from "@/lib/format";
import { protoColor } from "@/lib/protocols";
import { cn } from "@/lib/cn";
import { Card, CardBody, CardHeader } from "@/components/ui/card";
import { Button } from "@/components/ui/button";
import { Field, Input } from "@/components/ui/form";
import { Badge } from "@/components/ui/badge";
import { Callout, KV } from "@/components/ui/misc";
import { ErrorState, EmptyState } from "@/components/px/states";
import { Val } from "@/components/px/value";
import { SimpleBars } from "@/components/viz/charts";
import { SequenceDiagram } from "@/components/viz/handshake-views";
import { usePlayback } from "@/lib/use-playback";
import { PlaybackControls } from "@/components/viz/playback-controls";

const MAX_BYTES = 25 * 1024 * 1024;
const PAGE = 500;

export function validateCaptureFile(f: { name: string; size: number }): string | null {
  if (f.size > MAX_BYTES) return `File is ${fmtBytes(f.size)}; the limit is 25 MiB.`;
  if (f.size === 0) return "File is empty.";
  if (!/\.(pcap|pcapng|cap|qlog|sqlog|json)$/i.test(f.name)) return "Supported formats: .pcap, .pcapng, .qlog (JSON or JSON-SEQ).";
  return null;
}

interface Filters {
  proto: string;
  src: string;
  dst: string;
  minSize: string;
  maxSize: string;
}

export function PacketExplorer() {
  const [fileErr, setFileErr] = React.useState<string | null>(null);
  const upload = useAction((f: File) => api.uploadCapture(f));
  const summary = upload.data;
  return (
    <div className="space-y-6">
      <Callout tone="warn" title="Real captures can contain sensitive information">
        Packet captures may include IP addresses, hostnames, cookies or credentials from unencrypted protocols. Files are processed only by your own ProtocolX
        backend, parsed with size, time and packet-count limits, never executed, and temporary files are deleted after parsing. Nothing is sent to third parties.
      </Callout>
      <Card>
        <CardHeader title="Load a capture" description="pcap, pcapng or qlog · max 25 MiB · treated as untrusted input" />
        <CardBody>
          <label className="flex cursor-pointer flex-col items-center justify-center gap-2 rounded-lg border border-dashed border-line-strong bg-bg-sunken px-6 py-8 text-center hover:border-accent">
            {upload.loading ? <Loader2 className="size-6 animate-spin text-accent" /> : <Upload className="size-6 text-fg-faint" />}
            <span className="text-sm text-fg">{upload.loading ? "Parsing…" : "Choose a file"}</span>
            <span className="text-xs text-fg-muted">.pcap .pcapng .qlog</span>
            <input
              type="file"
              className="sr-only"
              accept=".pcap,.pcapng,.cap,.qlog,.sqlog,.json"
              onChange={(e) => {
                const f = e.target.files?.[0];
                if (!f) return;
                const err = validateCaptureFile(f);
                setFileErr(err);
                if (!err) upload.run(f);
                e.target.value = "";
              }}
            />
          </label>
          {fileErr && <p className="mt-2 text-xs text-bad">{fileErr}</p>}
        </CardBody>
      </Card>
      {upload.error && <ErrorState error={upload.error} />}
      {summary ? <CaptureView summary={summary} /> : !upload.loading && <EmptyState icon={Binary} title="No capture loaded">ProtocolX laboratory captures can also be exported from the Handshake Visualizer and loaded here.</EmptyState>}
    </div>
  );
}

function CaptureView({ summary }: { summary: CaptureSummary }) {
  const [filters, setFilters] = React.useState<Filters>({ proto: "", src: "", dst: "", minSize: "", maxSize: "" });
  const [applied, setApplied] = React.useState<Filters>(filters);
  const [rows, setRows] = React.useState<PacketRow[]>([]);
  const [total, setTotal] = React.useState(0);
  const [connections, setConnections] = React.useState<import("@/lib/types").ConnectionGroup[]>([]);
  const [loading, setLoading] = React.useState(false);
  const [err, setErr] = React.useState<ApiError | null>(null);
  const [selected, setSelected] = React.useState<PacketRow | null>(null);
  const [replay, setReplay] = React.useState<ProtocolEvent[] | null>(null);
  const parentRef = React.useRef<HTMLDivElement>(null);

  const load = React.useCallback(
    async (offset: number, f: Filters) => {
      setLoading(true);
      try {
        const page = await api.packets(summary.id, {
          offset,
          limit: PAGE,
          proto: f.proto || undefined,
          src: f.src || undefined,
          dst: f.dst || undefined,
          minSize: f.minSize || undefined,
          maxSize: f.maxSize || undefined,
        });
        setTotal(page.total);
        setConnections(page.connections);
        setRows((r) => (offset === 0 ? page.packets : [...r, ...page.packets]));
        setErr(null);
      } catch (e) {
        setErr(e instanceof ApiError ? e : new ApiError("http", String(e), null, "internal"));
      } finally {
        setLoading(false);
      }
    },
    [summary.id],
  );

  React.useEffect(() => {
    setRows([]);
    load(0, applied);
  }, [applied, load]);

  const virt = useVirtualizer({ count: rows.length, getScrollElement: () => parentRef.current, estimateSize: () => 28, overscan: 20 });
  const items = virt.getVirtualItems();
  const lastIdx = items.length ? items[items.length - 1].index : 0;
  React.useEffect(() => {
    if (!loading && rows.length < total && lastIdx > rows.length - 50) load(rows.length, applied);
  }, [lastIdx, rows.length, total, loading, load, applied]);

  const protoData = Object.entries(summary.protocols).map(([p, n]) => ({ protocol: p.toUpperCase(), key: p.toLowerCase(), packets: n }));

  const replayConnection = (src: string, dst: string) => {
    const conn = rows.filter((r) => (r.src === src && r.dst === dst) || (r.src === dst && r.dst === src));
    if (conn.length === 0) return;
    const t0 = conn[0].t;
    setReplay(
      conn.map((r) => ({
        id: `pkt-${r.n}`,
        t: r.t - t0,
        protocol: (r.quic ? "quic" : (r.proto.toLowerCase() as ProtocolEvent["protocol"])) ?? "app",
        type: r.quic?.type ?? r.info.split(" ")[0] ?? "packet",
        direction: r.src === src ? "client_to_server" : "server_to_client",
        src: r.src,
        dst: r.dst,
        packetType: r.quic?.type ?? null,
        size: r.length,
        connectionId: r.quic?.dcid ?? null,
        evidence: "pcap",
        confidence: "high",
        visibility: "passive",
      })),
    );
  };

  return (
    <div className="space-y-4">
      <div className="grid gap-4 lg:grid-cols-[minmax(0,1fr)_360px]">
        <Card>
          <CardHeader title={summary.filename} description={`${summary.format} · ${summary.packets.toLocaleString()} packets · ${fmtMs(summary.durationMs) ?? "duration —"}`} actions={summary.truncated ? <Badge tone="warn">truncated at packet limit</Badge> : undefined} />
          <CardBody>
            <SimpleBars data={protoData} x="protocol" series={[{ key: "packets", label: "packets", color: "var(--accent)" }]} colorByRow={(r) => protoColor(String(r.key))} height={160} label="Packets by protocol" />
            {summary.warning && <p className="mt-2 text-[11px] text-warn">{summary.warning}</p>}
          </CardBody>
        </Card>
        <Card>
          <CardHeader title="Connections" description="Grouped by the backend" />
          <CardBody className="max-h-64 overflow-y-auto p-2">
            {connections.length === 0 ? (
              <p className="p-2 text-xs text-fg-muted">No connection groups reported.</p>
            ) : (
              <ul className="space-y-1">
                {connections.slice(0, 200).map((c, i) => (
                  <li key={c.id ?? c.key ?? i} className="flex items-center justify-between gap-2 rounded px-2 py-1 text-xs hover:bg-panel-2">
                    <span className="min-w-0 truncate font-mono text-fg-muted">
                      {c.proto ? `${c.proto} ` : ""}
                      {c.src ?? "?"} ↔ {c.dst ?? "?"}
                    </span>
                    <span className="shrink-0 text-fg-faint">{c.packets ?? "?"} pkts</span>
                    {c.src && c.dst && (
                      <button onClick={() => replayConnection(String(c.src), String(c.dst))} className="shrink-0 text-accent hover:underline" aria-label="Replay connection">
                        <Play className="size-3.5" />
                      </button>
                    )}
                  </li>
                ))}
              </ul>
            )}
          </CardBody>
        </Card>
      </div>

      <Card>
        <CardHeader
          title="Packets"
          description={`${rows.length.toLocaleString()} of ${total.toLocaleString()} loaded`}
          actions={
            <Button size="sm" onClick={() => downloadJSON(`protocolx-packets-${summary.id}.json`, rows.map(({ hex, ...r }) => { void hex; return r; }))}>
              <Download /> Export metadata
            </Button>
          }
        />
        <CardBody className="space-y-3">
          <form
            className="grid grid-cols-2 gap-2 md:grid-cols-6 md:items-end"
            onSubmit={(e) => {
              e.preventDefault();
              setApplied(filters);
            }}
          >
            <Field label="Protocol" htmlFor="pf-proto">
              <Input id="pf-proto" value={filters.proto} onChange={(e) => setFilters({ ...filters, proto: e.target.value })} placeholder="quic, tcp, dns…" className="h-8 text-xs" />
            </Field>
            <Field label="Source" htmlFor="pf-src">
              <Input id="pf-src" value={filters.src} onChange={(e) => setFilters({ ...filters, src: e.target.value })} className="h-8 font-mono text-xs" />
            </Field>
            <Field label="Destination" htmlFor="pf-dst">
              <Input id="pf-dst" value={filters.dst} onChange={(e) => setFilters({ ...filters, dst: e.target.value })} className="h-8 font-mono text-xs" />
            </Field>
            <Field label="Min size" htmlFor="pf-min">
              <Input id="pf-min" type="number" min={0} value={filters.minSize} onChange={(e) => setFilters({ ...filters, minSize: e.target.value })} className="h-8 text-xs" />
            </Field>
            <Field label="Max size" htmlFor="pf-max">
              <Input id="pf-max" type="number" min={0} value={filters.maxSize} onChange={(e) => setFilters({ ...filters, maxSize: e.target.value })} className="h-8 text-xs" />
            </Field>
            <Button type="submit" size="sm">Apply filters</Button>
          </form>
          {err && <ErrorState error={err} compact />}
          <div className="grid gap-3 xl:grid-cols-[minmax(0,1fr)_360px]">
            <div className="overflow-hidden rounded-md border border-line">
              <div className="grid grid-cols-[60px_90px_minmax(0,1fr)_minmax(0,1fr)_70px_60px_minmax(0,2fr)] gap-2 bg-panel-2 px-2 py-1.5 text-[11px] font-medium text-fg-muted">
                <span>No.</span>
                <span>Time (ms)</span>
                <span>Source</span>
                <span>Destination</span>
                <span>Proto</span>
                <span>Len</span>
                <span>Info</span>
              </div>
              <div ref={parentRef} className="h-[420px] overflow-auto" role="grid" aria-rowcount={total}>
                <div style={{ height: virt.getTotalSize(), position: "relative" }}>
                  {items.map((vi) => {
                    const r = rows[vi.index];
                    return (
                      <button
                        key={r.n}
                        role="row"
                        onClick={() => setSelected(r)}
                        className={cn(
                          "absolute left-0 grid w-full grid-cols-[60px_90px_minmax(0,1fr)_minmax(0,1fr)_70px_60px_minmax(0,2fr)] gap-2 px-2 text-left font-mono text-[11px] hover:bg-panel-2",
                          selected?.n === r.n && "bg-accent-soft",
                        )}
                        style={{ top: vi.start, height: vi.size, alignItems: "center" }}
                      >
                        <span className="text-fg-faint">{r.n}</span>
                        <span>{r.t.toFixed(3)}</span>
                        <span className="truncate">{r.src}</span>
                        <span className="truncate">{r.dst}</span>
                        <span style={{ color: protoColor(r.quic ? "quic" : r.proto.toLowerCase()) }}>{r.proto}</span>
                        <span>{r.length}</span>
                        <span className="truncate text-fg-muted">{r.info}</span>
                      </button>
                    );
                  })}
                </div>
                {loading && <p className="p-2 text-center text-xs text-fg-muted">Loading…</p>}
              </div>
            </div>
            <div className="rounded-md border border-line bg-bg-sunken p-3">
              <p className="mb-2 text-xs font-semibold text-fg">Packet detail</p>
              {selected ? <PacketDetail p={selected} /> : <p className="text-xs text-fg-muted">Select a packet.</p>}
            </div>
          </div>
        </CardBody>
      </Card>

      {replay && <ReplayPanel events={replay} onClose={() => setReplay(null)} />}
    </div>
  );
}

function PacketDetail({ p }: { p: PacketRow }) {
  return (
    <div className="space-y-3">
      <KV
        items={[
          ["Number", p.n],
          ["Time", `${p.t.toFixed(6)} ms`],
          ["Source", <span key="s" className="break-all font-mono text-xs">{p.src}</span>],
          ["Destination", <span key="d" className="break-all font-mono text-xs">{p.dst}</span>],
          ["Protocol", p.proto],
          ["Length", `${p.length} B`],
          ["Info", p.info],
        ]}
      />
      {p.quic && (
        <div>
          <p className="mb-1 text-xs font-medium text-fg-muted">QUIC header (observable fields)</p>
          <KV
            items={[
              ["Header form", p.quic.header],
              ["Packet type", <Val key="t" v={p.quic.type} compact />],
              ["Version", <Val key="v" v={p.quic.version} compact />],
              ["DCID", <span key="d" className="break-all font-mono text-[11px]"><Val v={p.quic.dcid} compact /></span>],
              ["SCID", <span key="s" className="break-all font-mono text-[11px]"><Val v={p.quic.scid} compact /></span>],
            ]}
          />
          <p className="mt-1 text-[11px] text-fg-faint">Packet number and payload are protected; they are not decoded from a passive capture.</p>
        </div>
      )}
      {p.hex ? <HexView hex={p.hex} /> : <p className="text-[11px] text-fg-faint">No raw bytes returned for this packet.</p>}
    </div>
  );
}

export function HexView({ hex }: { hex: string }) {
  const bytes = hex.replace(/[^0-9a-f]/gi, "").match(/.{1,2}/g) ?? [];
  const lines: string[] = [];
  for (let i = 0; i < bytes.length; i += 16) {
    const chunk = bytes.slice(i, i + 16);
    const ascii = chunk.map((b) => {
      const c = parseInt(b, 16);
      return c >= 32 && c < 127 ? String.fromCharCode(c) : ".";
    });
    lines.push(`${i.toString(16).padStart(4, "0")}  ${chunk.join(" ").padEnd(47)}  ${ascii.join("")}`);
  }
  return <pre className="max-h-56 overflow-auto rounded border border-line bg-bg p-2 font-mono text-[10.5px] leading-snug text-fg-muted">{lines.join("\n")}</pre>;
}

function ReplayPanel({ events, onClose }: { events: ProtocolEvent[]; onClose: () => void }) {
  const times = React.useMemo(() => events.map((e) => e.t), [events]);
  const pb = usePlayback(times);
  return (
    <Card>
      <CardHeader title="Connection replay" description="Built from captured packets; passive-observer visibility only." actions={<Button size="sm" variant="ghost" onClick={onClose}>Close</Button>} />
      <CardBody className="space-y-3">
        <PlaybackControls pb={pb} total={events.length} times={times} />
        <SequenceDiagram events={events.slice(0, 400)} cursor={pb.cursor} onSelect={pb.seek} />
        {events.length > 400 && <p className="text-[11px] text-fg-faint">Showing the first 400 packets of this connection.</p>}
      </CardBody>
    </Card>
  );
}
