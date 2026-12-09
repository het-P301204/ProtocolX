"use client";

import * as React from "react";
import { ScanSearch } from "lucide-react";
import { api } from "@/lib/api";
import { useAction } from "@/lib/hooks";
import { Card, CardBody } from "@/components/ui/card";
import { TargetForm } from "@/components/px/target-form";
import { ErrorState, EmptyState } from "@/components/px/states";
import { AssessmentView } from "./assessment-view";

export function Scanner() {
  const scan = useAction((t: string) => api.scan(t));
  return (
    <div className="space-y-6">
      <Card>
        <CardBody className="space-y-3">
          <TargetForm onSubmit={(t) => scan.run(t)} loading={scan.loading} submitLabel="Assess" allowLab />
          <p className="text-[11px] text-fg-faint">
            Low-impact checks only: one DNS lookup set, single bounded HTTPS requests per protocol, one QUIC connection attempt. No port scanning, no
            exploitation. Private, loopback, link-local, metadata and reserved destinations are refused; redirects are re-validated.
          </p>
        </CardBody>
      </Card>
      {scan.loading && (
        <div className="rounded-lg border border-line bg-panel p-6 text-sm text-fg-muted" aria-live="polite">
          Assessing… DNS, TLS, HTTP/1.1, HTTP/2 and a real QUIC/HTTP/3 attempt are running. This usually takes 5–20 seconds.
        </div>
      )}
      {scan.error && <ErrorState error={scan.error} />}
      {scan.data ? (
        <AssessmentView a={scan.data} />
      ) : (
        !scan.loading && !scan.error && (
          <EmptyState icon={ScanSearch} title="Enter a public website to assess">
            Results are stored in Assessment History and feed the dashboard, control mapping and migration advisor.
          </EmptyState>
        )
      )}
    </div>
  );
}
