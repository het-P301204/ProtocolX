"use client";

import * as React from "react";
import { MILESTONES, type Milestone } from "@/lib/reference";
import { cn } from "@/lib/cn";

const AREAS: Milestone["area"][] = ["HTTP", "TLS", "QUIC", "DNS", "Privacy", "PQ"];
const COLOR: Record<Milestone["area"], string> = {
  HTTP: "var(--p-h2)",
  TLS: "var(--p-tls)",
  QUIC: "var(--p-quic)",
  DNS: "var(--p-dns)",
  Privacy: "var(--p-ech)",
  PQ: "var(--info)",
};

export function TimeMachine() {
  const [on, setOn] = React.useState<Set<Milestone["area"]>>(new Set(AREAS));
  const items = MILESTONES.filter((m) => on.has(m.area));
  const years = [...new Set(items.map((m) => m.year))];
  return (
    <div className="space-y-6">
      <div className="flex flex-wrap gap-2">
        {AREAS.map((a) => (
          <button
            key={a}
            aria-pressed={on.has(a)}
            onClick={() => {
              const n = new Set(on);
              if (n.has(a)) n.delete(a);
              else n.add(a);
              setOn(n);
            }}
            className={cn("rounded border px-2.5 py-1 text-xs", on.has(a) ? "text-fg" : "text-fg-faint")}
            style={{ borderColor: on.has(a) ? COLOR[a] : "var(--line)" }}
          >
            <span className="mr-1.5 inline-block size-2 rounded-full" style={{ background: COLOR[a] }} />
            {a}
          </button>
        ))}
      </div>
      <ol className="relative border-l border-line-strong pl-6">
        {years.map((y) => (
          <li key={y} className="mb-6">
            <span className="absolute -left-[5px] mt-1.5 size-2.5 rounded-full border border-line-strong bg-bg" />
            <p className="font-mono text-sm text-accent">{y}</p>
            <div className="mt-2 grid gap-2 md:grid-cols-2">
              {items
                .filter((m) => m.year === y)
                .map((m) => (
                  <div key={m.title} className="rounded-md border border-line bg-panel p-3" style={{ borderLeft: `3px solid ${COLOR[m.area]}` }}>
                    <div className="flex items-center justify-between gap-2">
                      <p className="text-sm font-medium text-fg">{m.title}</p>
                      <span className="text-[10px] text-fg-faint">{m.area}</span>
                    </div>
                    <p className="mt-1 text-xs text-fg-muted">{m.detail}</p>
                    {m.ref && <p className="mt-1 font-mono text-[11px] text-fg-faint">{m.ref}</p>}
                  </div>
                ))}
            </div>
          </li>
        ))}
      </ol>
      <p className="text-[11px] text-fg-faint">
        HTTPS itself is not being replaced — what evolves underneath it is the transport (TCP → QUIC), the handshake (TLS 1.3, ECH, hybrid key exchange) and
        name resolution (encrypted DNS, HTTPS records).
      </p>
    </div>
  );
}
