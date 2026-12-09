"use client";

import * as React from "react";
import { Plug, Unplug, Send, ArrowLeftRight, ArrowRight, Radio } from "lucide-react";
import { api } from "@/lib/api";
import { useApi, useClientValue } from "@/lib/hooks";
import { fmtMs } from "@/lib/format";
import { Card, CardBody, CardHeader } from "@/components/ui/card";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/form";
import { Badge } from "@/components/ui/badge";
import { Callout } from "@/components/ui/misc";
import { Table, THead, TBody, TR, TH, TD } from "@/components/ui/table";
import { ErrorState, EmptyState } from "@/components/px/states";
import { Val } from "@/components/px/value";

interface LogEntry {
  t: number;
  kind: "session" | "stream" | "datagram" | "error";
  dir: "out" | "in" | "local";
  text: string;
  rttMs?: number | null;
}
interface StreamInfo {
  id: number;
  type: "bidi" | "uni";
  sent: number;
  received: number;
  state: "open" | "closed" | "error";
}

// Minimal structural typing for the browser WebTransport API (not yet in lib.dom for all TS versions).
interface WTLike {
  ready: Promise<void>;
  closed: Promise<unknown>;
  close: (info?: { closeCode?: number; reason?: string }) => void;
  createBidirectionalStream: () => Promise<{ readable: ReadableStream<Uint8Array>; writable: WritableStream<Uint8Array> }>;
  createUnidirectionalStream: () => Promise<WritableStream<Uint8Array>>;
  datagrams: { readable: ReadableStream<Uint8Array>; writable: WritableStream<Uint8Array> };
}
type WTCtor = new (url: string, opts?: { serverCertificateHashes?: { algorithm: string; value: BufferSource }[] }) => WTLike;

export function hexToBytes(hex: string): Uint8Array {
  const clean = hex.replace(/[^0-9a-f]/gi, "");
  const out = new Uint8Array(clean.length / 2);
  for (let i = 0; i < out.length; i++) out[i] = parseInt(clean.slice(i * 2, i * 2 + 2), 16);
  return out;
}

export function WebTransportLab() {
  const info = useApi(() => api.webtransportInfo(), []);
  const supported = useClientValue<boolean | null>(() => "WebTransport" in window, null);

  return (
    <div className="space-y-6">
      {info.error && <ErrorState error={info.error} onRetry={info.reload} />}
      {supported === false && (
        <Callout tone="warn" title="This browser does not expose the WebTransport API">
          Use a browser with WebTransport support. ProtocolX does not fall back to WebSockets or weaken certificate checks to force it.
        </Callout>
      )}
      {info.data && !info.data.available && (
        <EmptyState icon={Radio} title="WebTransport endpoint not available in this deployment">
          {info.data.reason ?? "The API reports the WebTransport server is not running."}
        </EmptyState>
      )}
      {info.data?.available && supported && info.data.url && <Session url={info.data.url} certHash={info.data.certHashSHA256} />}
      <Card>
        <CardHeader title="WebTransport vs WebSockets" />
        <CardBody>
          <Table>
            <THead>
              <TR>
                <TH>Property</TH>
                <TH>WebSockets</TH>
                <TH>WebTransport</TH>
              </TR>
            </THead>
            <TBody>
              {[
                ["Transport", "One TCP connection (HTTP/1.1 upgrade, or HTTP/2 extended CONNECT)", "HTTP/3 over QUIC (UDP)"],
                ["Streams", "Single ordered message stream", "Many independent bidirectional and unidirectional streams"],
                ["Unreliable delivery", "No", "Yes — datagrams (HTTP Datagrams, RFC 9297)"],
                ["Head-of-line blocking", "Yes, across all messages", "Only within a single stream"],
                ["Standard status", "RFC 6455", "IETF draft (draft-ietf-webtrans-http3) + W3C API"],
              ].map((r) => (
                <TR key={r[0]}>
                  <TD className="font-medium">{r[0]}</TD>
                  <TD className="text-xs text-fg-muted">{r[1]}</TD>
                  <TD className="text-xs text-fg-muted">{r[2]}</TD>
                </TR>
              ))}
            </TBody>
          </Table>
        </CardBody>
      </Card>
    </div>
  );
}

function Session({ url, certHash }: { url: string; certHash: string | null }) {
  const wt = React.useRef<WTLike | null>(null);
  const dgWriter = React.useRef<WritableStreamDefaultWriter<Uint8Array> | null>(null);
  const t0 = React.useRef(0);
  const pendingDg = React.useRef(new Map<string, number>());
  const [state, setState] = React.useState<"idle" | "connecting" | "connected" | "closed" | "failed">("idle");
  const [log, setLog] = React.useState<LogEntry[]>([]);
  const [streams, setStreams] = React.useState<StreamInfo[]>([]);
  const [msg, setMsg] = React.useState("hello from ProtocolX");
  const nextId = React.useRef(0);
  const enc = React.useMemo(() => new TextEncoder(), []);
  const dec = React.useMemo(() => new TextDecoder(), []);

  const add = React.useCallback((e: Omit<LogEntry, "t">) => setLog((l) => [...l.slice(-299), { ...e, t: performance.now() - t0.current }]), []);
  const updStream = (id: number, f: (s: StreamInfo) => StreamInfo) => setStreams((ss) => ss.map((s) => (s.id === id ? f(s) : s)));

  const connect = async () => {
    const Ctor = (window as unknown as { WebTransport: WTCtor }).WebTransport;
    t0.current = performance.now();
    setLog([]);
    setStreams([]);
    setState("connecting");
    try {
      const opts = certHash ? { serverCertificateHashes: [{ algorithm: "sha-256", value: hexToBytes(certHash) as BufferSource }] } : undefined;
      const s = new Ctor(url, opts);
      wt.current = s;
      await s.ready;
      setState("connected");
      add({ kind: "session", dir: "local", text: `Session established to ${url}` });
      dgWriter.current = s.datagrams.writable.getWriter();
      readDatagrams(s);
      s.closed
        .then(() => {
          setState("closed");
          add({ kind: "session", dir: "local", text: "Session closed" });
        })
        .catch((e) => {
          setState("failed");
          add({ kind: "error", dir: "local", text: `Session closed with error: ${String(e)}` });
        });
    } catch (e) {
      setState("failed");
      add({ kind: "error", dir: "local", text: `Connection failed: ${e instanceof Error ? e.message : String(e)}` });
    }
  };

  const readDatagrams = async (s: WTLike) => {
    const reader = s.datagrams.readable.getReader();
    try {
      for (;;) {
        const { value, done } = await reader.read();
        if (done) break;
        const text = dec.decode(value);
        const id = text.split("|")[0];
        const sent = pendingDg.current.get(id);
        const rtt = sent !== undefined ? performance.now() - sent : null;
        if (sent !== undefined) pendingDg.current.delete(id);
        add({ kind: "datagram", dir: "in", text, rttMs: rtt });
      }
    } catch {
      /* session closed */
    }
  };

  const sendDatagram = async () => {
    if (!dgWriter.current) return;
    const id = `d${nextId.current++}`;
    const payload = `${id}|${msg}`;
    pendingDg.current.set(id, performance.now());
    await dgWriter.current.write(enc.encode(payload));
    add({ kind: "datagram", dir: "out", text: payload });
  };

  const openBidi = async () => {
    if (!wt.current) return;
    const id = nextId.current++;
    try {
      const st = await wt.current.createBidirectionalStream();
      setStreams((ss) => [...ss, { id, type: "bidi", sent: 0, received: 0, state: "open" }]);
      add({ kind: "stream", dir: "local", text: `Opened bidirectional stream #${id}` });
      const w = st.writable.getWriter();
      const start = performance.now();
      const data = enc.encode(msg);
      await w.write(data);
      await w.close();
      updStream(id, (s) => ({ ...s, sent: s.sent + data.length }));
      add({ kind: "stream", dir: "out", text: `#${id} ← ${data.length} B "${msg}" (FIN)` });
      const r = st.readable.getReader();
      let first = true;
      for (;;) {
        const { value, done } = await r.read();
        if (done) break;
        updStream(id, (s) => ({ ...s, received: s.received + value.length }));
        add({ kind: "stream", dir: "in", text: `#${id} → ${value.length} B "${dec.decode(value).slice(0, 80)}"`, rttMs: first ? performance.now() - start : undefined });
        first = false;
      }
      updStream(id, (s) => ({ ...s, state: "closed" }));
      add({ kind: "stream", dir: "local", text: `Stream #${id} closed by peer` });
    } catch (e) {
      updStream(id, (s) => ({ ...s, state: "error" }));
      add({ kind: "error", dir: "local", text: `Stream #${id} error: ${String(e)}` });
    }
  };

  const openUni = async () => {
    if (!wt.current) return;
    const id = nextId.current++;
    try {
      const ws = await wt.current.createUnidirectionalStream();
      setStreams((ss) => [...ss, { id, type: "uni", sent: 0, received: 0, state: "open" }]);
      const w = ws.getWriter();
      const data = enc.encode(msg);
      await w.write(data);
      await w.close();
      updStream(id, (s) => ({ ...s, sent: data.length, state: "closed" }));
      add({ kind: "stream", dir: "out", text: `Unidirectional stream #${id}: ${data.length} B sent and closed` });
    } catch (e) {
      updStream(id, (s) => ({ ...s, state: "error" }));
      add({ kind: "error", dir: "local", text: `Stream #${id} error: ${String(e)}` });
    }
  };

  React.useEffect(() => () => wt.current?.close(), []);
  const connected = state === "connected";
  const dgOut = log.filter((l) => l.kind === "datagram" && l.dir === "out").length;
  const dgIn = log.filter((l) => l.kind === "datagram" && l.dir === "in").length;

  return (
    <div className="space-y-4">
      <Card>
        <CardHeader
          title="Session"
          description={<span className="font-mono">{url}</span>}
          actions={<Badge tone={connected ? "ok" : state === "failed" ? "bad" : "neutral"}>{state}</Badge>}
        />
        <CardBody className="space-y-3">
          <div className="flex flex-wrap gap-2">
            {connected ? (
              <Button variant="danger" onClick={() => wt.current?.close({ closeCode: 0, reason: "user" })}>
                <Unplug /> Disconnect
              </Button>
            ) : (
              <Button variant="primary" onClick={connect} disabled={state === "connecting"}>
                <Plug /> Connect
              </Button>
            )}
            <Input value={msg} onChange={(e) => setMsg(e.target.value.slice(0, 512))} aria-label="Message" className="max-w-xs" />
            <Button onClick={openBidi} disabled={!connected}>
              <ArrowLeftRight /> Bidirectional stream
            </Button>
            <Button onClick={openUni} disabled={!connected}>
              <ArrowRight /> Unidirectional stream
            </Button>
            <Button onClick={sendDatagram} disabled={!connected}>
              <Send /> Datagram
            </Button>
          </div>
          <p className="text-[11px] text-fg-faint">
            Streams are reliable and ordered per stream. Datagrams are unreliable: some may never arrive — losses here are real, not simulated. Timings use
            the browser&apos;s monotonic clock.
          </p>
        </CardBody>
      </Card>
      <div className="grid gap-4 lg:grid-cols-[minmax(0,1fr)_320px]">
        <Card>
          <CardHeader title="Event timeline" />
          <CardBody className="max-h-96 overflow-y-auto">
            {log.length === 0 ? (
              <p className="text-sm text-fg-muted">No events yet.</p>
            ) : (
              <ol className="space-y-1 font-mono text-[11px]">
                {log.map((l, i) => (
                  <li key={i} className={l.kind === "error" ? "text-bad" : l.dir === "in" ? "text-ok" : l.dir === "out" ? "text-accent" : "text-fg-muted"}>
                    <span className="text-fg-faint">{l.t.toFixed(1).padStart(8)} ms</span> [{l.kind}] {l.text}
                    {l.rttMs !== undefined && <span className="text-fg-faint"> · rtt {l.rttMs === null ? "unmatched" : fmtMs(l.rttMs)}</span>}
                  </li>
                ))}
              </ol>
            )}
          </CardBody>
        </Card>
        <Card>
          <CardHeader title="Streams & datagrams" />
          <CardBody className="space-y-3">
            <p className="text-xs text-fg-muted">
              Datagrams sent {dgOut} · received {dgIn}
              {dgOut > 0 ? ` · unanswered ${pendingDg.current.size}` : ""}
            </p>
            {streams.length === 0 ? (
              <p className="text-xs text-fg-muted">No streams opened.</p>
            ) : (
              <Table>
                <THead>
                  <TR>
                    <TH>#</TH>
                    <TH>Type</TH>
                    <TH className="text-right">Sent</TH>
                    <TH className="text-right">Recv</TH>
                    <TH>State</TH>
                  </TR>
                </THead>
                <TBody>
                  {streams.map((s) => (
                    <TR key={s.id}>
                      <TD className="font-mono text-xs">{s.id}</TD>
                      <TD className="text-xs">{s.type}</TD>
                      <TD className="text-right font-mono text-xs">{s.sent}</TD>
                      <TD className="text-right font-mono text-xs">{s.type === "uni" ? <Val v={null} compact /> : s.received}</TD>
                      <TD className="text-xs">{s.state}</TD>
                    </TR>
                  ))}
                </TBody>
              </Table>
            )}
          </CardBody>
        </Card>
      </div>
    </div>
  );
}
