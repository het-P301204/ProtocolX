"use client";

import * as React from "react";
import { ExternalLink } from "lucide-react";
import { REFERENCES, type RefStatus } from "@/lib/reference";
import { Input } from "@/components/ui/form";
import { Badge } from "@/components/ui/badge";
import { Tabs } from "@/components/ui/tabs";
import { Callout } from "@/components/ui/misc";
import { Table, THead, TBody, TR, TH, TD } from "@/components/ui/table";

const tone = (s: RefStatus) =>
  s === "Internet Standard" || s === "Proposed Standard" || s === "NIST standard" ? "ok" : s === "Internet-Draft" ? "warn" : s === "verify" ? "info" : "neutral";

export function ReferenceLibrary() {
  const [q, setQ] = React.useState("");
  const [scope, setScope] = React.useState<"core" | "all">("core");
  const areas = [...new Set(REFERENCES.map((r) => r.area))];
  const [area, setArea] = React.useState<string>("all");
  const rows = REFERENCES.filter(
    (r) =>
      (scope === "all" || r.core) &&
      (area === "all" || r.area === area) &&
      (!q || `${r.name} ${r.id} ${r.note ?? ""}`.toLowerCase().includes(q.toLowerCase())),
  );
  return (
    <div className="space-y-4">
      <Callout tone="info" title="Final standards vs drafts">
        Proposed and Internet Standards are final RFCs. Internet-Drafts are work in progress and may change. Entries marked “verify” use the identifier from
        the ProtocolX specification; confirm their publication status at rfc-editor.org before citing them.
      </Callout>
      <div className="flex flex-wrap items-center gap-3">
        <Tabs size="sm" value={scope} onChange={setScope} items={[{ value: "core", label: "Core specification" }, { value: "all", label: "Including related" }]} />
        <select aria-label="Area" className="h-8 rounded border border-line-strong bg-bg-sunken px-2 text-xs text-fg" value={area} onChange={(e) => setArea(e.target.value)}>
          <option value="all">All areas</option>
          {areas.map((a) => (
            <option key={a}>{a}</option>
          ))}
        </select>
        <Input value={q} onChange={(e) => setQ(e.target.value)} placeholder="Search…" className="h-8 max-w-xs text-xs" aria-label="Search references" />
      </div>
      <div className="rounded-lg border border-line bg-panel">
        <Table>
          <THead>
            <TR>
              <TH>Area</TH>
              <TH>Specification</TH>
              <TH>Identifier</TH>
              <TH>Status</TH>
              <TH>Notes</TH>
            </TR>
          </THead>
          <TBody>
            {rows.map((r) => (
              <TR key={r.id}>
                <TD className="text-xs text-fg-muted">{r.area}</TD>
                <TD>{r.name}</TD>
                <TD className="whitespace-nowrap font-mono text-xs">
                  {r.url ? (
                    <a href={r.url} target="_blank" rel="noreferrer noopener" className="inline-flex items-center gap-1 text-accent hover:underline">
                      {r.id} <ExternalLink className="size-3" />
                    </a>
                  ) : (
                    r.id
                  )}
                </TD>
                <TD><Badge tone={tone(r.status)}>{r.status === "verify" ? "verify status" : r.status}</Badge></TD>
                <TD className="text-xs text-fg-muted">{r.note}</TD>
              </TR>
            ))}
          </TBody>
        </Table>
      </div>
    </div>
  );
}
