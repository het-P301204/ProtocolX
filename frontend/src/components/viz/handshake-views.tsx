"use client";

import * as React from "react";
import { motion, AnimatePresence } from "motion/react";
import { scaleLinear } from "d3";
import { Laptop, Server, Lock } from "lucide-react";
import type { ProtocolEvent } from "@/lib/types";
import { protoColor } from "@/lib/protocols";
import { protoLabel, fmtMs, fmtBytes } from "@/lib/format";
import { deriveStates, groupByStream } from "@/lib/events";
import { cn } from "@/lib/cn";
import { usePrefersReducedMotion } from "@/lib/hooks";
import { Val } from "@/components/px/value";
import { VisibilityBadge, EvidenceBadge } from "@/components/px/badges";

function eventLabel(e: ProtocolEvent) {
  const t = e.type.replace(/_/g, " ");
  return e.packetType ? `${e.packetType} · ${t}` : t;
}

/* ------------------------------------------------------------------ */
/* Sequence diagram                                                    */
/* ------------------------------------------------------------------ */

export function SequenceDiagram({
  events,
  cursor,
  onSelect,
  timeScaled = false,
  className,
}: {
  events: ProtocolEvent[];
  cursor: number;
  onSelect?: (i: number) => void;
  timeScaled?: boolean;
  className?: string;
}) {
  const W = 680;
  const cx = 110;
  const sx = W - 110;
  const rowH = 34;
  const top = 46;
  const maxT = Math.max(1, ...events.map((e) => e.t));
  const H = timeScaled ? Math.max(260, top + 40 + events.length * 14 + 300) : top + 30 + events.length * rowH;
  const y = (i: number) => (timeScaled ? top + 20 + (events[i].t / maxT) * (H - top - 60) : top + 20 + i * rowH);

  return (
    <div className={cn("overflow-x-auto", className)}>
      <svg viewBox={`0 0 ${W} ${H}`} className="min-w-[520px] w-full" role="img" aria-label="Client/server sequence diagram">
        <defs>
          <marker id="px-arrow" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse">
            <path d="M0,0 L10,5 L0,10 z" fill="context-stroke" />
          </marker>
        </defs>
        {/* lifelines */}
        {[
          { x: cx, label: "Client" },
          { x: sx, label: "Server" },
        ].map((l) => (
          <g key={l.label}>
            <rect x={l.x - 44} y={8} width={88} height={26} rx={5} fill="var(--panel-2)" stroke="var(--line-strong)" />
            <text x={l.x} y={25} textAnchor="middle" fontSize={12} fill="var(--fg)" fontWeight={600}>
              {l.label}
            </text>
            <line x1={l.x} x2={l.x} y1={34} y2={H - 6} stroke="var(--line-strong)" strokeDasharray="3 4" />
          </g>
        ))}
        {events.map((e, i) => {
          const yy = y(i);
          const past = i <= cursor;
          const current = i === cursor;
          const color = protoColor(e.protocol);
          const dirC2S = e.direction === "client_to_server";
          const local = e.direction === "local";
          const x1 = local ? cx : dirC2S ? cx : sx;
          const x2 = local ? cx + 70 : dirC2S ? sx : cx;
          const slope = timeScaled ? 0 : 10;
          return (
            <g
              key={e.id}
              opacity={past ? 1 : 0.22}
              onClick={() => onSelect?.(i)}
              className={onSelect ? "cursor-pointer" : undefined}
              role={onSelect ? "button" : undefined}
              aria-label={`${protoLabel(e.protocol)} ${eventLabel(e)} at ${e.t.toFixed(2)} ms`}
            >
              {current && <rect x={8} y={yy - 18} width={W - 16} height={28} rx={4} fill="var(--accent-soft)" />}
              {local ? (
                <circle cx={cx} cy={yy} r={4} fill={color} />
              ) : (
                <line
                  x1={x1}
                  y1={yy - slope / 2}
                  x2={x2}
                  y2={yy + slope / 2}
                  stroke={color}
                  strokeWidth={current ? 2.4 : 1.6}
                  markerEnd="url(#px-arrow)"
                  strokeDasharray={e.evidence === "illustrated" ? "5 4" : undefined}
                />
              )}
              <text
                x={local ? cx + 12 : (cx + sx) / 2}
                y={yy - 6}
                textAnchor={local ? "start" : "middle"}
                fontSize={11}
                fill={past ? "var(--fg)" : "var(--fg-muted)"}
              >
                <tspan fill={color} fontWeight={600}>
                  {protoLabel(e.protocol)}
                </tspan>{" "}
                {eventLabel(e)}
                {e.streamId !== null && e.streamId !== undefined ? ` · stream ${e.streamId}` : ""}
              </text>
              <text x={8} y={yy + 4} fontSize={10} fill="var(--fg-faint)" fontFamily="var(--font-jetbrains)">
                {e.t.toFixed(2)}
              </text>
              {typeof e.size === "number" && (
                <text x={W - 8} y={yy + 4} fontSize={10} textAnchor="end" fill="var(--fg-faint)" fontFamily="var(--font-jetbrains)">
                  {e.size} B
                </text>
              )}
            </g>
          );
        })}
      </svg>
      <p className="mt-1 text-[11px] text-fg-faint">
        Left column: ms since session start. Right column: observed size. Dashed arrows are illustrated, not observed.
      </p>
    </div>
  );
}

/* ------------------------------------------------------------------ */
/* Animated packet flow                                                */
/* ------------------------------------------------------------------ */

export function PacketFlow({ events, cursor, speed }: { events: ProtocolEvent[]; cursor: number; speed: number }) {
  const reduced = usePrefersReducedMotion();
  const e = events[cursor];
  const trail = events.slice(Math.max(0, cursor - 5), cursor).reverse();
  const dur = reduced ? 0 : Math.max(0.25, 0.9 / speed);
  const fromLeft = e?.direction !== "server_to_client";
  return (
    <div className="rounded-lg border border-line bg-bg-sunken bg-grid p-4">
      <div className="relative flex h-40 items-center justify-between">
        <Endpoint icon={Laptop} label="Client" />
        <div className="relative mx-4 h-px flex-1 bg-line-strong">
          <AnimatePresence mode="popLayout">
            {e && e.direction !== "local" && (
              <motion.div
                key={e.id}
                initial={{ left: fromLeft ? "0%" : "100%", opacity: 0 }}
                animate={{ left: fromLeft ? "100%" : "0%", opacity: 1 }}
                exit={{ opacity: 0 }}
                transition={{ duration: dur, ease: "easeInOut" }}
                className="absolute top-1/2 -translate-x-1/2 -translate-y-1/2"
              >
                <div
                  className="flex items-center gap-1 whitespace-nowrap rounded border px-2 py-1 font-mono text-[11px] shadow"
                  style={{ borderColor: protoColor(e.protocol), background: "var(--panel)", color: "var(--fg)" }}
                >
                  {e.visibility === "passive" && /1rtt|data|headers/i.test(`${e.packetType} ${e.type}`) && (
                    <Lock className="size-3 text-fg-faint" aria-label="Encrypted payload" />
                  )}
                  <span style={{ color: protoColor(e.protocol) }}>{protoLabel(e.protocol)}</span> {eventLabel(e)}
                </div>
              </motion.div>
            )}
          </AnimatePresence>
        </div>
        <Endpoint icon={Server} label="Server" />
      </div>
      <div className="mt-2 grid gap-1">
        {e ? (
          <p className="text-xs text-fg-muted">
            <span className="font-mono text-fg">{e.t.toFixed(2)} ms</span> — {e.direction.replace(/_/g, " ")}
            {typeof e.size === "number" ? ` · ${e.size} B` : ""}
            {e.packetNumber !== null && e.packetNumber !== undefined ? ` · pn ${e.packetNumber}` : ""}
          </p>
        ) : (
          <p className="text-xs text-fg-muted">No event selected.</p>
        )}
        {trail.map((t) => (
          <p key={t.id} className="truncate font-mono text-[11px] text-fg-faint">
            {t.t.toFixed(2)} {t.direction === "client_to_server" ? "→" : t.direction === "server_to_client" ? "←" : "•"} {protoLabel(t.protocol)} {eventLabel(t)}
          </p>
        ))}
      </div>
    </div>
  );
}

function Endpoint({ icon: Icon, label }: { icon: React.ComponentType<{ className?: string }>; label: string }) {
  return (
    <div className="flex w-20 shrink-0 flex-col items-center gap-1">
      <div className="flex size-12 items-center justify-center rounded-lg border border-line-strong bg-panel">
        <Icon className="size-5 text-fg-muted" />
      </div>
      <span className="text-xs text-fg-muted">{label}</span>
    </div>
  );
}

/* ------------------------------------------------------------------ */
/* Timeline                                                            */
/* ------------------------------------------------------------------ */

export function EventTimeline({
  events,
  cursor,
  onSeek,
}: {
  events: ProtocolEvent[];
  cursor: number;
  onSeek: (i: number) => void;
}) {
  const W = 760;
  const protos = [...new Set(events.map((e) => e.protocol))];
  const rowH = 26;
  const H = 30 + protos.length * rowH + 20;
  const maxT = Math.max(1, ...events.map((e) => e.t));
  const x = scaleLinear().domain([0, maxT]).range([90, W - 16]);
  const ticks = x.ticks(6);
  const curT = events[cursor]?.t ?? 0;
  return (
    <div className="overflow-x-auto">
      <svg viewBox={`0 0 ${W} ${H}`} className="min-w-[560px] w-full" role="img" aria-label="Event timeline by protocol">
        {ticks.map((t) => (
          <g key={t}>
            <line x1={x(t)} x2={x(t)} y1={18} y2={H - 16} stroke="var(--line)" />
            <text x={x(t)} y={H - 4} fontSize={10} textAnchor="middle" fill="var(--fg-faint)" fontFamily="var(--font-jetbrains)">
              {t} ms
            </text>
          </g>
        ))}
        {protos.map((p, r) => (
          <g key={p}>
            <text x={8} y={30 + r * rowH + 4} fontSize={11} fill={protoColor(p)} fontWeight={600}>
              {protoLabel(p)}
            </text>
            <line x1={90} x2={W - 16} y1={30 + r * rowH} y2={30 + r * rowH} stroke="var(--line)" strokeDasharray="2 3" />
          </g>
        ))}
        {events.map((e, i) => {
          const r = protos.indexOf(e.protocol);
          return (
            <circle
              key={e.id}
              cx={x(e.t)}
              cy={30 + r * rowH + (e.direction === "server_to_client" ? 5 : e.direction === "client_to_server" ? -5 : 0)}
              r={i === cursor ? 5.5 : 3.5}
              fill={i <= cursor ? protoColor(e.protocol) : "var(--panel-2)"}
              stroke={protoColor(e.protocol)}
              className="cursor-pointer"
              onClick={() => onSeek(i)}
            >
              <title>{`${e.t.toFixed(2)} ms · ${protoLabel(e.protocol)} ${eventLabel(e)}`}</title>
            </circle>
          );
        })}
        <line x1={x(curT)} x2={x(curT)} y1={14} y2={H - 16} stroke="var(--accent)" strokeWidth={1.5} />
      </svg>
      <p className="text-[11px] text-fg-faint">Dots above a row are client→server; below are server→client.</p>
    </div>
  );
}

/* ------------------------------------------------------------------ */
/* Connection state view                                               */
/* ------------------------------------------------------------------ */

export function ConnectionStateView({ events, cursor }: { events: ProtocolEvent[]; cursor: number }) {
  const visible = events.slice(0, cursor + 1);
  const steps = deriveStates(visible);
  const layers = ["TCP", "TLS", "QUIC", "HTTP"] as const;
  const present = layers.filter((l) => deriveStates(events).some((s) => s.layer === l));
  if (present.length === 0) return <p className="text-sm text-fg-muted">No state-changing events were observed in this session.</p>;
  return (
    <div className="grid gap-3">
      {present.map((layer) => {
        const ls = steps.filter((s) => s.layer === layer);
        const current = ls[ls.length - 1];
        return (
          <div key={layer} className="rounded-md border border-line bg-bg-sunken p-3">
            <div className="mb-2 flex items-center justify-between">
              <span className="text-xs font-semibold text-fg">{layer}</span>
              <span className="font-mono text-xs text-accent">{current?.state ?? "—"}</span>
            </div>
            <ol className="flex flex-wrap items-center gap-1.5">
              {ls.length === 0 && <li className="text-xs text-fg-faint">No events yet</li>}
              {ls.map((s, i) => (
                <li key={s.eventId + s.state} className="flex items-center gap-1.5">
                  <span
                    className={cn(
                      "rounded border px-1.5 py-0.5 font-mono text-[10px]",
                      i === ls.length - 1 ? "border-accent/50 bg-accent-soft text-accent" : "border-line-strong text-fg-muted",
                    )}
                  >
                    {s.state}
                    <span className="ml-1 text-fg-faint">{s.t.toFixed(1)}</span>
                  </span>
                  {i < ls.length - 1 && <span className="text-fg-faint">→</span>}
                </li>
              ))}
            </ol>
          </div>
        );
      })}
      <p className="text-[11px] text-fg-faint">States advance only on observed events; nothing is inferred from timing alone.</p>
    </div>
  );
}

/* ------------------------------------------------------------------ */
/* Stream view                                                         */
/* ------------------------------------------------------------------ */

export function StreamView({ events, cursor }: { events: ProtocolEvent[]; cursor: number }) {
  const maxT = Math.max(1, ...events.map((e) => e.t));
  const groups = groupByStream(events);
  const curT = events[cursor]?.t ?? 0;
  return (
    <div className="space-y-2">
      {groups.map((g) => (
        <div key={String(g.streamId)} className="grid grid-cols-[110px_1fr] items-center gap-3">
          <span className="truncate font-mono text-xs text-fg-muted">
            {g.streamId === null ? "connection" : `stream ${g.streamId}`}
          </span>
          <div className="relative h-6 rounded bg-bg-sunken">
            {g.events.map((e) => (
              <span
                key={e.id}
                title={`${e.t.toFixed(2)} ms · ${eventLabel(e)}`}
                className="absolute top-1 h-4 w-1.5 rounded-sm"
                style={{
                  left: `calc(${(e.t / maxT) * 100}% - 3px)`,
                  background: protoColor(e.protocol),
                  opacity: e.t <= curT ? 1 : 0.25,
                }}
              />
            ))}
            <span className="absolute inset-y-0 w-px bg-accent" style={{ left: `${(curT / maxT) * 100}%` }} />
          </div>
        </div>
      ))}
      <p className="text-[11px] text-fg-faint">
        Stream IDs are shown only where the evidence source exposed them (qlog or endpoint telemetry). A passive observer cannot see QUIC stream IDs.
      </p>
    </div>
  );
}

/* ------------------------------------------------------------------ */
/* Event detail                                                        */
/* ------------------------------------------------------------------ */

export function EventDetail({ e }: { e: ProtocolEvent | undefined }) {
  if (!e) return <p className="text-sm text-fg-muted">Select an event.</p>;
  const rows: [string, React.ReactNode][] = [
    ["Event", <span key="ev" className="font-mono">{e.type}</span>],
    ["Protocol", protoLabel(e.protocol)],
    ["Time", fmtMs(e.t, 3)],
    ["Absolute", e.at ?? null],
    ["Direction", e.direction.replace(/_/g, " ")],
    ["Source → dest", e.src || e.dst ? `${e.src ?? "?"} → ${e.dst ?? "?"}` : null],
    ["Packet type", e.packetType ?? null],
    ["Packet number", e.packetNumber ?? null],
    ["Stream ID", e.streamId ?? null],
    ["Frames", e.frames && e.frames.length ? e.frames.join(", ") : null],
    ["Size", fmtBytes(e.size ?? null)],
    ["Connection ID", e.connectionId ? <span key="cid" className="font-mono text-xs break-all">{e.connectionId}</span> : null],
  ];
  return (
    <div className="space-y-3">
      <div className="flex flex-wrap gap-1.5">
        <EvidenceBadge evidence={e.evidence} />
        <VisibilityBadge v={e.visibility} />
      </div>
      <dl className="grid grid-cols-[110px_1fr] gap-x-3 gap-y-1 text-xs">
        {rows.map(([k, v]) => (
          <React.Fragment key={k}>
            <dt className="text-fg-muted">{k}</dt>
            <dd className="min-w-0 break-words text-fg">
              <Val v={v as React.ReactNode} compact />
            </dd>
          </React.Fragment>
        ))}
      </dl>
      {e.detail && Object.keys(e.detail).length > 0 && (
        <pre className="max-h-48 overflow-auto rounded border border-line bg-bg-sunken p-2 font-mono text-[11px] text-fg-muted">
          {JSON.stringify(e.detail, null, 2)}
        </pre>
      )}
      <p className="text-[11px] text-fg-faint">Confidence: {e.confidence}</p>
    </div>
  );
}
