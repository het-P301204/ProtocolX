// Types mirroring docs/API.md (v1). `null` always means "not observable", never zero.

export type Evidence =
  | "observed"
  | "endpoint-telemetry"
  | "qlog"
  | "pcap"
  | "dns"
  | "illustrated"
  | "prerecorded";
export type Confidence = "high" | "medium" | "low";
export type CapabilityStatus = "available" | "unavailable" | "degraded" | "unknown";

export interface Capability {
  id: string;
  name: string;
  status: CapabilityStatus;
  detail: string;
  requirement?: string;
  checkedAt: string;
}

export interface CapabilitiesResponse {
  profile: Profile;
  items: Capability[];
  labWorker: { reachable: boolean; url?: string; workers: number };
}

export type Profile = "core" | "lab" | "demo";

export type Visibility = "passive" | "client" | "server" | "decrypted-lab";
export type Direction = "client_to_server" | "server_to_client" | "local";

export interface ProtocolEvent {
  id: string;
  t: number;
  at?: string;
  protocol: "tcp" | "tls" | "quic" | "http1" | "http2" | "http3" | "dns" | "ech" | "app";
  type: string;
  direction: Direction;
  src?: string;
  dst?: string;
  packetNumber?: number | null;
  packetType?: string | null;
  streamId?: number | null;
  frames?: string[] | null;
  size?: number | null;
  connectionId?: string | null;
  detail?: Record<string, unknown>;
  evidence: Evidence;
  confidence: Confidence;
  visibility: Visibility;
}

export interface Stats {
  n: number;
  min: number | null;
  max: number | null;
  mean: number | null;
  median: number | null;
  stddev: number | null;
  p50: number | null;
  p90: number | null;
  p95: number | null;
  p99: number | null;
}

export type JobKind = "benchmark" | "netsim" | "migration" | "congestion" | "handshake" | "ech";
export type JobStatus = "queued" | "running" | "completed" | "failed" | "cancelled";

export interface Job {
  id: string;
  kind: JobKind;
  status: JobStatus;
  createdAt: string;
  startedAt?: string;
  finishedAt?: string;
  progress: number;
  error?: string;
  resultId?: string;
  params: unknown;
}

export interface MetricEvent {
  t: number;
  completed: number;
  failed: number;
  latencyMs: number | null;
  throughputBps: number | null;
  activeConns: number;
  protocol: string;
}

export interface Health {
  status: "ok";
  version: string;
  profile: Profile;
  db: "up" | "down" | "memory";
  uptimeSec: number;
}

export interface Settings {
  demoData: boolean;
  defaultResolver: string;
  theme: string;
}

export type Severity = "informational" | "low" | "medium" | "high" | "critical";

export interface Finding {
  id: string;
  assetTarget: string;
  title: string;
  observation: string;
  testMethod: string;
  evidence: string;
  expected: string;
  actual: string;
  securityImpact: string;
  businessImplications: string;
  severity: Severity;
  confidence: Confidence;
  category: "security" | "modernisation" | "privacy";
  standards: string[];
  controls: string[];
  recommendation: string;
  verification: string;
  limitations: string;
  timestamp: string;
}

export interface Dashboard {
  kpis: {
    assessments: number;
    http3Endpoints: number;
    quicConnections: number;
    benchmarks: number;
    avgLatencyMs: number | null;
    echSessions: number;
    findings: number;
    labStatus: CapabilityStatus;
  };
  adoption: { http1: number; http2: number; http3: number; total: number };
  latencyTrend: { at: string; ms: number; protocol: string }[];
  benchmarkSummary: {
    id: string;
    at: string;
    protocols: { protocol: string; medianMs: number | null; successRate: number }[];
  }[];
  recentFindings: Finding[];
  recentExperiments: Job[];
  runningJobs: Job[];
  echResults: { accepted: number; rejected: number; notOffered: number; inconclusive: number };
  negotiation: { requested: string; negotiated: string; count: number }[];
  demo: boolean;
}

// ---- Inspection ----
export type ProbeStatus = "negotiated" | "not_negotiated" | "failed" | "not_tested";
export interface HTTPProbe {
  status: ProbeStatus;
  negotiated: string | null;
  statusCode: number | null;
  connectMs: number | null;
  tlsMs: number | null;
  ttfbMs: number | null;
  totalMs: number | null;
  error?: string;
}
export type HTTP3State =
  | "advertised"
  | "attempted"
  | "negotiated"
  | "failed"
  | "unsupported_by_scanner"
  | "inconclusive"
  | "not_advertised";
export interface HTTP3Probe extends HTTPProbe {
  state: HTTP3State;
  advertised: boolean;
  quicVersion: string | null;
  handshakeMs: number | null;
}

export interface Certificate {
  subject: string;
  issuer: string;
  serial: string;
  notBefore: string;
  notAfter: string;
  daysRemaining: number;
  sans: string[];
  publicKeyAlgorithm: string;
  publicKeyBits: number | null;
  signatureAlgorithm: string;
  keyUsage: string[];
  extKeyUsage: string[];
  isCA: boolean;
  pathLen: number | null;
  fingerprintSHA256: string;
  pem: string;
}

export interface TLSReport {
  version: string;
  cipherSuite: string;
  alpn: string | null;
  group: string | null;
  groupIsHybridPQ: boolean;
  serverName: string;
  resumed: boolean;
  handshakeMs: number | null;
  chain: Certificate[];
  verified: boolean;
  verifyError?: string;
  ocspStapled: boolean;
  sctCount: number;
  supportedVersions: { version: string; supported: boolean | null }[];
  method: string;
  observedAt: string;
  confidence: Confidence;
  limitations: string[];
}

export interface SVCBRecord {
  priority: number;
  target: string;
  alpn: string[];
  hasECH: boolean;
  echConfigBytes: number | null;
  ipv4hint: string[];
  ipv6hint: string[];
  port: number | null;
  raw: string;
}

export interface DNSReport {
  a: string[];
  aaaa: string[];
  cname: string | null;
  https: SVCBRecord[];
  resolver: string;
  durationMs: number | null;
  error?: string;
}

export interface ECHDiscovery {
  configPresent: boolean;
  source: string | null;
  publicName: string | null;
  configs: { version: string; publicName: string; kem: string; cipherSuites: string[] }[];
  state: "not_discovered" | "discovered" | "valid" | "invalid";
  note: string;
}

export interface PQReport {
  offered: string[];
  negotiated: string | null;
  state:
    | "hybrid_confirmed"
    | "classical_confirmed"
    | "hybrid_not_negotiated"
    | "unavailable"
    | "inconclusive";
  tlsVersion: string | null;
  certificateAlgorithm: string | null;
  note: string;
}

export interface SecurityHeaders {
  hsts: { present: boolean; maxAge: number | null; includeSubDomains: boolean; preload: boolean };
  csp: boolean;
  xContentTypeOptions: boolean;
  xFrameOptions: boolean;
  referrerPolicy: boolean;
  permissionsPolicy: boolean;
  raw: Record<string, string>;
}

export interface ScoreCriterion {
  id: string;
  name: string;
  weight: number;
  points: number | null;
  maxPoints: number;
  assessed: boolean;
  evidence: string;
}
export interface Score {
  value: number | null;
  coverage: number;
  confidence: Confidence;
  methodologyVersion: string;
  criteria: ScoreCriterion[];
}

export interface Assessment {
  id: string;
  target: string;
  host: string;
  startedAt: string;
  durationMs: number;
  scannerVersion: string;
  dns: DNSReport;
  tls: TLSReport | null;
  http: { h1: HTTPProbe; h2: HTTPProbe; h3: HTTP3Probe };
  altSvc: string | null;
  headers: SecurityHeaders;
  ech: ECHDiscovery;
  pq: PQReport | null;
  findings: Finding[];
  scores: { transportSecurity: Score; modernisation: Score; privacy: Score };
  limitations: string[];
}

// Summary shape is not fully specified in API.md; fields below are the subset the UI relies on.
export interface AssessmentSummary {
  id: string;
  target: string;
  host?: string;
  startedAt: string;
  findings?: number;
  http3?: HTTP3State;
  scores?: { transportSecurity: number | null; modernisation: number | null; privacy: number | null };
}

export interface QUICReport {
  target: string;
  attempted: boolean;
  negotiated: boolean;
  version: string | null;
  alpn: string | null;
  handshakeMs: number | null;
  events: ProtocolEvent[];
  transportParameters: Record<string, string | number> | null;
  packetsSent: number | null;
  packetsReceived: number | null;
  packetsLost: number | null;
  minRttMs: number | null;
  smoothedRttMs: number | null;
  closeReason: string | null;
  error?: string;
  limitations: string[];
}

export interface FallbackStep {
  requested: string;
  offered: string | null;
  attempted: string;
  negotiated: string | null;
  result: "success" | "failed" | "fallback";
  reason: string | null;
  evidence: string;
}
export interface FallbackReport {
  target: string;
  steps: FallbackStep[];
  summary: string;
  troubleshooting: string[];
}

export interface HTTPReport {
  url: string;
  protocol: string | null;
  method: string;
  statusCode: number | null;
  responseHeaders: Record<string, string>;
  sizeBytes: number | null;
  compressed: string | null;
  reused: boolean;
  redirects: { from: string; to: string; status: number }[];
  timing: {
    dnsMs: number | null;
    connectMs: number | null;
    tlsMs: number | null;
    ttfbMs: number | null;
    totalMs: number | null;
  };
  altSvc: string | null;
}

export interface CertificatesReport {
  chain: Certificate[];
  verified: boolean;
  verifyError?: string;
  ocspStapled: boolean;
  sctCount: number;
}

// ---- DNS ----
export type DNSTransport = "udp" | "tcp" | "dot" | "doh" | "doq";
export interface Resolver {
  id: string;
  name: string;
  udp?: string;
  dot?: string;
  doh?: string;
  doq?: string;
}
export interface DNSQueryResult {
  answers: { name: string; type: string; ttl: number; data: string }[];
  rcode: string;
  ad: boolean;
  durationMs: number;
  sizeBytes: number;
  transport: DNSTransport;
  resolver: string;
  dnssec: "secure" | "insecure" | "bogus" | "indeterminate" | "not_requested";
}
export interface DNSCompareResult {
  results: {
    transport: DNSTransport;
    durationMs: number | null;
    ok: boolean;
    sizeBytes: number | null;
    error?: string;
  }[];
}

// ---- Labs ----
export interface Impairment {
  delayMs: number;
  jitterMs: number;
  lossPct: number;
  duplicatePct: number;
  reorderPct: number;
  rateKbitDown: number | null;
  rateKbitUp: number | null;
  queueLimitPackets: number | null;
}
export interface NetworkProfile {
  id: string;
  name: string;
  description: string;
  impairment: Impairment;
  illustrative: true;
}
export interface Workload {
  requests: number;
  concurrency: number;
  payloadBytes: number;
  warmup: number;
  durationSec: number;
  reuseConnections: boolean;
}
export type HttpProto = "h1" | "h2" | "h3";
export interface NetSimRequest {
  protocol: HttpProto;
  profileId?: string;
  impairment: Impairment;
  workload: Workload;
}
export interface Environment {
  goVersion: string;
  os: string;
  arch: string;
  quicGo: string;
  hostname?: string;
  profile: string;
  network: string;
  impairment: Impairment | null;
}
export interface NetSimResult {
  id: string;
  request: NetSimRequest;
  configured: Impairment;
  applied: { verified: boolean; qdisc: string | null };
  observed: {
    rtt: Stats;
    latency: Stats;
    ttfb: Stats;
    throughputBps: number | null;
    completed: number;
    failed: number;
    packetsSent: number | null;
    packetsLost: number | null;
    retransmissions: number | null;
    jitterMs: number | null;
  };
  timeline: { t: number; latencyMs: number | null; ok: boolean }[];
  environment: Environment;
  startedAt: string;
  finishedAt: string;
}

export type BenchScenario =
  | "fresh"
  | "warm"
  | "sequential"
  | "concurrent"
  | "small"
  | "large"
  | "many-small"
  | "mixed";
export interface BenchRequest {
  protocols: HttpProto[];
  scenario: BenchScenario;
  iterations: number;
  warmup: number;
  concurrency: number;
  payloadBytes: number;
  reuseConnections: boolean;
  profileId?: string;
  order: "alternate" | "random" | "sequential";
}
export interface BenchProtocolResult {
  protocol: string;
  negotiated: string | null;
  fallbackCount: number;
  samples: number;
  success: number;
  failed: number;
  connect: Stats;
  tls: Stats;
  ttfb: Stats;
  total: Stats;
  throughputBps: number | null;
  requestsPerSec: number | null;
  bytes: number;
  reusedConnections: number;
  cpuMs: number | null;
  memBytes: number | null;
  raw: { i: number; totalMs: number | null; ttfbMs: number | null; ok: boolean }[];
}
export interface BenchResult {
  id: string;
  request: BenchRequest;
  startedAt: string;
  finishedAt: string;
  environment: Environment;
  protocols: BenchProtocolResult[];
  notes: string[];
}

export type HandshakeMode =
  | "tcp-tls12"
  | "tcp-tls13"
  | "h2-tls13"
  | "h3"
  | "tls13-resumed"
  | "h3-resumed"
  | "pq-hybrid"
  | "classical";
export interface HandshakeSession {
  id: string;
  mode: HandshakeMode;
  createdAt: string;
  events: ProtocolEvent[];
  summary: {
    totalMs: number | null;
    flights: number;
    packets: number | null;
    bytes: number | null;
    negotiatedProtocol: string | null;
    tlsVersion: string | null;
    group: string | null;
    certAlgorithm: string | null;
    resumed: boolean;
    timeToFirstRequestMs: number | null;
    timeToFirstResponseMs: number | null;
    observationPoint: string;
  };
  sources: Evidence[];
  notes: string[];
}

export type FieldVisibility =
  | "visible"
  | "encrypted"
  | "indirect"
  | "inferable"
  | "not_assessed"
  | "not_applicable";

export type ECHMode = "conventional" | "ech" | "encrypted-dns" | "ech-encrypted-dns";
export interface ECHLabResult {
  id: string;
  mode: ECHMode;
  states: string[];
  echOffered: boolean;
  echAccepted: boolean;
  outerSNI: string | null;
  innerSNI: string | null;
  dnsTransport: "plain" | "doh" | "dot" | "none";
  dnsQueryVisible: boolean;
  observations: {
    field: string;
    visibility: FieldVisibility;
    value: string | null;
    explanation: string;
  }[];
  events: ProtocolEvent[];
  evidence: string;
  limitations: string[];
  createdAt: string;
}

export type PerspectiveId =
  | "local_network"
  | "access_provider"
  | "dns_resolver"
  | "tls_terminator"
  | "destination";
export interface ObserverMatrix {
  perspectives: {
    id: PerspectiveId;
    name: string;
    fields: { field: string; visibility: FieldVisibility; explanation: string }[];
  }[];
  evidence: "laboratory" | "model";
  notes: string[];
}
export interface ObserverRequest {
  https: boolean;
  ech: boolean;
  dns: "plain" | "doh" | "dot" | "doq";
  http3: boolean;
  evidenceSessionId?: string;
}

export interface MigrationResult {
  id: string;
  supported: boolean;
  migrated: boolean;
  newConnection: boolean;
  pathA: string;
  pathB: string;
  interruptionMs: number | null;
  bytesBefore: number;
  bytesAfter: number;
  pathValidated: boolean | null;
  events: ProtocolEvent[];
  tcpComparison: { survived: boolean; reconnectMs: number | null; note: string } | null;
  evidence: string;
  notes: string[];
}

export interface CongestionResult {
  id: string;
  protocol: string;
  algorithm: string;
  algorithmVerified: boolean;
  series: {
    t: number;
    throughputBps: number | null;
    rttMs: number | null;
    cwndBytes: number | null;
    bytesInFlight: number | null;
    lost: number | null;
  }[];
  summary: { goodputBps: number | null; retransmissions: number | null };
  notes: string[];
}

export interface WebTransportInfo {
  available: boolean;
  url: string | null;
  certHashSHA256: string | null;
  reason?: string;
}

export interface CaptureSummary {
  id: string;
  filename: string;
  format: "pcap" | "pcapng" | "qlog";
  packets: number;
  durationMs: number | null;
  protocols: Record<string, number>;
  truncated: boolean;
  warning: string;
}
export interface PacketRow {
  n: number;
  t: number;
  src: string;
  dst: string;
  proto: string;
  length: number;
  info: string;
  quic?: {
    header: "long" | "short";
    type: string | null;
    version: string | null;
    dcid: string | null;
    scid: string | null;
  };
  hex?: string;
}
// ConnectionGroup shape is not specified in API.md; UI treats it loosely.
export interface ConnectionGroup {
  id?: string;
  key?: string;
  proto?: string;
  src?: string;
  dst?: string;
  packets?: number;
  bytes?: number;
  [k: string]: unknown;
}
export interface PacketPage {
  total: number;
  packets: PacketRow[];
  connections: ConnectionGroup[];
}

// ---- GRC ----
export interface ControlsCatalogue {
  frameworks: { id: string; name: string; controls: { id: string; title: string; description: string }[] }[];
  mappings: { findingRule: string; controls: string[] }[];
}
export interface ControlStatus {
  controlId: string;
  framework: string;
  title: string;
  status: "supported" | "gap" | "partial" | "not_assessed";
  findings: string[];
}
export interface Advice {
  phases: {
    name: string;
    items: { title: string; rationale: string; effort: "low" | "medium" | "high"; priority: number }[];
  }[];
}
export interface ConfigRequest {
  server: "caddy" | "nginx";
  http3: boolean;
  hsts: boolean;
  ech: boolean;
  pq: boolean;
  domain: string;
}
export interface Observatory {
  total: number;
  http3Pct: number;
  echPct: number;
  pqPct: number;
  tls13Pct: number;
  byVersion: Record<string, number>;
}
export interface ReportEntry {
  id: string;
  kind: string;
  target: string;
  createdAt: string;
  formats: string[];
}
