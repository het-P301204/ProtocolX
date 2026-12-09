"use client";

import * as React from "react";
import { Play, Square, RotateCcw, Save, FolderOpen, Download, Loader2 } from "lucide-react";
import { api } from "@/lib/api";
import { useApi, useLocalStorage, downloadJSON } from "@/lib/hooks";
import { useJob } from "@/lib/use-job";
import type { HttpProto, Impairment, NetSimRequest, NetSimResult, Workload } from "@/lib/types";
import {
  DEFAULT_IMPAIRMENT,
  DEFAULT_WORKLOAD,
  IMPAIRMENT_LIMITS as L,
  PAYLOAD_PRESETS,
  WORKLOAD_LIMITS as WL,
  oneWayFromTargetRtt,
  targetRttFromOneWay,
  validateImpairment,
  validateWorkload,
} from "@/lib/lab-limits";
import { fmtBps, fmtBytes, fmtDuration, fmtKbit, fmtMs, fmtNum, fmtPct, protoLabel } from "@/lib/format";
import { protoColor } from "@/lib/protocols";
import { Card, CardBody, CardHeader } from "@/components/ui/card";
import { Button } from "@/components/ui/button";
import { Slider } from "@/components/ui/slider";
import { Tabs } from "@/components/ui/tabs";
import { Field, Input, Select } from "@/components/ui/form";
import { Switch } from "@/components/ui/switch";
import { Callout, Progress, KV } from "@/components/ui/misc";
import { Badge } from "@/components/ui/badge";
import { Table, THead, TBody, TR, TH, TD } from "@/components/ui/table";
import { CapabilityGate } from "@/components/px/capability-gate";
import { ErrorState } from "@/components/px/states";
import { Val } from "@/components/px/value";
import { StatsTable } from "@/components/px/stats-table";
import { NetPath } from "@/components/viz/net-path";
import { SimpleLine } from "@/components/viz/charts";

interface SavedConfig {
  name: string;
  protocol: HttpProto;
  profileId?: string;
  impairment: Impairment;
  workload: Workload;
}

export function NetSimLab() {
  return (
    <CapabilityGate capability={["lab_worker", "netns", "netem"]} feature="The Network Simulation Lab">
      <NetSimInner />
    </CapabilityGate>
  );
}

function NetSimInner() {
  const profiles = useApi(() => api.labProfiles(), []);
  const [protocol, setProtocol] = React.useState<HttpProto>("h3");
  const [profileId, setProfileId] = React.useState<string>("custom");
  const [imp, setImp] = React.useState<Impairment>(DEFAULT_IMPAIRMENT);
  const [wl, setWl] = React.useState<Workload>(DEFAULT_WORKLOAD);
  const [saved, setSaved] = useLocalStorage<SavedConfig[]>("px-netsim-configs", []);
  const [lastReq, setLastReq] = React.useState<NetSimRequest | null>(null);
  const job = useJob();
  const [result, setResult] = React.useState<NetSimResult | null>(null);
  const [resultErr, setResultErr] = React.useState<string | null>(null);
  const [now, setNow] = React.useState(() => Date.now());

  const errors = [...validateImpairment(imp), ...validateWorkload(wl)];
  const running = job.status === "queued" || job.status === "running";

  React.useEffect(() => {
    if (!running) return;
    const t = window.setInterval(() => setNow(Date.now()), 500);
    return () => window.clearInterval(t);
  }, [running]);

  // Fetch the stored result after completion.
  React.useEffect(() => {
    if (job.status !== "completed" || !job.job) return;
    const id = job.resultId ?? job.job.resultId ?? job.job.id;
    let alive = true;
    api
      .experiment(id)
      .then((r) => alive && setResult(r))
      .catch((e) => alive && setResultErr(e instanceof Error ? e.message : "Could not load result"));
    return () => {
      alive = false;
    };
  }, [job.status, job.resultId, job.job]);

  const applyProfile = (id: string) => {
    setProfileId(id);
    const p = profiles.data?.find((x) => x.id === id);
    if (p) setImp({ ...p.impairment });
  };
  const setI = <K extends keyof Impairment>(k: K, v: Impairment[K]) => {
    setImp((x) => ({ ...x, [k]: v }));
    setProfileId("custom");
  };
  const setW = <K extends keyof Workload>(k: K, v: Workload[K]) => setWl((x) => ({ ...x, [k]: v }));

  const start = (req?: NetSimRequest) => {
    const r: NetSimRequest = req ?? {
      protocol,
      profileId: profileId === "custom" ? undefined : profileId,
      impairment: imp,
      workload: wl,
    };
    setLastReq(r);
    setResult(null);
    setResultErr(null);
    job.start(() => api.startExperiment(r));
  };

  const latest = job.metrics[job.metrics.length - 1];
  const startedAt = job.job?.startedAt ? new Date(job.job.startedAt).getTime() : null;
  const elapsed = startedAt ? ((job.status === "running" || job.status === "queued" ? now : job.job?.finishedAt ? new Date(job.job.finishedAt).getTime() : now) - startedAt) / 1000 : null;

  const chartData = React.useMemo(
    () =>
      job.metrics.map((m) => ({
        t: Math.round(m.t / 100) / 10,
        latency: m.latencyMs,
        throughput: m.throughputBps === null ? null : m.throughputBps / 1e6,
      })),
    [job.metrics],
  );

  return (
    <div className="space-y-4">
      <div className="grid gap-4 xl:grid-cols-[320px_minmax(0,1fr)_280px]">
        {/* LEFT: configuration */}
        <Card className="xl:row-span-2">
          <CardHeader title="Experiment configuration" description="Typed, range-checked parameters. No shell input is accepted." />
          <CardBody className="space-y-5">
            <div>
              <p className="mb-1 text-xs font-medium text-fg-muted">Protocol</p>
              <Tabs
                value={protocol}
                onChange={setProtocol}
                ariaLabel="Protocol"
                items={[
                  { value: "h1", label: "HTTP/1.1" },
                  { value: "h2", label: "HTTP/2" },
                  { value: "h3", label: "HTTP/3" },
                ]}
              />
            </div>
            <Field label="Network profile" htmlFor="ns-profile" hint="Presets are illustrative laboratory conditions, not real-world measurements.">
              <Select id="ns-profile" value={profileId} onChange={(e) => applyProfile(e.target.value)} disabled={profiles.loading}>
                <option value="custom">Custom configuration</option>
                {profiles.data?.map((p) => (
                  <option key={p.id} value={p.id}>
                    {p.name}
                  </option>
                ))}
              </Select>
            </Field>
            {profiles.error && <ErrorState error={profiles.error} compact />}
            {profileId !== "custom" && (
              <p className="text-[11px] text-fg-muted">{profiles.data?.find((p) => p.id === profileId)?.description}</p>
            )}

            <fieldset className="space-y-4">
              <legend className="mb-2 text-xs font-semibold text-fg">Network conditions</legend>
              <Slider
                id="ns-delay"
                label="One-way latency (each direction)"
                value={imp.delayMs}
                {...L.delayMs}
                unit="ms"
                onChange={(v) => setI("delayMs", v)}
                hint={`Configured RTT contribution ≈ ${targetRttFromOneWay(imp.delayMs)} ms (2 × one-way). Observed RTT is measured separately.`}
              />
              <Field label="…or set a target round-trip latency" htmlFor="ns-rtt">
                <Input
                  id="ns-rtt"
                  type="number"
                  min={0}
                  max={L.delayMs.max * 2}
                  value={targetRttFromOneWay(imp.delayMs)}
                  onChange={(e) => setI("delayMs", oneWayFromTargetRtt(Number(e.target.value)))}
                  className="font-mono"
                />
              </Field>
              <Slider id="ns-jitter" label="Jitter" value={imp.jitterMs} {...L.jitterMs} unit="ms" onChange={(v) => setI("jitterMs", v)} />
              <Slider id="ns-loss" label="Packet loss" value={imp.lossPct} {...L.lossPct} unit="%" onChange={(v) => setI("lossPct", v)} />
              <Slider id="ns-dup" label="Packet duplication" value={imp.duplicatePct} {...L.duplicatePct} unit="%" onChange={(v) => setI("duplicatePct", v)} />
              <Slider id="ns-reorder" label="Packet reordering" value={imp.reorderPct} {...L.reorderPct} unit="%" onChange={(v) => setI("reorderPct", v)} />
              <RateControl label="Download bandwidth" value={imp.rateKbitDown} onChange={(v) => setI("rateKbitDown", v)} id="ns-down" />
              <RateControl label="Upload bandwidth" value={imp.rateKbitUp} onChange={(v) => setI("rateKbitUp", v)} id="ns-up" />
              <div>
                <Switch
                  checked={imp.queueLimitPackets !== null}
                  onChange={(on) => setI("queueLimitPackets", on ? 1000 : null)}
                  label="Limit queue length"
                />
                {imp.queueLimitPackets !== null && (
                  <div className="mt-2">
                    <Slider
                      id="ns-queue"
                      label="Queue limit"
                      value={imp.queueLimitPackets}
                      min={L.queueLimitPackets.min}
                      max={L.queueLimitPackets.max}
                      step={10}
                      unit="packets"
                      onChange={(v) => setI("queueLimitPackets", v)}
                    />
                  </div>
                )}
              </div>
            </fieldset>

            <fieldset className="space-y-4">
              <legend className="mb-2 text-xs font-semibold text-fg">Request workload</legend>
              <Slider id="ns-req" label="Measured requests" value={wl.requests} {...WL.requests} onChange={(v) => setW("requests", v)} />
              <Slider id="ns-conc" label="Concurrent connections" value={wl.concurrency} {...WL.concurrency} onChange={(v) => setW("concurrency", v)} />
              <Field label="Payload size" htmlFor="ns-payload">
                <Select id="ns-payload" value={wl.payloadBytes} onChange={(e) => setW("payloadBytes", Number(e.target.value))}>
                  {PAYLOAD_PRESETS.map((p) => (
                    <option key={p.bytes} value={p.bytes}>
                      {p.label}
                    </option>
                  ))}
                </Select>
              </Field>
              <Slider id="ns-warm" label="Warm-up requests (not measured)" value={wl.warmup} {...WL.warmup} onChange={(v) => setW("warmup", v)} />
              <Slider id="ns-dur" label="Maximum duration" value={wl.durationSec} {...WL.durationSec} unit="s" onChange={(v) => setW("durationSec", v)} />
              <Switch checked={wl.reuseConnections} onChange={(v) => setW("reuseConnections", v)} label="Reuse connections" description="Off = a fresh handshake for every request." />
            </fieldset>

            {errors.length > 0 && (
              <Callout tone="bad" title="Fix before starting">
                <ul className="list-disc pl-4">
                  {errors.map((e) => (
                    <li key={e}>{e}</li>
                  ))}
                </ul>
              </Callout>
            )}

            <div className="flex flex-wrap gap-2">
              <Button variant="primary" onClick={() => start()} disabled={running || errors.length > 0}>
                {running ? <Loader2 className="animate-spin" /> : <Play />} Start
              </Button>
              <Button variant="danger" onClick={job.cancel} disabled={!running}>
                <Square /> Cancel
              </Button>
              <Button onClick={() => lastReq && start(lastReq)} disabled={running || !lastReq}>
                <RotateCcw /> Restart
              </Button>
            </div>
            <div className="flex flex-wrap gap-2 border-t border-line pt-3">
              <Button
                size="sm"
                variant="ghost"
                onClick={() => {
                  const name = `${protoLabel(protocol)} · ${imp.delayMs}ms · ${imp.lossPct}% loss`;
                  setSaved([{ name, protocol, profileId: profileId === "custom" ? undefined : profileId, impairment: imp, workload: wl }, ...saved].slice(0, 12));
                }}
              >
                <Save /> Save configuration
              </Button>
              {saved.length > 0 && (
                <label className="flex items-center gap-1 text-xs text-fg-muted">
                  <FolderOpen className="size-4" aria-hidden />
                  <span className="sr-only">Load configuration</span>
                  <select
                    className="h-8 max-w-[180px] rounded border border-line-strong bg-bg-sunken px-1 text-xs text-fg"
                    value=""
                    onChange={(e) => {
                      const c = saved[Number(e.target.value)];
                      if (!c) return;
                      setProtocol(c.protocol);
                      setProfileId(c.profileId ?? "custom");
                      setImp(c.impairment);
                      setWl(c.workload);
                    }}
                  >
                    <option value="">Load configuration…</option>
                    {saved.map((c, i) => (
                      <option key={i} value={i}>
                        {c.name}
                      </option>
                    ))}
                  </select>
                </label>
              )}
            </div>
          </CardBody>
        </Card>

        {/* CENTRE: visualisation */}
        <Card className="min-w-0">
          <CardHeader
            title="Client → Network impairment layer → Server"
            description="Traffic runs between isolated namespaces; netem applies only to the laboratory veth interfaces."
            actions={<Badge tone={running ? "accent" : "neutral"}>{job.status}</Badge>}
          />
          <CardBody className="space-y-4">
            <NetPath impairment={lastReq?.impairment ?? imp} metrics={job.metrics} protocol={lastReq?.protocol ?? protocol} running={running} />
            {(running || job.status === "completed") && <Progress value={job.progress} label="Experiment progress" />}
            {job.apiError && <ErrorState error={job.apiError} compact />}
            {job.error && <Callout tone="bad" title="Experiment failed">{job.error}</Callout>}
            {chartData.length > 1 && (
              <div className="grid gap-4 md:grid-cols-2">
                <div>
                  <p className="mb-1 text-xs text-fg-muted">Observed latency (ms)</p>
                  <SimpleLine data={chartData} x="t" series={[{ key: "latency", label: "latency", color: protoColor(lastReq?.protocol ?? protocol) }]} height={160} label="Observed latency over time" />
                </div>
                <div>
                  <p className="mb-1 text-xs text-fg-muted">Observed throughput (Mbit/s)</p>
                  <SimpleLine data={chartData} x="t" series={[{ key: "throughput", label: "throughput", color: "var(--info)" }]} height={160} label="Observed throughput over time" />
                </div>
              </div>
            )}
            {job.logs.length > 0 && (
              <details className="rounded border border-line bg-bg-sunken">
                <summary className="cursor-pointer px-3 py-2 text-xs text-fg-muted">Worker log ({job.logs.length})</summary>
                <pre className="max-h-48 overflow-auto px-3 pb-3 font-mono text-[11px] text-fg-muted">{job.logs.join("\n")}</pre>
              </details>
            )}
          </CardBody>
        </Card>

        {/* RIGHT: live metrics */}
        <Card>
          <CardHeader title="Live metrics" description="From telemetry streamed by the lab worker." />
          <CardBody>
            <dl className="grid grid-cols-2 gap-3">
              <Metric label="Elapsed" v={fmtDuration(elapsed)} />
              <Metric label="Protocol" v={latest ? protoLabel(latest.protocol) : null} />
              <Metric label="Completed" v={latest ? fmtNum(latest.completed) : null} />
              <Metric label="Failed" v={latest ? fmtNum(latest.failed) : null} tone={latest && latest.failed > 0 ? "bad" : undefined} />
              <Metric label="Latency" v={fmtMs(latest?.latencyMs)} />
              <Metric label="Throughput" v={fmtBps(latest?.throughputBps)} />
              <Metric label="Active conns" v={latest ? latest.activeConns : null} />
              <Metric
                label="Observed loss"
                v={result ? (result.observed.packetsSent && result.observed.packetsLost !== null ? fmtPct((result.observed.packetsLost / result.observed.packetsSent) * 100) : null) : null}
              />
            </dl>
            <p className="mt-3 text-[11px] text-fg-faint">
              Observed packet loss is only reported once the run completes and capture counters are available. There is no pause control: a
              netem experiment cannot be paused meaningfully mid-flight.
            </p>
          </CardBody>
        </Card>
      </div>

      {resultErr && <Callout tone="bad" title="Result unavailable">{resultErr}</Callout>}
      {result && <NetSimResultView result={result} />}
    </div>
  );
}

function Metric({ label, v, tone }: { label: string; v: React.ReactNode | null; tone?: "bad" }) {
  return (
    <div className="rounded-md border border-line bg-bg-sunken px-3 py-2">
      <dt className="text-[11px] text-fg-muted">{label}</dt>
      <dd className={`font-mono text-sm ${tone === "bad" ? "text-bad" : "text-fg"}`}>
        <Val v={v} compact />
      </dd>
    </div>
  );
}

function RateControl({ id, label, value, onChange }: { id: string; label: string; value: number | null; onChange: (v: number | null) => void }) {
  // logarithmic slider between 64 kbit/s and 1 Gbit/s
  const toPos = (k: number) => Math.round((Math.log10(k) - Math.log10(64)) / (6 - Math.log10(64)) * 1000);
  const fromPos = (p: number) => Math.round(10 ** (Math.log10(64) + (p / 1000) * (6 - Math.log10(64))));
  return (
    <div>
      <Switch checked={value !== null} onChange={(on) => onChange(on ? 20_000 : null)} label={`Limit ${label.toLowerCase()}`} />
      {value !== null && (
        <div className="mt-2">
          <Slider id={id} label={label} value={toPos(value)} min={0} max={1000} onChange={(p) => onChange(fromPos(p))} format={() => fmtKbit(value) ?? ""} />
        </div>
      )}
    </div>
  );
}

function NetSimResultView({ result }: { result: NetSimResult }) {
  const c = result.configured;
  const o = result.observed;
  const timeline = result.timeline.map((p) => ({ t: Math.round(p.t), latency: p.latencyMs }));
  return (
    <Card>
      <CardHeader
        title="Experiment summary"
        description={`${protoLabel(result.request.protocol)} · ${new Date(result.startedAt).toLocaleString()}`}
        actions={
          <Button size="sm" onClick={() => downloadJSON(`protocolx-netsim-${result.id}.json`, result)}>
            <Download /> Export JSON
          </Button>
        }
      />
      <CardBody className="space-y-6">
        <div className="flex flex-wrap items-center gap-2 text-xs">
          <Badge tone={result.applied.verified ? "ok" : "warn"}>
            {result.applied.verified ? "netem configuration verified" : "netem configuration NOT verified"}
          </Badge>
          {result.applied.qdisc && <code className="rounded bg-bg-sunken px-2 py-1 font-mono text-[11px] text-fg-muted">{result.applied.qdisc}</code>}
        </div>
        <div className="grid gap-6 lg:grid-cols-2">
          <div>
            <p className="mb-2 text-xs font-semibold text-fg">Configured vs observed</p>
            <Table>
              <THead>
                <TR>
                  <TH>Property</TH>
                  <TH>Configured</TH>
                  <TH>Observed</TH>
                </TR>
              </THead>
              <TBody>
                <TR>
                  <TD>Latency</TD>
                  <TD className="font-mono text-xs">{c.delayMs} ms one-way (≈{c.delayMs * 2} ms RTT)</TD>
                  <TD className="font-mono text-xs">
                    <Val v={o.rtt.median !== null ? `${fmtMs(o.rtt.median)} median RTT` : null} compact />
                  </TD>
                </TR>
                <TR>
                  <TD>Jitter</TD>
                  <TD className="font-mono text-xs">{c.jitterMs} ms</TD>
                  <TD className="font-mono text-xs"><Val v={fmtMs(o.jitterMs)} compact /></TD>
                </TR>
                <TR>
                  <TD>Packet loss</TD>
                  <TD className="font-mono text-xs">{c.lossPct}%</TD>
                  <TD className="font-mono text-xs">
                    <Val v={o.packetsSent && o.packetsLost !== null ? `${fmtPct((o.packetsLost / o.packetsSent) * 100)} (${o.packetsLost}/${o.packetsSent})` : null} compact />
                  </TD>
                </TR>
                <TR>
                  <TD>Retransmissions</TD>
                  <TD className="text-fg-faint">—</TD>
                  <TD className="font-mono text-xs"><Val v={o.retransmissions} compact /></TD>
                </TR>
                <TR>
                  <TD>Bandwidth ↓ / ↑</TD>
                  <TD className="font-mono text-xs">{fmtKbit(c.rateKbitDown) ?? "unlimited"} / {fmtKbit(c.rateKbitUp) ?? "unlimited"}</TD>
                  <TD className="font-mono text-xs"><Val v={fmtBps(o.throughputBps)} compact /></TD>
                </TR>
                <TR>
                  <TD>Requests</TD>
                  <TD className="font-mono text-xs">{result.request.workload.requests}</TD>
                  <TD className="font-mono text-xs">{o.completed} ok · {o.failed} failed</TD>
                </TR>
              </TBody>
            </Table>
          </div>
          <div>
            <p className="mb-2 text-xs font-semibold text-fg">Environment</p>
            <KV
              items={[
                ["Network", result.environment.network],
                ["Profile", result.environment.profile],
                ["Go / quic-go", `${result.environment.goVersion} / ${result.environment.quicGo}`],
                ["Platform", `${result.environment.os}/${result.environment.arch}`],
                ["Payload", fmtBytes(result.request.workload.payloadBytes)],
                ["Concurrency", result.request.workload.concurrency],
                ["Connection reuse", result.request.workload.reuseConnections ? "yes" : "no"],
              ]}
            />
          </div>
        </div>
        <StatsTable
          rows={[
            { label: "Request latency", stats: o.latency },
            { label: "Time to first byte", stats: o.ttfb },
            { label: "Round-trip time", stats: o.rtt },
          ]}
        />
        {timeline.length > 1 && (
          <div>
            <p className="mb-1 text-xs text-fg-muted">Per-request latency (ms) over elapsed time (ms)</p>
            <SimpleLine data={timeline} x="t" series={[{ key: "latency", label: "latency", color: protoColor(result.request.protocol) }]} height={200} label="Per-request latency timeline" />
          </div>
        )}
      </CardBody>
    </Card>
  );
}
