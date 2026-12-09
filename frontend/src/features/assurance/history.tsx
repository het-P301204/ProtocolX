"use client";

import * as React from "react";
import Link from "next/link";
import { History, Download, X } from "lucide-react";
import { api, exportUrls } from "@/lib/api";
import { useApi } from "@/lib/hooks";
import type { AssessmentSummary } from "@/lib/types";
import { fmtDate } from "@/lib/format";
import { Badge } from "@/components/ui/badge";
import { Button, buttonVariants } from "@/components/ui/button";
import { Async, ErrorState, EmptyState } from "@/components/px/states";
import { Val } from "@/components/px/value";
import { DataTable, columnHelper } from "@/components/px/data-table";
import { AssessmentView } from "@/features/inspect/assessment-view";

const col = columnHelper<AssessmentSummary>();
const score = (v: number | null | undefined) => <Val v={v === null || v === undefined ? null : Math.round(v)} compact />;
const columns = [
  col.accessor("startedAt", { header: "Date", cell: (c) => <span className="whitespace-nowrap text-xs">{fmtDate(c.getValue())}</span> }),
  col.accessor((r) => r.host ?? r.target, { id: "host", header: "Target", cell: (c) => <span className="font-mono text-xs">{c.getValue()}</span> }),
  col.accessor((r) => r.http3 ?? null, { id: "h3", header: "HTTP/3", cell: (c) => (c.getValue() ? <Badge tone={c.getValue() === "negotiated" ? "ok" : "neutral"}>{String(c.getValue()).replace(/_/g, " ")}</Badge> : <Val v={null} compact />) }),
  col.accessor((r) => r.scores?.transportSecurity ?? null, { id: "a", header: "Security", cell: (c) => score(c.getValue()) }),
  col.accessor((r) => r.scores?.modernisation ?? null, { id: "b", header: "Modern.", cell: (c) => score(c.getValue()) }),
  col.accessor((r) => r.scores?.privacy ?? null, { id: "c", header: "Privacy", cell: (c) => score(c.getValue()) }),
  col.accessor((r) => r.findings ?? null, { id: "f", header: "Findings", cell: (c) => <Val v={c.getValue()} compact /> }),
  col.display({
    id: "export",
    header: "Export",
    cell: (c) => (
      <a className="text-xs text-accent hover:underline" href={exportUrls.assessment(c.row.original.id, "json")} download onClick={(e) => e.stopPropagation()}>
        JSON
      </a>
    ),
  }),
];

export function AssessmentHistory() {
  const list = useApi(() => api.assessments(), []);
  const [sel, setSel] = React.useState<string | null>(null);
  const detail = useApi(sel ? () => api.assessment(sel) : null, [sel]);
  if (list.error) return <ErrorState error={list.error} onRetry={list.reload} />;
  return (
    <div className="space-y-6">
      {list.loading && !list.data ? (
        <p className="text-sm text-fg-muted">Loading…</p>
      ) : !list.data || list.data.length === 0 ? (
        <EmptyState icon={History} title="No assessments stored yet" action={<Link className="text-xs text-accent hover:underline" href="/inspect/scanner">Run a scan</Link>} />
      ) : (
        <DataTable data={list.data} columns={columns} getRowId={(r) => r.id} onRowClick={(r) => setSel(r.id)} maxHeight={480} />
      )}
      {sel && (
        <div className="space-y-3">
          <div className="flex items-center justify-between">
            <h2 className="text-sm font-semibold text-fg">Assessment detail</h2>
            <div className="flex gap-2">
              <a className={buttonVariants({ size: "sm" })} href={exportUrls.assessment(sel, "markdown")} download>
                <Download /> Markdown report
              </a>
              <Button size="sm" variant="ghost" onClick={() => setSel(null)} aria-label="Close detail">
                <X />
              </Button>
            </div>
          </div>
          <Async state={detail}>{(a) => <AssessmentView a={a} />}</Async>
        </div>
      )}
    </div>
  );
}
