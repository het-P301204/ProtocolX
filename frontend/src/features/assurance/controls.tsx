"use client";

import * as React from "react";
import { api } from "@/lib/api";
import { useApi } from "@/lib/hooks";
import { Card, CardBody, CardHeader } from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { Callout } from "@/components/ui/misc";
import { Table, THead, TBody, TR, TH, TD } from "@/components/ui/table";
import { Async } from "@/components/px/states";
import { AssessmentPicker, useAssessmentChoice } from "./picker";
import type { ControlStatus } from "@/lib/types";

const STATUS_TONE: Record<ControlStatus["status"], "ok" | "bad" | "warn" | "neutral"> = {
  supported: "ok",
  gap: "bad",
  partial: "warn",
  not_assessed: "neutral",
};

export function ControlMapping() {
  const catalogue = useApi(() => api.controls(), []);
  const choice = useAssessmentChoice();
  const status = useApi(choice.id ? () => api.assessmentControls(choice.id) : null, [choice.id]);
  return (
    <div className="space-y-6">
      <Callout tone="info" title="Technical evidence, not a compliance verdict">
        ProtocolX maps verified technical observations to potentially relevant control areas. An external transport assessment cannot establish that an
        organisation complies with any framework. For governance workflows, export to RiskLattice-compatible JSON from an assessment.
      </Callout>
      <AssessmentPicker choice={choice} />
      {choice.id && (
        <Async state={status}>
          {(rows) => (
            <Card>
              <CardHeader title="Control status for this assessment" description={`${rows.filter((r) => r.status === "gap").length} gaps · ${rows.filter((r) => r.status === "not_assessed").length} not assessed`} />
              <CardBody>
                <Table>
                  <THead>
                    <TR>
                      <TH>Control</TH>
                      <TH>Framework</TH>
                      <TH>Status</TH>
                      <TH>Supporting findings</TH>
                    </TR>
                  </THead>
                  <TBody>
                    {rows.map((r) => (
                      <TR key={`${r.framework}-${r.controlId}`}>
                        <TD>
                          <span className="font-mono text-xs text-fg-muted">{r.controlId}</span>
                          <span className="block text-sm">{r.title}</span>
                        </TD>
                        <TD className="text-xs">{r.framework}</TD>
                        <TD><Badge tone={STATUS_TONE[r.status]}>{r.status.replace(/_/g, " ")}</Badge></TD>
                        <TD className="font-mono text-[11px] text-fg-muted">{r.findings.join(", ") || "—"}</TD>
                      </TR>
                    ))}
                  </TBody>
                </Table>
              </CardBody>
            </Card>
          )}
        </Async>
      )}
      <Async state={catalogue}>
        {(c) => (
          <div className="grid gap-4 lg:grid-cols-2">
            {c.frameworks.map((f) => (
              <Card key={f.id}>
                <CardHeader title={f.name} description={`${f.controls.length} mapped control areas`} />
                <CardBody>
                  <ul className="space-y-2">
                    {f.controls.map((ctl) => (
                      <li key={ctl.id} className="text-sm">
                        <span className="font-mono text-xs text-accent">{ctl.id}</span> <span className="text-fg">{ctl.title}</span>
                        <p className="text-xs text-fg-muted">{ctl.description}</p>
                      </li>
                    ))}
                  </ul>
                </CardBody>
              </Card>
            ))}
            {c.mappings.length > 0 && (
              <Card className="lg:col-span-2">
                <CardHeader title="Finding rule → control mapping" />
                <CardBody>
                  <Table>
                    <THead>
                      <TR>
                        <TH>Finding rule</TH>
                        <TH>Controls</TH>
                      </TR>
                    </THead>
                    <TBody>
                      {c.mappings.map((m) => (
                        <TR key={m.findingRule}>
                          <TD className="font-mono text-xs">{m.findingRule}</TD>
                          <TD className="font-mono text-xs text-fg-muted">{m.controls.join(", ")}</TD>
                        </TR>
                      ))}
                    </TBody>
                  </Table>
                </CardBody>
              </Card>
            )}
          </div>
        )}
      </Async>
    </div>
  );
}
