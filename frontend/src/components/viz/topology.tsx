"use client";

import * as React from "react";
import { ReactFlow, Background, type Node, type Edge, MarkerType, Position } from "@xyflow/react";
import type { CapabilityStatus } from "@/lib/types";
import { useSystem } from "@/components/px/system-context";

function statusColor(s: CapabilityStatus | "offline") {
  return s === "available" ? "var(--ok)" : s === "degraded" ? "var(--warn)" : s === "unavailable" || s === "offline" ? "var(--bad)" : "var(--fg-faint)";
}

/**
 * Deployment topology, coloured by the capability statuses the API reports.
 * Structure reflects the documented architecture; status colours are live from /api/capabilities.
 */
export function TopologyOverview({ height = 300 }: { height?: number }) {
  const sys = useSystem();
  const st = (id: string): CapabilityStatus | "offline" => {
    if (sys.apiOnline === false) return "offline";
    return sys.capability(id)?.status ?? "unknown";
  };
  const api: CapabilityStatus | "offline" = sys.apiOnline === false ? "offline" : sys.apiOnline ? "available" : "unknown";
  const db: CapabilityStatus | "offline" =
    sys.apiOnline === false ? "offline" : sys.health ? (sys.health.db === "down" ? "unavailable" : sys.health.db === "memory" ? "degraded" : "available") : "unknown";
  const worker = st("lab_worker");

  const mk = (id: string, label: string, sub: string, x: number, y: number, s: CapabilityStatus | "offline"): Node => ({
    id,
    position: { x, y },
    data: {
      label: (
        <div className="text-left">
          <div className="flex items-center gap-1.5 text-[11px] font-semibold text-fg">
            <span className="inline-block size-2 rounded-full" style={{ background: statusColor(s) }} />
            {label}
          </div>
          <div className="mt-0.5 font-mono text-[9px] text-fg-faint">{sub}</div>
        </div>
      ),
    },
    sourcePosition: Position.Right,
    targetPosition: Position.Left,
    style: { width: 150, padding: 8, borderRadius: 8, background: "var(--panel)", border: `1px solid ${statusColor(s)}55` },
  });

  const nodes: Node[] = [
    mk("fe", "Frontend", "Next.js · :3000", 0, 110, "available"),
    mk("api", "API", "protocolx-api · :8080", 200, 110, api),
    mk("db", "Database", sys.health?.db ?? "postgres", 400, 10, db),
    mk("lab", "Lab worker", "protocolx-lab · :7070", 400, 210, worker),
    mk("cli", "px-cli", "netns · client", 600, 120, st("netns")),
    mk("rtr", "px-rtr", "netns · tc netem", 600, 210, st("netem")),
    mk("srv", "px-srv", "netns · h1/h2/h3 + ECH", 600, 300, st("http3")),
  ];
  const edge = (id: string, source: string, target: string, label?: string, dashed?: boolean): Edge => ({
    id,
    source,
    target,
    label,
    labelStyle: { fill: "var(--fg-faint)", fontSize: 9 },
    labelBgStyle: { fill: "var(--bg-sunken)" },
    markerEnd: { type: MarkerType.ArrowClosed, color: "var(--line-strong)" },
    style: { stroke: "var(--line-strong)", strokeDasharray: dashed ? "4 3" : undefined },
  });
  const edges: Edge[] = [
    edge("e1", "fe", "api", "/api"),
    edge("e2", "api", "db", "sql"),
    edge("e3", "api", "lab", "ndjson", true),
    edge("e4", "lab", "cli"),
    edge("e5", "lab", "rtr"),
    edge("e6", "lab", "srv"),
  ];

  return (
    <div style={{ height }} className="w-full rounded-md border border-line bg-bg-sunken" aria-label="Deployment topology">
      <ReactFlow
        nodes={nodes}
        edges={edges}
        fitView
        fitViewOptions={{ padding: 0.15 }}
        nodesDraggable={false}
        nodesConnectable={false}
        elementsSelectable={false}
        zoomOnScroll={false}
        panOnDrag={false}
      >
        <Background gap={24} color="var(--line)" />
      </ReactFlow>
    </div>
  );
}
