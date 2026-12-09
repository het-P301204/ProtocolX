"use client";

import * as React from "react";
import { Shuffle, Loader2, Wifi, Signal } from "lucide-react";
import { api } from "@/lib/api";
import { useAction } from "@/lib/hooks";
import { fmtBytes, fmtMs } from "@/lib/format";
import { sortByTime } from "@/lib/events";
import { Card, CardBody, CardHeader } from "@/components/ui/card";
import { Button } from "@/components/ui/button";
import { Slider } from "@/components/ui/slider";
import { Badge } from "@/components/ui/badge";
import { Callout, KV } from "@/components/ui/misc";
import { CapabilityGate } from "@/components/px/capability-gate";
import { ErrorState, EmptyState } from "@/components/px/states";
import { Val, Bool } from "@/components/px/value";
import { SequenceDiagram } from "@/components/viz/handshake-views";
import type { MigrationResult } from "@/lib/types";

export function MigrationLab() {
  return (
    <CapabilityGate capability="quic" feature="The Connection Migration Lab">
      <MigrationInner />
    </CapabilityGate>
  );
}

function MigrationInner() {
  const [after, setAfter] = React.useState(1500);
  const run = useAction((ms: number) => api.runMigration(ms));
  return (
    <div className="space-y-6">
      <Card>
        <CardHeader title="Experiment" description="Establish a QUIC connection, start a sustained transfer, switch the client to a second path, and observe what survives." />
        <CardBody className="grid gap-4 md:grid-cols-[1fr_auto] md:items-end">
          <Slider id="mig-after" label="Switch path after" value={after} min={200} max={10_000} step={100} unit="ms" onChange={setAfter} />
          <Button variant="primary" onClick={() => run.run(after)} disabled={run.loading}>
            {run.loading ? <Loader2 className="animate-spin" /> : <Shuffle />} Run migration experiment
          </Button>
        </CardBody>
      </Card>
      <PathsDiagram result={run.data} />
      {run.error && <ErrorState error={run.error} />}
      {run.data ? <MigrationResultView r={run.data} /> : !run.loading && <EmptyState icon={Shuffle} title="No experiment run yet" />}
      <Callout tone="info" title="What counts as migration">
        Network A (Wi-Fi-like) and Network B (cellular-like) are simulated laboratory paths, not real carrier networks. ProtocolX only reports a migration
        when the same QUIC connection continued on the new path, with path validation (PATH_CHALLENGE / PATH_RESPONSE) where observable. Data resuming
        over a new connection is reported as a new connection, not as migration.
      </Callout>
    </div>
  );
}

function PathsDiagram({ result }: { result: MigrationResult | null }) {
  const active = result ? (result.migrated ? "B" : "A") : null;
  return (
    <div className="grid gap-3 rounded-lg border border-line bg-bg-sunken bg-grid p-4 sm:grid-cols-[1fr_auto_1fr] sm:items-center">
      <div className="rounded-md border border-line-strong bg-panel p-3 text-center text-sm">Client</div>
      <div className="flex flex-col gap-2">
        {[
          { id: "A", label: result?.pathA ?? "Network A · Wi-Fi-like", icon: Wifi },
          { id: "B", label: result?.pathB ?? "Network B · cellular-like", icon: Signal },
        ].map((p) => {
          const Icon = p.icon;
          return (
            <div key={p.id} className={`flex items-center gap-2 rounded border px-3 py-1.5 text-xs ${active === p.id ? "border-accent text-accent" : "border-line text-fg-muted"}`}>
              <Icon className="size-3.5" /> <span className="font-mono">{p.label}</span>
            </div>
          );
        })}
      </div>
      <div className="rounded-md border border-line-strong bg-panel p-3 text-center text-sm">Server</div>
    </div>
  );
}

function MigrationResultView({ r }: { r: MigrationResult }) {
  const verdict = !r.supported
    ? { tone: "warn" as const, label: "Migration not supported by the selected client/server" }
    : r.migrated
      ? { tone: "ok" as const, label: "Connection migrated — same connection continued on the new path" }
      : r.newConnection
        ? { tone: "warn" as const, label: "Not migrated — a new connection was established" }
        : { tone: "bad" as const, label: "Connection did not survive the path change" };
  return (
    <div className="space-y-4">
      <Badge tone={verdict.tone} className="text-xs">{verdict.label}</Badge>
      <div className="grid gap-4 lg:grid-cols-2">
        <Card>
          <CardHeader title="QUIC" />
          <CardBody>
            <KV
              items={[
                ["Original path", <span key="a" className="font-mono text-xs">{r.pathA}</span>],
                ["New path", <span key="b" className="font-mono text-xs">{r.pathB}</span>],
                ["Interruption", <Val key="i" v={fmtMs(r.interruptionMs)} />],
                ["Bytes before switch", fmtBytes(r.bytesBefore)],
                ["Bytes after switch", fmtBytes(r.bytesAfter)],
                ["Path validated", <Bool key="v" v={r.pathValidated} />],
                ["Evidence", r.evidence],
              ]}
            />
          </CardBody>
        </Card>
        <Card>
          <CardHeader title="Comparable TCP session" />
          <CardBody>
            {r.tcpComparison ? (
              <KV
                items={[
                  ["Survived path change", <Bool key="s" v={r.tcpComparison.survived} />],
                  ["Reconnect time", <Val key="r" v={fmtMs(r.tcpComparison.reconnectMs)} />],
                  ["Note", r.tcpComparison.note],
                ]}
              />
            ) : (
              <Val v={null} />
            )}
          </CardBody>
        </Card>
      </div>
      {r.events.length > 0 && (
        <Card>
          <CardHeader title="Path events" />
          <CardBody>
            <SequenceDiagram events={sortByTime(r.events)} cursor={r.events.length - 1} />
          </CardBody>
        </Card>
      )}
      {r.notes.length > 0 && (
        <ul className="list-disc space-y-1 pl-4 text-xs text-fg-muted">
          {r.notes.map((n, i) => (
            <li key={i}>{n}</li>
          ))}
        </ul>
      )}
    </div>
  );
}
