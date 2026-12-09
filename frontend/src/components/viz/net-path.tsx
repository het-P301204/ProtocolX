"use client";

import * as React from "react";
import { motion } from "motion/react";
import type { Impairment, MetricEvent } from "@/lib/types";
import { usePrefersReducedMotion } from "@/lib/hooks";
import { fmtKbit } from "@/lib/format";

interface Dot {
  id: number;
  ok: boolean;
  dur: number;
  lane: number;
}

const MAX_DOTS = 40;

/**
 * Client → impairment → server diagram. Each dot represents requests completed (or failed) since the
 * previous telemetry sample; its travel time is proportional to the measured latency of that sample.
 * The dot motion itself is illustrative; counts and pacing come from telemetry.
 */
export function NetPath({
  impairment,
  metrics,
  protocol,
  running,
}: {
  impairment: Impairment;
  metrics: MetricEvent[];
  protocol: string;
  running: boolean;
}) {
  const reduced = usePrefersReducedMotion();
  const [dots, setDots] = React.useState<Dot[]>([]);
  const prev = React.useRef<{ completed: number; failed: number }>({ completed: 0, failed: 0 });
  const seq = React.useRef(0);
  const lastLen = React.useRef(0);

  React.useEffect(() => {
    if (metrics.length === 0) {
      prev.current = { completed: 0, failed: 0 };
      lastLen.current = 0;
      return;
    }
    if (metrics.length === lastLen.current) return;
    lastLen.current = metrics.length;
    const m = metrics[metrics.length - 1];
    const dOk = Math.max(0, m.completed - prev.current.completed);
    const dFail = Math.max(0, m.failed - prev.current.failed);
    prev.current = { completed: m.completed, failed: m.failed };
    if (reduced) return;
    const dur = m.latencyMs === null ? 1.2 : Math.max(0.5, Math.min(3, m.latencyMs / 150));
    const add: Dot[] = [];
    for (let i = 0; i < Math.min(dOk, 6); i++) add.push({ id: seq.current++, ok: true, dur, lane: i % 3 });
    for (let i = 0; i < Math.min(dFail, 4); i++) add.push({ id: seq.current++, ok: false, dur, lane: i % 3 });
    if (add.length === 0) return;
    const raf = window.requestAnimationFrame(() => setDots((d) => [...d, ...add].slice(-MAX_DOTS)));
    return () => window.cancelAnimationFrame(raf);
  }, [metrics, reduced]);

  const remove = (id: number) => setDots((d) => d.filter((x) => x.id !== id));

  const W = 720;
  const H = 220;
  const boxes = {
    client: { x: 20, w: 120 },
    imp: { x: 270, w: 180 },
    server: { x: 580, w: 120 },
  };
  const laneY = (l: number) => 92 + l * 18;
  const last = metrics[metrics.length - 1];

  return (
    <div className="rounded-lg border border-line bg-bg-sunken bg-grid p-3">
      <svg viewBox={`0 0 ${W} ${H}`} className="w-full" role="img" aria-label="Client to network impairment layer to server">
        {/* links */}
        <line x1={boxes.client.x + boxes.client.w} x2={boxes.imp.x} y1={110} y2={110} stroke="var(--line-strong)" strokeWidth={2} />
        <line x1={boxes.imp.x + boxes.imp.w} x2={boxes.server.x} y1={110} y2={110} stroke="var(--line-strong)" strokeWidth={2} />
        <text x={(boxes.client.x + boxes.client.w + boxes.imp.x) / 2} y={70} textAnchor="middle" fontSize={10} fill="var(--fg-faint)">
          veth px-cli
        </text>
        <text x={(boxes.imp.x + boxes.imp.w + boxes.server.x) / 2} y={70} textAnchor="middle" fontSize={10} fill="var(--fg-faint)">
          veth px-srv
        </text>

        <Box x={boxes.client.x} w={boxes.client.w} title="Client" sub={`netns px-cli · ${protocol.toUpperCase()}`} />
        <g>
          <rect x={boxes.imp.x} y={40} width={boxes.imp.w} height={140} rx={8} fill="var(--panel)" stroke="var(--accent)" strokeDasharray="4 3" />
          <text x={boxes.imp.x + boxes.imp.w / 2} y={60} textAnchor="middle" fontSize={12} fontWeight={600} fill="var(--fg)">
            Impairment layer
          </text>
          <text x={boxes.imp.x + boxes.imp.w / 2} y={74} textAnchor="middle" fontSize={10} fill="var(--fg-faint)">
            netns px-rtr · tc netem (configured)
          </text>
          {[
            `delay ${impairment.delayMs} ms ± ${impairment.jitterMs} ms`,
            `loss ${impairment.lossPct}% · dup ${impairment.duplicatePct}%`,
            `reorder ${impairment.reorderPct}%`,
            `rate ↓ ${fmtKbit(impairment.rateKbitDown) ?? "unlimited"}`,
            `rate ↑ ${fmtKbit(impairment.rateKbitUp) ?? "unlimited"}`,
          ].map((t, i) => (
            <text key={t} x={boxes.imp.x + 12} y={100 + i * 15} fontSize={10} fill="var(--fg-muted)" fontFamily="var(--font-jetbrains)">
              {t}
            </text>
          ))}
        </g>
        <Box x={boxes.server.x} w={boxes.server.w} title="Server" sub="netns px-srv · test server" />

        {(metrics.length === 0 ? [] : dots).map((d) => (
          <motion.circle
            key={d.id}
            r={4}
            cy={laneY(d.lane)}
            fill={d.ok ? "var(--accent)" : "var(--bad)"}
            initial={{ cx: boxes.client.x + boxes.client.w, opacity: 1 }}
            animate={
              d.ok
                ? { cx: [boxes.client.x + boxes.client.w, boxes.server.x, boxes.client.x + boxes.client.w], opacity: [1, 1, 0.4] }
                : { cx: [boxes.client.x + boxes.client.w, boxes.imp.x + boxes.imp.w / 2], opacity: [1, 0] }
            }
            transition={{ duration: d.dur, ease: "linear" }}
            onAnimationComplete={() => remove(d.id)}
          />
        ))}
      </svg>
      <div className="mt-1 flex flex-wrap items-center justify-between gap-2 text-[11px] text-fg-faint">
        <span>
          {running ? "Live" : last ? "Last run" : "Idle"} · dots = requests per telemetry sample (amber completed, red failed); travel time ∝ measured latency.
        </span>
        <span className="rounded border border-warn/40 px-1 text-warn">dot motion illustrative</span>
      </div>
    </div>
  );
}

function Box({ x, w, title, sub }: { x: number; w: number; title: string; sub: string }) {
  return (
    <g>
      <rect x={x} y={70} width={w} height={80} rx={8} fill="var(--panel)" stroke="var(--line-strong)" />
      <text x={x + w / 2} y={104} textAnchor="middle" fontSize={13} fontWeight={600} fill="var(--fg)">
        {title}
      </text>
      <text x={x + w / 2} y={122} textAnchor="middle" fontSize={9.5} fill="var(--fg-faint)">
        {sub}
      </text>
    </g>
  );
}
