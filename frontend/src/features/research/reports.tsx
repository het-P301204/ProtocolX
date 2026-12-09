"use client";

import * as React from "react";
import Link from "next/link";
import { FileText } from "lucide-react";
import { api, exportUrls } from "@/lib/api";
import { useApi } from "@/lib/hooks";
import { fmtDate, humanize } from "@/lib/format";
import { Card } from "@/components/ui/card";
import { Table, THead, TBody, TR, TH, TD } from "@/components/ui/table";
import { Async, EmptyState } from "@/components/px/states";
import type { ReportEntry } from "@/lib/types";

function hrefFor(r: ReportEntry, format: string): string | null {
  if (r.kind === "assessment") return exportUrls.assessment(r.id, format as "json" | "markdown" | "csv" | "risklattice");
  if (r.kind === "benchmark") return exportUrls.bench(r.id, format as "csv" | "json");
  if (r.kind === "session") return exportUrls.sessionTrace(r.id);
  return null;
}

export function Reports() {
  const reports = useApi(() => api.reports(), []);
  return (
    <Async state={reports}>
      {(list) =>
        list.length === 0 ? (
          <EmptyState icon={FileText} title="No reports yet" action={<Link className="text-xs text-accent hover:underline" href="/inspect/scanner">Assess a website</Link>}>
            Assessments, benchmark runs and laboratory sessions become exportable reports.
          </EmptyState>
        ) : (
          <Card>
            <Table>
              <THead>
                <TR>
                  <TH>Created</TH>
                  <TH>Kind</TH>
                  <TH>Target</TH>
                  <TH>Download</TH>
                </TR>
              </THead>
              <TBody>
                {list.map((r) => (
                  <TR key={`${r.kind}-${r.id}`}>
                    <TD className="whitespace-nowrap text-xs">{fmtDate(r.createdAt)}</TD>
                    <TD className="text-xs">{humanize(r.kind)}</TD>
                    <TD className="font-mono text-xs">{r.target}</TD>
                    <TD className="space-x-3">
                      {r.formats.map((f) => {
                        const href = hrefFor(r, f);
                        const label = f === "risklattice" ? "RiskLattice" : f.toUpperCase();
                        return href ? (
                          <a key={f} href={href} download className="text-xs text-accent hover:underline">
                            {label}
                          </a>
                        ) : (
                          <span key={f} className="text-xs text-fg-faint" title="No download endpoint for this report kind">
                            {label}
                          </span>
                        );
                      })}
                    </TD>
                  </TR>
                ))}
              </TBody>
            </Table>
          </Card>
        )
      }
    </Async>
  );
}
