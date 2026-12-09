"use client";

import * as React from "react";
import { Play, Square, Loader2 } from "lucide-react";
import { api } from "@/lib/api";
import { useApi } from "@/lib/hooks";
import { useJob } from "@/lib/use-job";
import type { CongestionResult } from "@/lib/types";
import { fmtBps, fmtNum } from "@/lib/format";
import { Card, CardBody, CardHeader } from "@/components/ui/card";
import { Button } from "@/components/ui/button";
import { Field, Select } from "@/components/ui/form";
import { Badge } from "@/components/ui/badge";
import { Callout, Progress } from "@/components/ui/misc";
import { CapabilityGate } from "@/components/px/capability-gate";
import { ErrorState } from "@/components/px/states";
import { Val } from "@/components/px/value";
import { SimpleLine } from "@/components/viz/charts";

type Algo = "cubic" | "bbr" | "reno" | "default";

export function CongestionLab() {
  return (
    <CapabilityGate capability={["lab_worker", "netns", "netem"]} feature="The Congestion Control Lab">
      <CongestionInner />
    </CapabilityGate>
  );
}

function CongestionInner() {
  const profiles = useApi(() => api.labProfiles(), []);
  const [protocol, setProtocol] = React.useState<"tcp" | "quic">("tcp");
  const [algorithm, setAlgorithm] = React.useState<Algo>("cubic");
  const [profileSel, setProfile] = React.useState("");
  const job = useJob();
  const [result, setResult] = React.useState<CongestionResult | null>(null);
  const [resErr, setResErr] = React.useState<string | null>(null);
  const running = job.status === "queued" || job.status === "running";

  const profile = profileSel || profiles.data?.[0]?.id || "";

  React.useEffect(() => {
    if (job.status !== "completed" || !job.job) return;
    const id = job.resultId ?? job.job.resultId ?? job.job.id;
    let alive = true;
    api
      .congestionResult(id)
      .then((r) => alive && setResult(r))
      .catch((e) => alive && setResErr(e instanceof Error ? e.message : "Could not load result"));
    return () => {
      alive = false;
    };
  }, [job.status, job.resultId, job.job]);

  const live = job.metrics.map((m) => ({ t: Math.round(m.t) / 1000, throughput: m.throughputBps === null ? null : m.throughputBps / 1e6, rtt: m.latencyMs }));
  const series = result?.series.map((s) => ({
    t: Math.round(s.t) / 1000,
    throughput: s.throughputBps === null ? null : s.throughputBps / 1e6,
    rtt: s.rttMs,
    cwnd: s.cwndBytes === null ? null : s.cwndBytes / 1024,
    inflight: s.bytesInFlight === null ? null : s.bytesInFlight / 1024,
  }));

  return (
    <div className="space-y-6">
      <Card>
        <CardHeader title="Run" description="Controlled laboratory traffic only." />
        <CardBody className="grid gap-3 md:grid-cols-[1fr_1fr_1fr_auto] md:items-end">
          <Field label="Transport" htmlFor="cc-proto">
            <Select id="cc-proto" value={protocol} onChange={(e) => setProtocol(e.target.value as "tcp" | "quic")}>
              <option value="tcp">TCP</option>
              <option value="quic">QUIC</option>
            </Select>
          </Field>
          <Field label="Algorithm" htmlFor="cc-algo" hint="Only reported as active if verified via runtime configuration or telemetry.">
            <Select id="cc-algo" value={algorithm} onChange={(e) => setAlgorithm(e.target.value as Algo)}>
              <option value="cubic">CUBIC</option>
              <option value="bbr">BBR (where supported)</option>
              <option value="reno">Reno / NewReno</option>
              <option value="default">Implementation default</option>
            </Select>
          </Field>
          <Field label="Network profile" htmlFor="cc-prof">
            <Select id="cc-prof" value={profile} onChange={(e) => setProfile(e.target.value)}>
              {profiles.data?.map((p) => (
                <option key={p.id} value={p.id}>
                  {p.name}
                </option>
              ))}
            </Select>
          </Field>
          <div className="flex gap-2">
            <Button
              variant="primary"
              disabled={running || !profile}
              onClick={() => {
                setResult(null);
                setResErr(null);
                job.start(() => api.startCongestion({ protocol, algorithm, profile }));
              }}
            >
              {running ? <Loader2 className="animate-spin" /> : <Play />} Run
            </Button>
            <Button variant="danger" disabled={!running} onClick={job.cancel}>
              <Square /> Cancel
            </Button>
          </div>
        </CardBody>
      </Card>
      {profiles.error && <ErrorState error={profiles.error} compact />}
      {job.apiError && <ErrorState error={job.apiError} compact />}
      {job.error && <Callout tone="bad">{job.error}</Callout>}
      {resErr && <Callout tone="bad">{resErr}</Callout>}
      {running && (
        <Card>
          <CardHeader title="Live" />
          <CardBody className="space-y-3">
            <Progress value={job.progress} />
            {live.length > 1 && (
              <SimpleLine data={live} x="t" series={[{ key: "throughput", label: "Mbit/s", color: "var(--accent)" }]} height={200} label="Live throughput" />
            )}
          </CardBody>
        </Card>
      )}
      {result && series && (
        <div className="space-y-4">
          <div className="flex flex-wrap items-center gap-2">
            <Badge tone={result.algorithmVerified ? "ok" : "warn"}>
              {result.protocol.toUpperCase()} · {result.algorithm} {result.algorithmVerified ? "(verified active)" : "(not verified — treat as requested only)"}
            </Badge>
            <span className="text-xs text-fg-muted">
              Goodput <Val v={fmtBps(result.summary.goodputBps)} compact /> · retransmissions <Val v={fmtNum(result.summary.retransmissions)} compact />
            </span>
          </div>
          <div className="grid gap-4 lg:grid-cols-2">
            <Card>
              <CardHeader title="Throughput (Mbit/s)" />
              <CardBody>
                <SimpleLine data={series} x="t" series={[{ key: "throughput", label: "throughput", color: "var(--accent)" }]} height={200} label="Throughput over time" />
              </CardBody>
            </Card>
            <Card>
              <CardHeader title="Round-trip time (ms)" description="Queue-induced latency shows up as RTT rising above the base delay." />
              <CardBody>
                <SimpleLine data={series} x="t" series={[{ key: "rtt", label: "RTT", color: "var(--info)" }]} height={200} label="RTT over time" />
              </CardBody>
            </Card>
            <Card className="lg:col-span-2">
              <CardHeader title="Congestion window and bytes in flight (KiB)" description="Only where the implementation exposes them (qlog for QUIC, TCP_INFO for TCP)." />
              <CardBody>
                {series.every((s) => s.cwnd === null && s.inflight === null) ? (
                  <p className="text-sm text-fg-muted">Not exposed by this implementation for this run.</p>
                ) : (
                  <SimpleLine
                    data={series}
                    x="t"
                    series={[
                      { key: "cwnd", label: "cwnd", color: "var(--p-tls)" },
                      { key: "inflight", label: "bytes in flight", color: "var(--p-tcp)" },
                    ]}
                    height={220}
                    label="Congestion window over time"
                  />
                )}
              </CardBody>
            </Card>
          </div>
          {result.notes.length > 0 && (
            <ul className="list-disc space-y-1 pl-4 text-xs text-fg-muted">
              {result.notes.map((n, i) => (
                <li key={i}>{n}</li>
              ))}
            </ul>
          )}
        </div>
      )}
      <Callout tone="info" title="Interpretation">
        QUIC performance depends on the implementation, its congestion controller, network conditions and application behaviour. quic-go&apos;s controller
        and Linux TCP&apos;s are different code; compare trends, not just headline numbers.
      </Callout>
    </div>
  );
}
