import type {
  Advice,
  Assessment,
  AssessmentSummary,
  BenchRequest,
  BenchResult,
  CapabilitiesResponse,
  CaptureSummary,
  CertificatesReport,
  ConfigRequest,
  ControlStatus,
  ControlsCatalogue,
  Dashboard,
  DNSCompareResult,
  DNSQueryResult,
  DNSTransport,
  ECHLabResult,
  ECHMode,
  FallbackReport,
  HandshakeMode,
  HandshakeSession,
  Health,
  HTTPReport,
  Job,
  MigrationResult,
  NetSimRequest,
  NetSimResult,
  NetworkProfile,
  Observatory,
  ObserverMatrix,
  ObserverRequest,
  PacketPage,
  PQReport,
  QUICReport,
  ReportEntry,
  Resolver,
  Settings,
  TLSReport,
  CongestionResult,
  WebTransportInfo,
} from "./types";

export type ApiErrorKind = "offline" | "http";

export const API_ERROR_CODES = [
  "invalid_input",
  "blocked_target",
  "capability_unavailable",
  "not_found",
  "rate_limited",
  "timeout",
  "internal",
] as const;

export class ApiError extends Error {
  readonly kind: ApiErrorKind;
  readonly status: number | null;
  readonly code: string;

  constructor(kind: ApiErrorKind, message: string, status: number | null, code: string) {
    super(message);
    this.name = "ApiError";
    this.kind = kind;
    this.status = status;
    this.code = code;
  }

  get isOffline() {
    return this.kind === "offline";
  }
  get isCapabilityUnavailable() {
    return this.code === "capability_unavailable";
  }
}

/** Base URL for the API. Default: same-origin `/api` (proxied by a Next rewrite). */
export function apiBase(): string {
  const env = process.env.NEXT_PUBLIC_API_URL;
  const base = env && env.trim() !== "" ? env.trim() : "/api";
  return base.replace(/\/+$/, "");
}

export function apiUrl(path: string): string {
  const p = path.startsWith("/") ? path : `/${path}`;
  return `${apiBase()}${p}`;
}

/** Parse an error body of the form {"error":{"code","message"}}. Returns null if not that shape. */
export function parseErrorBody(body: unknown): { code: string; message: string } | null {
  if (!body || typeof body !== "object") return null;
  const err = (body as { error?: unknown }).error;
  if (!err || typeof err !== "object") return null;
  const code = (err as { code?: unknown }).code;
  const message = (err as { message?: unknown }).message;
  if (typeof code !== "string") return null;
  return { code, message: typeof message === "string" ? message : code };
}

type FetchLike = (input: string, init?: RequestInit) => Promise<Response>;

export async function request<T>(
  path: string,
  init: RequestInit & { json?: unknown } = {},
  fetchImpl: FetchLike = (i, r) => fetch(i, r),
): Promise<T> {
  const { json, headers, ...rest } = init;
  const h = new Headers(headers);
  let body = rest.body;
  if (json !== undefined) {
    h.set("Content-Type", "application/json");
    body = JSON.stringify(json);
  }
  h.set("Accept", "application/json");

  let res: Response;
  try {
    res = await fetchImpl(apiUrl(path), { ...rest, headers: h, body, cache: "no-store" });
  } catch (e) {
    throw new ApiError(
      "offline",
      `ProtocolX API is unreachable (${e instanceof Error ? e.message : "network error"}).`,
      null,
      "offline",
    );
  }

  const text = await res.text();
  let parsed: unknown = undefined;
  if (text) {
    try {
      parsed = JSON.parse(text);
    } catch {
      parsed = undefined;
    }
  }

  if (!res.ok) {
    const err = parseErrorBody(parsed);
    if (err) throw new ApiError("http", err.message, res.status, err.code);
    // A 5xx without a ProtocolX error body almost always means the proxy could not reach the API.
    if (res.status >= 500) {
      throw new ApiError("offline", `ProtocolX API is unreachable (HTTP ${res.status}).`, res.status, "offline");
    }
    throw new ApiError("http", `Request failed with HTTP ${res.status}.`, res.status, "internal");
  }
  if (parsed === undefined && text) {
    throw new ApiError("http", "API returned a non-JSON response.", res.status, "internal");
  }
  return parsed as T;
}

const post = <T>(path: string, json: unknown) => request<T>(path, { method: "POST", json });
const get = <T>(path: string) => request<T>(path);

export const api = {
  health: () => get<Health>("/health"),
  capabilities: () => get<CapabilitiesResponse>("/capabilities"),
  dashboard: () => get<Dashboard>("/dashboard"),
  jobs: () => get<Job[]>("/jobs"),
  job: (id: string) => get<Job>(`/jobs/${encodeURIComponent(id)}`),
  cancelJob: (id: string) => request<Job>(`/jobs/${encodeURIComponent(id)}`, { method: "DELETE" }),
  settings: () => get<Settings>("/settings"),
  saveSettings: (s: Settings) => request<Settings>("/settings", { method: "PUT", json: s }),

  scan: (target: string) => post<Assessment>("/scan", { target }),
  assessments: () => get<AssessmentSummary[]>("/assessments"),
  assessment: (id: string) => get<Assessment>(`/assessments/${encodeURIComponent(id)}`),
  inspectTLS: (target: string) => post<TLSReport>("/inspect/tls", { target }),
  inspectHTTP: (target: string, method: "GET" | "HEAD", protocol: "auto" | "h1" | "h2" | "h3") =>
    post<HTTPReport>("/inspect/http", { target, method, protocol }),
  inspectQUIC: (target: string) => post<QUICReport>("/inspect/quic", { target }),
  inspectCertificates: (target: string) => post<CertificatesReport>("/inspect/certificates", { target }),
  inspectFallback: (target: string) => post<FallbackReport>("/inspect/fallback", { target }),
  inspectPQ: (target: string) => post<PQReport>("/inspect/pq", { target }),

  resolvers: () => get<Resolver[]>("/dns/resolvers"),
  dnsQuery: (q: { name: string; type: string; transport: DNSTransport; resolver: string }) =>
    post<DNSQueryResult>("/dns/query", q),
  dnsCompare: (q: { name: string; type: string; resolver: string }) => post<DNSCompareResult>("/dns/compare", q),

  labProfiles: () => get<NetworkProfile[]>("/lab/profiles"),
  startExperiment: (r: NetSimRequest) => post<Job>("/lab/experiments", r),
  experiment: (id: string) => get<NetSimResult>(`/lab/experiments/${encodeURIComponent(id)}`),
  startBench: (r: BenchRequest) => post<Job>("/bench", r),
  benches: () => get<BenchResult[]>("/bench"),
  bench: (id: string) => get<BenchResult>(`/bench/${encodeURIComponent(id)}`),
  captureHandshake: (mode: HandshakeMode, profile?: string) =>
    post<HandshakeSession>("/handshake/capture", profile ? { mode, profile } : { mode }),
  sessions: () => get<HandshakeSession[]>("/sessions"),
  session: (id: string) => get<HandshakeSession>(`/sessions/${encodeURIComponent(id)}`),
  runECH: (mode: ECHMode, dnsTransport?: "doh" | "dot") =>
    post<ECHLabResult>("/ech/run", dnsTransport ? { mode, dnsTransport } : { mode }),
  observerMatrix: (r: ObserverRequest) => post<ObserverMatrix>("/observer/matrix", r),
  runMigration: (pathSwitchAfterMs: number) =>
    post<MigrationResult>("/lab/migration", { transfer: "bulk", pathSwitchAfterMs }),
  startCongestion: (r: { protocol: "tcp" | "quic"; algorithm: "cubic" | "bbr" | "reno" | "default"; profile: string }) =>
    post<Job>("/lab/congestion", r),
  // Result retrieval for congestion jobs is not specified in API.md; we read the job's resultId via this path.
  congestionResult: (id: string) => get<CongestionResult>(`/lab/congestion/${encodeURIComponent(id)}`),
  webtransportInfo: () => get<WebTransportInfo>("/webtransport/info"),
  uploadCapture: (file: File) => {
    const fd = new FormData();
    fd.append("file", file);
    return request<CaptureSummary>("/packets/upload", { method: "POST", body: fd });
  },
  packets: (id: string, q: Record<string, string | number | undefined>) => {
    const p = new URLSearchParams();
    for (const [k, v] of Object.entries(q)) if (v !== undefined && v !== "") p.set(k, String(v));
    return get<PacketPage>(`/packets/${encodeURIComponent(id)}?${p.toString()}`);
  },

  controls: () => get<ControlsCatalogue>("/controls"),
  assessmentControls: (id: string) => get<ControlStatus[]>(`/assessments/${encodeURIComponent(id)}/controls`),
  advice: (id: string) => get<Advice>(`/assessments/${encodeURIComponent(id)}/advice`),
  generateConfig: (r: ConfigRequest) => post<{ config: string; notes: string[] }>("/config/generate", r),
  observatory: () => get<Observatory>("/observatory"),
  reports: () => get<ReportEntry[]>("/reports"),
};

export const exportUrls = {
  assessment: (id: string, format: "json" | "risklattice" | "markdown" | "csv") =>
    apiUrl(`/assessments/${encodeURIComponent(id)}/export?format=${format}`),
  bench: (id: string, format: "csv" | "json") => apiUrl(`/bench/${encodeURIComponent(id)}/export?format=${format}`),
  sessionTrace: (id: string) => apiUrl(`/sessions/${encodeURIComponent(id)}/trace`),
};
