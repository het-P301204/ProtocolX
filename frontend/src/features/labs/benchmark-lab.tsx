"use client";

import * as React from "react";
import { Play, Square, Download, Loader2, AlertTriangle } from "lucide-react";
import { api, exportUrls } from "@/lib/api";
import { useApi } from "@/lib/hooks";
import { useJob } from "@/lib/use-job";
import { useSystem } from "@/components/px/system-context";
import type { BenchProtocolResult, BenchRequest, BenchResult, BenchScenario, HttpProto } from "@/lib/types";
import { fmtBps, fmtBytes, fmtDate, fmtMs, fmtNum, fmtPct, protoLabel } from "@/lib/format";
import { sampleNote, successRate } from "@/lib/stats";
import { protoColor } from "@/lib/protocols";
import { PAYLOAD_PRESETS } from "@/lib/lab-limits";
import { Card, CardBody, CardHeader } from "@/components/ui/card";
import { Button, buttonVariants } from "@/components/ui/button";
import { Field, Select } from "@/components/ui/form";
import { Slider } from "@/components/ui/slider";
import { Switch } from "@/components/ui/switch";
import { Callout, Progress, KV } from "@/components/ui/misc";
import { Badge } from "@/components/ui/badge";
import { Tabs } from "@/components/ui/tabs";
import { ErrorState, EmptyState } from "@/components/px/states";
import { Val } from "@/components/px/value";
import { StatsTable } from "@/components/px/stats-table";
import { DataTable, columnHelper } from "@/components/px/data-table";
import { SimpleBars } from "@/components/viz/charts";

const SCENARIOS: { value: BenchScenario; label: string; desc: string }[] = [
  { value: "fresh", label: "Fresh connection", desc: "New connection and handshake per request." },
  { value: "warm", label: "Warm connection", desc: "Handshake once; measure requests on the established connection." },
  { value: "sequential", label: "Sequential requests", desc: "One request at a time on a persistent connection." },
  { value: "concurrent", label: "Concurrent requests", desc: "Many requests in flight at once." },
  { value: "small", label: "Small response", desc: "1 KiB responses." },
  { value: "large", label: "Large response", desc: "Multi-megabyte responses (throughput-bound)." },
  { value: "many-small", label: "Many small resources", desc: "Page-like burst of small objects." },
  { value: "mixed", label: "Mixed sizes", desc: "Deterministic mix of small and large responses." },
];

export function BenchmarkLab() {
  const sys = useSystem();
  const netemOk = ["netns", "netem", "lab_worker"].every((id) => sys.capability(id)?.status === "available");
  const profiles = useApi(netemOk ? () => api.labProfiles() : null, [netemOk]);
  const history = useApi(() => api.benches(), []);
  const job = useJob();
  const [req, setReq] = React.useState<BenchRequest>({
    protocols: ["h1", "h2", "h3"],
    scenario: "fresh",
    iterations: 50,
    warmup: 5,
    concurrency: 1,
    payloadBytes: 16 * 1024,
    reuseConnections: false,
    order: "alternate",
  });
  const [result, setResult] = React.useState<BenchResult | null>(null);
  const [loadErr, setLoadErr] = React.useState<string | null>(null);
  const running = job.status === "queued" || job.status === "running";
  const set = <K extends keyof BenchRequest>(k: K, v: BenchRequest[K]) => setReq((r) => ({ ...r, [k]: v }));

  React.useEffect(() => {
    if (job.status !== "completed" || !job.job) return;
    const id = job.resultId ?? job.job.resultId ?? job.job.id;
    let alive = true;
    api
      .bench(id)
      .then((r) => {
        if (!alive) return;
        setResult(r);
        history.reload();
      })
      .catch((e) => alive && setLoadErr(e instanceof Error ? e.message : "Could not load result"));
    return () => {
      alive = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [job.status, job.resultId, job.job]);

  const errors: string[] = [];
  if (req.protocols.length === 0) errors.push("Select at least one protocol.");
  if (req.concurrency > req.iterations) errors.push("Concurrency cannot exceed iterations.");

  const toggleProto = (p: HttpProto) =>
    set("protocols", req.protocols.includes(p) ? req.protocols.filter((x) => x !== p) : ([...req.protocols, p].sort() as HttpProto[]));

  const progressCompleted = job.metrics[job.metrics.length - 1];

  return (
    <div className="space-y-6">
      <div className="grid gap-4 lg:grid-cols-[360px_minmax(0,1fr)]">
        <Card>
          <CardHeader title="Benchmark plan" description="Identical deterministic payloads from one handler for every protocol." />
          <CardBody className="space-y-4">
            <div>
              <p className="mb-1.5 text-xs font-medium text-fg-muted">Protocols</p>
              <div className="flex flex-wrap gap-2">
                {(["h1", "h2", "h3"] as HttpProto[]).map((p) => (
                  <button
                    key={p}
                    type="button"
                    aria-pressed={req.protocols.includes(p)}
                    onClick={() => toggleProto(p)}
                    className="rounded-md border px-3 py-1.5 text-sm"
                    style={{
                      borderColor: req.protocols.includes(p) ? protoColor(p) : "var(--line-strong)",
                      color: req.protocols.includes(p) ? protoColor(p) : "var(--fg-muted)",
                      background: req.protocols.includes(p) ? "var(--panel-2)" : "transparent",
                    }}
                  >
                    {protoLabel(p)}
                  </button>
                ))}
              </div>
            </div>
            <Field label="Scenario" htmlFor="b-scn" hint={SCENARIOS.find((s) => s.value === req.scenario)?.desc}>
              <Select id="b-scn" value={req.scenario} onChange={(e) => set("scenario", e.target.value as BenchScenario)}>
                {SCENARIOS.map((s) => (
                  <option key={s.value} value={s.value}>
                    {s.label}
                  </option>
                ))}
              </Select>
            </Field>
            <Slider id="b-it" label="Iterations per protocol" value={req.iterations} min={1} max={1000} onChange={(v) => set("iterations", v)} />
            <Slider id="b-warm" label="Warm-up iterations (discarded)" value={req.warmup} min={0} max={50} onChange={(v) => set("warmup", v)} />
            <Slider id="b-conc" label="Concurrent requests" value={req.concurrency} min={1} max={64} onChange={(v) => set("concurrency", v)} />
            <Field label="Payload size" htmlFor="b-pl">
              <Select id="b-pl" value={req.payloadBytes} onChange={(e) => set("payloadBytes", Number(e.target.value))}>
                {PAYLOAD_PRESETS.map((p) => (
                  <option key={p.bytes} value={p.bytes}>
                    {p.label}
                  </option>
                ))}
              </Select>
            </Field>
            <Switch checked={req.reuseConnections} onChange={(v) => set("reuseConnections", v)} label="Reuse connections" />
            <Field label="Execution order" htmlFor="b-order" hint="Alternating or random order reduces systematic bias from warm caches and CPU frequency drift.">
              <Select id="b-order" value={req.order} onChange={(e) => set("order", e.target.value as BenchRequest["order"])}>
                <option value="alternate">Alternate protocols</option>
                <option value="random">Randomised</option>
                <option value="sequential">Sequential blocks</option>
              </Select>
            </Field>
            <Field
              label="Network profile"
              htmlFor="b-prof"
              hint={netemOk ? "Runs through the netem laboratory path." : "Impaired profiles need the Full Laboratory (netns + netem). Without it, runs use the loopback endpoint with no impairment."}
            >
              <Select id="b-prof" value={req.profileId ?? ""} onChange={(e) => set("profileId", e.target.value || undefined)} disabled={!netemOk}>
                <option value="">Direct loopback endpoint (no impairment)</option>
                {profiles.data?.map((p) => (
                  <option key={p.id} value={p.id}>
                    {p.name}
                  </option>
                ))}
              </Select>
            </Field>
            {errors.length > 0 && (
              <Callout tone="bad">
                {errors.map((e) => (
                  <p key={e}>{e}</p>
                ))}
              </Callout>
            )}
            <div className="flex gap-2">
              <Button variant="primary" disabled={running || errors.length > 0} onClick={() => { setResult(null); setLoadErr(null); job.start(() => api.startBench(req)); }}>
                {running ? <Loader2 className="animate-spin" /> : <Play />} Run benchmark
              </Button>
              <Button variant="danger" disabled={!running} onClick={job.cancel}>
                <Square /> Cancel
              </Button>
            </div>
            <p className="text-[11px] text-fg-faint">
              High-volume benchmarking runs only against ProtocolX&apos;s own laboratory endpoints — never against external websites.
            </p>
          </CardBody>
        </Card>

        <div className="space-y-4">
          {(running || job.status === "failed" || job.status === "cancelled" || job.apiError) && (
            <Card>
              <CardHeader title="Run status" actions={<Badge tone={running ? "accent" : job.status === "failed" ? "bad" : "neutral"}>{job.status}</Badge>} />
              <CardBody className="space-y-2">
                <Progress value={job.progress} label="Benchmark progress" />
                {progressCompleted && (
                  <p className="font-mono text-xs text-fg-muted">
                    {protoLabel(progressCompleted.protocol)} · {progressCompleted.completed} completed · {progressCompleted.failed} failed · last{" "}
                    {fmtMs(progressCompleted.latencyMs) ?? "—"}
                  </p>
                )}
                {job.apiError && <ErrorState error={job.apiError} compact />}
                {job.error && <Callout tone="bad">{job.error}</Callout>}
              </CardBody>
            </Card>
          )}
          {loadErr && <Callout tone="bad" title="Result unavailable">{loadErr}</Callout>}
          {result ? (
            <BenchResultView result={result} />
          ) : (
            !running && (
              <Card>
                <CardHeader title="Previous runs" />
                <CardBody>
                  {history.error ? (
                    <ErrorState error={history.error} onRetry={history.reload} />
                  ) : history.data && history.data.length > 0 ? (
                    <ul className="divide-y divide-line">
                      {history.data.map((b) => (
                        <li key={b.id}>
                          <button className="flex w-full flex-wrap items-center justify-between gap-2 px-1 py-2 text-left text-sm hover:bg-panel-2" onClick={() => setResult(b)}>
                            <span>
                              {b.request.protocols.map(protoLabel).join(" vs ")} · {SCENARIOS.find((s) => s.value === b.request.scenario)?.label}
                            </span>
                            <span className="text-xs text-fg-faint">
                              {b.environment.network} · {fmtDate(b.startedAt)}
                            </span>
                          </button>
                        </li>
                      ))}
                    </ul>
                  ) : history.loading ? (
                    <p className="text-sm text-fg-muted">Loading…</p>
                  ) : (
                    <EmptyState title="No benchmark runs yet">Configure a plan and run it. Results are stored and can be compared later.</EmptyState>
                  )}
                </CardBody>
              </Card>
            )
          )}
        </div>
      </div>
    </div>
  );
}

type Metric = "total" | "ttfb" | "connect" | "tls";
const rawCol = columnHelper<BenchProtocolResult["raw"][number] & { protocol: string }>();
const rawColumns = [
  rawCol.accessor("protocol", { header: "Protocol", cell: (c) => <span style={{ color: protoColor(c.getValue()) }}>{protoLabel(c.getValue())}</span> }),
  rawCol.accessor("i", { header: "#", cell: (c) => <span className="font-mono text-xs">{c.getValue()}</span> }),
  rawCol.accessor("ttfbMs", { header: "TTFB", cell: (c) => <Val v={fmtMs(c.getValue())} compact /> }),
  rawCol.accessor("totalMs", { header: "Total", cell: (c) => <Val v={fmtMs(c.getValue())} compact /> }),
  rawCol.accessor("ok", { header: "Result", cell: (c) => (c.getValue() ? <span className="text-ok">ok</span> : <span className="text-bad">failed</span>) }),
];

export function BenchResultView({ result }: { result: BenchResult }) {
  const [metric, setMetric] = React.useState<Metric>("total");
  const P = result.protocols;
  const fallbacks = P.filter((p) => p.fallbackCount > 0 || (p.negotiated && !matchesRequested(p.protocol, p.negotiated)));
  const barData = P.map((p) => ({
    protocol: protoLabel(p.protocol),
    key: p.protocol,
    median: p[metric].median,
    p95: p[metric].n >= 10 ? p[metric].p95 : null,
  }));
  const thrData = P.map((p) => ({ protocol: protoLabel(p.protocol), key: p.protocol, mbps: p.throughputBps === null ? null : p.throughputBps / 1e6, rps: p.requestsPerSec }));
  const failData = P.map((p) => ({ protocol: protoLabel(p.protocol), key: p.protocol, failurePct: p.samples ? (p.failed / p.samples) * 100 : null }));
  const resData = P.map((p) => ({ protocol: protoLabel(p.protocol), key: p.protocol, cpu: p.cpuMs, memMiB: p.memBytes === null ? null : p.memBytes / 1048576 }));
  const raw = React.useMemo(() => P.flatMap((p) => p.raw.map((r) => ({ ...r, protocol: p.protocol }))), [P]);
  const colorByRow = (row: Record<string, unknown>) => protoColor(String(row.key));

  return (
    <div className="space-y-4">
      <Card>
        <CardHeader
          title="Benchmark result"
          description={`${fmtDate(result.startedAt)} · ${result.environment.network}${result.environment.impairment ? " (impaired)" : ""}`}
          actions={
            <>
              <a className={buttonVariants({ size: "sm" })} href={exportUrls.bench(result.id, "csv")} download>
                <Download /> CSV
              </a>
              <a className={buttonVariants({ size: "sm" })} href={exportUrls.bench(result.id, "json")} download>
                <Download /> JSON
              </a>
            </>
          }
        />
        <CardBody className="space-y-4">
          {result.environment.network === "loopback" && (
            <Callout tone="info" title="Loopback measurement">
              Measured on the local loopback interface with no impairment. Differences reflect protocol and implementation overhead, not network
              behaviour. Use a netem profile in the Full Laboratory to study latency and loss.
            </Callout>
          )}
          {fallbacks.length > 0 && (
            <Callout tone="warn" title="Protocol fallback observed">
              {fallbacks.map((p) => (
                <p key={p.protocol}>
                  {protoLabel(p.protocol)} requested; negotiated {p.negotiated ?? "unknown"}; {p.fallbackCount} fallback{p.fallbackCount === 1 ? "" : "s"}. Fallback
                  requests are not counted as {protoLabel(p.protocol)}.
                </p>
              ))}
            </Callout>
          )}
          <div className="grid gap-3 sm:grid-cols-3">
            {P.map((p) => {
              const note = sampleNote(p.samples);
              const sr = successRate(p.success, p.samples);
              return (
                <div key={p.protocol} className="rounded-md border border-line bg-bg-sunken p-3" style={{ borderTop: `2px solid ${protoColor(p.protocol)}` }}>
                  <div className="flex items-center justify-between">
                    <span className="text-sm font-semibold" style={{ color: protoColor(p.protocol) }}>
                      {protoLabel(p.protocol)}
                    </span>
                    <span className="font-mono text-[11px] text-fg-faint">n={p.samples}</span>
                  </div>
                  <p className="mt-1 font-mono text-xl text-fg">
                    <Val v={fmtMs(p.total.median)} compact />
                  </p>
                  <p className="text-[11px] text-fg-muted">median total · negotiated {p.negotiated ?? "—"}</p>
                  <p className="mt-1 text-[11px] text-fg-muted">
                    success {fmtPct(sr, 1, true) ?? "—"} · {fmtBps(p.throughputBps) ?? "throughput —"}
                  </p>
                  {note && (
                    <p className="mt-1 flex items-start gap-1 text-[11px] text-warn">
                      <AlertTriangle className="mt-0.5 size-3 shrink-0" /> {note}
                    </p>
                  )}
                </div>
              );
            })}
          </div>
          <p className="text-[11px] text-fg-faint">
            ProtocolX reports measured results even when HTTP/3 is slower. HTTP/3 is not expected to win under every condition.
          </p>
        </CardBody>
      </Card>

      <Card>
        <CardHeader
          title="Latency comparison"
          description="Median and p95 per protocol (p95 hidden below 10 samples)."
          actions={
            <Tabs
              size="sm"
              value={metric}
              onChange={setMetric}
              items={[
                { value: "total", label: "Total" },
                { value: "ttfb", label: "TTFB" },
                { value: "connect", label: "Connect" },
                { value: "tls", label: "TLS" },
              ]}
            />
          }
        />
        <CardBody className="grid gap-6 lg:grid-cols-2">
          <SimpleBars
            data={barData}
            x="protocol"
            series={[
              { key: "median", label: "median", color: "var(--accent)" },
              { key: "p95", label: "p95", color: "var(--fg-faint)" },
            ]}
            yUnit=" ms"
            label="Median and p95 latency by protocol"
          />
          <LatencyDistribution result={result} metric={metric} />
        </CardBody>
      </Card>

      <div className="grid gap-4 lg:grid-cols-3">
        <Card>
          <CardHeader title="Throughput" description="Mbit/s, measured" />
          <CardBody>
            <SimpleBars data={thrData} x="protocol" series={[{ key: "mbps", label: "Mbit/s", color: "var(--info)" }]} colorByRow={colorByRow} height={200} label="Throughput by protocol" />
          </CardBody>
        </Card>
        <Card>
          <CardHeader title="Failures" description="% of measured requests" />
          <CardBody>
            <SimpleBars data={failData} x="protocol" series={[{ key: "failurePct", label: "failed %", color: "var(--bad)" }]} height={200} yUnit="%" label="Failure rate by protocol" />
          </CardBody>
        </Card>
        <Card>
          <CardHeader title="Resource usage" description="Client CPU ms (where measured)" />
          <CardBody>
            {resData.every((r) => r.cpu === null) ? (
              <p className="text-sm text-fg-muted">CPU and memory were not observable for this run.</p>
            ) : (
              <SimpleBars data={resData} x="protocol" series={[{ key: "cpu", label: "CPU ms", color: "var(--p-tcp)" }]} colorByRow={colorByRow} height={200} label="CPU usage by protocol" />
            )}
          </CardBody>
        </Card>
      </div>

      <Card>
        <CardHeader title="Statistics" description="All values from measured samples; monotonic clock." />
        <CardBody className="space-y-6">
          {P.map((p) => (
            <div key={p.protocol}>
              <p className="mb-2 text-xs font-semibold" style={{ color: protoColor(p.protocol) }}>
                {protoLabel(p.protocol)} — {p.success} ok / {p.failed} failed · {fmtBytes(p.bytes)} transferred · {fmtNum(p.reusedConnections)} reused connections
              </p>
              <StatsTable
                rows={[
                  { label: "Connection establishment", stats: p.connect },
                  { label: "TLS handshake", stats: p.tls },
                  { label: "Time to first byte", stats: p.ttfb },
                  { label: "Total response", stats: p.total },
                ]}
              />
            </div>
          ))}
        </CardBody>
      </Card>

      <div className="grid gap-4 lg:grid-cols-[minmax(0,1fr)_320px]">
        <Card>
          <CardHeader title="Raw samples" description={`${raw.length} rows`} />
          <CardBody>
            <DataTable data={raw} columns={rawColumns} maxHeight={360} dense getRowId={(r) => `${r.protocol}-${r.i}`} />
          </CardBody>
        </Card>
        <Card>
          <CardHeader title="Environment & method" />
          <CardBody className="space-y-3">
            <KV
              items={[
                ["Scenario", result.request.scenario],
                ["Iterations", `${result.request.iterations} (+${result.request.warmup} warm-up)`],
                ["Concurrency", result.request.concurrency],
                ["Payload", fmtBytes(result.request.payloadBytes)],
                ["Reuse", result.request.reuseConnections ? "yes" : "no"],
                ["Order", result.request.order],
                ["Go", result.environment.goVersion],
                ["quic-go", result.environment.quicGo],
                ["Platform", `${result.environment.os}/${result.environment.arch}`],
              ]}
            />
            {result.notes.length > 0 && (
              <ul className="list-disc space-y-1 pl-4 text-xs text-fg-muted">
                {result.notes.map((n, i) => (
                  <li key={i}>{n}</li>
                ))}
              </ul>
            )}
          </CardBody>
        </Card>
      </div>
    </div>
  );
}

function matchesRequested(requested: string, negotiated: string) {
  const n = negotiated.toLowerCase();
  if (requested === "h1") return n.includes("1.1") || n === "http/1.1";
  if (requested === "h2") return n.includes("2") && !n.includes("3");
  if (requested === "h3") return n.includes("3");
  return true;
}

function LatencyDistribution({ result, metric }: { result: BenchResult; metric: Metric }) {
  // Raw samples carry total and TTFB only; connect/TLS distributions fall back to total.
  const field = metric === "ttfb" ? "ttfbMs" : "totalMs";
  const all = result.protocols.flatMap((p) => p.raw.map((r) => r[field]));
  const valid = all.filter((v): v is number => v !== null);
  if (valid.length === 0) return <p className="text-sm text-fg-muted">No raw samples available for a distribution.</p>;
  const bins = 16;
  const min = Math.min(...valid);
  const max = Math.max(...valid);
  const width = (max - min) / bins || 1;
  const rows = Array.from({ length: bins }, (_, i) => {
    const row: Record<string, unknown> = { bin: (min + (i + 0.5) * width).toFixed(1) };
    for (const p of result.protocols) row[p.protocol] = 0;
    return row;
  });
  for (const p of result.protocols) {
    for (const r of p.raw) {
      const v = r[field];
      if (v === null) continue;
      const idx = Math.min(bins - 1, Math.floor((v - min) / width));
      rows[idx][p.protocol] = (rows[idx][p.protocol] as number) + 1;
    }
  }
  return (
    <div>
      <SimpleBars
        data={rows}
        x="bin"
        series={result.protocols.map((p) => ({ key: p.protocol, label: protoLabel(p.protocol), color: protoColor(p.protocol) }))}
        label={`Distribution of ${metric === "ttfb" ? "TTFB" : "total"} latency`}
      />
      <p className="mt-1 text-[11px] text-fg-faint">
        Distribution of {metric === "ttfb" ? "TTFB" : "total response time"} (ms bins){metric === "connect" || metric === "tls" ? "; raw samples contain total and TTFB only" : ""}.
      </p>
    </div>
  );
}
