"use client";

import * as React from "react";
import { api } from "@/lib/api";
import { useApi } from "@/lib/hooks";
import { Card, CardBody, CardHeader } from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { Async } from "@/components/px/states";
import { AssessmentPicker, useAssessmentChoice } from "./picker";

export function MigrationAdvisor() {
  const choice = useAssessmentChoice();
  const advice = useApi(choice.id ? () => api.advice(choice.id) : null, [choice.id]);
  return (
    <div className="space-y-6">
      <AssessmentPicker choice={choice} />
      {choice.id && (
        <Async state={advice}>
          {(a) =>
            a.phases.length === 0 ? (
              <p className="text-sm text-fg-muted">No recommendations — the assessment raised nothing actionable.</p>
            ) : (
              <ol className="relative space-y-6 border-l border-line-strong pl-6">
                {a.phases.map((p, i) => (
                  <li key={p.name}>
                    <span className="absolute -left-[9px] mt-1 flex size-4 items-center justify-center rounded-full border border-accent bg-bg font-mono text-[9px] text-accent">{i + 1}</span>
                    <Card>
                      <CardHeader title={p.name} description={`${p.items.length} recommendation${p.items.length === 1 ? "" : "s"}`} />
                      <CardBody className="space-y-3">
                        {[...p.items]
                          .sort((x, y) => x.priority - y.priority)
                          .map((it) => (
                            <div key={it.title} className="rounded-md border border-line bg-bg-sunken p-3">
                              <div className="flex flex-wrap items-center justify-between gap-2">
                                <p className="text-sm font-medium text-fg">{it.title}</p>
                                <div className="flex gap-1.5">
                                  <Badge>priority {it.priority}</Badge>
                                  <Badge tone={it.effort === "low" ? "ok" : it.effort === "medium" ? "warn" : "bad"}>{it.effort} effort</Badge>
                                </div>
                              </div>
                              <p className="mt-1 text-xs text-fg-muted">{it.rationale}</p>
                            </div>
                          ))}
                      </CardBody>
                    </Card>
                  </li>
                ))}
              </ol>
            )
          }
        </Async>
      )}
      <p className="text-[11px] text-fg-faint">
        Recommendations separate mandatory security fixes from optional modernisation. Adopting HTTP/3 or ECH is a modernisation choice, not a
        compliance requirement.
      </p>
    </div>
  );
}
