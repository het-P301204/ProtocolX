"use client";

import * as React from "react";
import { api } from "@/lib/api";
import { useApi } from "@/lib/hooks";
import { Card, CardBody, CardHeader } from "@/components/ui/card";
import { Table, THead, TBody, TR, TH, TD } from "@/components/ui/table";
import { Async } from "@/components/px/states";
import { AssessmentView } from "@/features/inspect/assessment-view";
import { AssessmentPicker, useAssessmentChoice } from "./picker";

export function TransportAssessment() {
  const choice = useAssessmentChoice();
  const a = useApi(choice.id ? () => api.assessment(choice.id) : null, [choice.id]);
  return (
    <div className="space-y-6">
      <AssessmentPicker choice={choice} />
      {choice.id && <Async state={a}>{(d) => <AssessmentView a={d} />}</Async>}
      <Methodology />
    </div>
  );
}

function Methodology() {
  const scores = [
    { name: "Score A — Transport Security", rows: [["TLS configuration", 30], ["Certificate validation", 25], ["Secure cryptographic configuration", 20], ["HTTPS enforcement indicators", 15], ["Supporting security controls", 10]] },
    { name: "Score B — Protocol Modernisation", rows: [["Modern HTTP protocol support", 30], ["Modern TLS capability", 25], ["QUIC and HTTP/3 interoperability", 25], ["Hybrid PQ-TLS capability", 20]] },
    { name: "Score C — Network Privacy", rows: [["ECH capability and verified negotiation", 35], ["Observed DNS transport protection", 25], ["TLS privacy configuration", 20], ["Other metadata protection indicators", 20]] },
  ] as const;
  return (
    <Card>
      <CardHeader title="Scoring methodology" description="Custom ProtocolX methodology. Not an official, regulatory or certification score." />
      <CardBody className="grid gap-6 lg:grid-cols-3">
        {scores.map((s) => (
          <div key={s.name}>
            <p className="mb-2 text-xs font-semibold text-fg">{s.name}</p>
            <Table>
              <THead>
                <TR>
                  <TH>Category</TH>
                  <TH className="text-right">Weight</TH>
                </TR>
              </THead>
              <TBody>
                {s.rows.map(([k, w]) => (
                  <TR key={k}>
                    <TD className="text-xs">{k}</TD>
                    <TD className="text-right font-mono text-xs">{w}%</TD>
                  </TR>
                ))}
              </TBody>
            </Table>
          </div>
        ))}
        <ul className="list-disc space-y-1 pl-4 text-xs text-fg-muted lg:col-span-3">
          <li>Unknown information never earns points automatically, and unobservable information is not treated as a confirmed failure — it reduces coverage.</li>
          <li>Severity is evidence-based: a missing optional feature (HTTP/3, ECH) is never rated critical.</li>
          <li>DNS transport privacy depends partly on the client and resolver; it is not attributed solely to the assessed website.</li>
        </ul>
      </CardBody>
    </Card>
  );
}
