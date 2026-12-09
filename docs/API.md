# ProtocolX API contract (v1)

Single source of truth for the HTTP contract between `frontend/` and `backend/`.
Base path: `/api`. All bodies are JSON (`application/json`) unless stated.
Timestamps are RFC 3339 strings. Durations are **milliseconds as floats** and are
`null` when the value was not observable — `null` never means zero.

Errors: `{"error": {"code": "string", "message": "string"}}` with a 4xx/5xx status.
Codes used: `invalid_input`, `blocked_target`, `capability_unavailable`, `not_found`,
`rate_limited`, `timeout`, `internal`.

## Shared types

```ts
type Evidence = "observed" | "endpoint-telemetry" | "qlog" | "pcap" | "dns" | "illustrated" | "prerecorded";
type Confidence = "high" | "medium" | "low";

type CapabilityStatus = "available" | "unavailable" | "degraded" | "unknown";
interface Capability {
  id: string;            // "api","database","http3","quic","ech","pq_tls","netns","netem","pcap","udp","lab_worker","webtransport","doq","dnssec"
  name: string;
  status: CapabilityStatus;
  detail: string;        // what was actually checked / why unavailable
  requirement?: string;  // what is needed to enable it
  checkedAt: string;
}

// Normalised protocol event (Live Handshake Visualizer, QUIC Inspector, packets)
interface ProtocolEvent {
  id: string;
  t: number;                    // ms relative to session start (monotonic)
  at?: string;                  // absolute timestamp where meaningful
  protocol: "tcp" | "tls" | "quic" | "http1" | "http2" | "http3" | "dns" | "ech" | "app";
  type: string;                 // e.g. "syn","syn_ack","ack","client_hello","server_hello","encrypted_extensions","certificate","finished","packet_sent","packet_received","stream_open","headers","data","connection_close","retry","version_negotiation","path_challenge","path_response"
  direction: "client_to_server" | "server_to_client" | "local";
  src?: string; dst?: string;   // "client" | "server" | "ip:port"
  packetNumber?: number | null;
  packetType?: string | null;   // quic: initial|handshake|0RTT|1RTT|retry|version_negotiation
  streamId?: number | null;
  frames?: string[] | null;
  size?: number | null;         // bytes
  connectionId?: string | null;
  detail?: Record<string, unknown>;
  evidence: Evidence;
  confidence: Confidence;
  visibility: "passive" | "client" | "server" | "decrypted-lab";
}

interface Stats { n: number; min: number|null; max: number|null; mean: number|null; median: number|null;
  stddev: number|null; p50: number|null; p90: number|null; p95: number|null; p99: number|null; }

interface Job { id: string; kind: "benchmark"|"netsim"|"migration"|"congestion"|"handshake"|"ech";
  status: "queued"|"running"|"completed"|"failed"|"cancelled"; createdAt: string; startedAt?: string;
  finishedAt?: string; progress: number /*0..1*/; error?: string; resultId?: string; params: unknown; }
```

SSE stream for any job: `GET /api/jobs/{id}/events` → `event: progress|metric|log|done|error`,
`data:` JSON. `metric` data: `{t, completed, failed, latencyMs|null, throughputBps|null, activeConns, protocol}`.

## System
| Method | Path | Result |
|---|---|---|
| GET | `/api/health` | `{status:"ok", version, profile:"core"|"lab"|"demo", db:"up"|"down"|"memory", uptimeSec}` |
| GET | `/api/capabilities` | `{profile, items: Capability[], labWorker: {reachable, url?, workers:number}}` |
| GET | `/api/dashboard` | see below |
| GET | `/api/jobs` / `/api/jobs/{id}` | `Job[]` / `Job` |
| DELETE | `/api/jobs/{id}` | cancel → `Job` |
| GET | `/api/settings` / PUT | `{demoData:boolean, defaultResolver, theme}` |

Dashboard:
```ts
{ kpis: { assessments:number, http3Endpoints:number, quicConnections:number, benchmarks:number,
          avgLatencyMs:number|null, echSessions:number, findings:number, labStatus:CapabilityStatus },
  adoption: { http1:number, http2:number, http3:number, total:number },
  latencyTrend: {at:string, ms:number, protocol:string}[],
  benchmarkSummary: {id, at, protocols: {protocol, medianMs:number|null, successRate:number}[]}[],
  recentFindings: Finding[],  recentExperiments: Job[],  runningJobs: Job[],
  echResults: {accepted:number, rejected:number, notOffered:number, inconclusive:number},
  negotiation: {requested:string, negotiated:string, count:number}[],
  demo: boolean /* true only if labelled sample data is included */ }
```

## Protocol inspection (public targets, SSRF-guarded, low impact)
`target` is a domain or `https://` URL. Lab targets use ids: `lab:h1`, `lab:h2`, `lab:h3`, `lab:ech`.

| Method | Path | Body | Result |
|---|---|---|---|
| POST | `/api/scan` | `{target}` | `Assessment` (stored) |
| GET | `/api/assessments` | | `AssessmentSummary[]` — `{id, target, host, startedAt, tlsVersion, h2, http3, ech, pq, findings:number /*non-informational*/, findingCounts:Record<severity,number>, scores:{transportSecurity, modernisation, privacy: number\|null}, demo}` |
| GET | `/api/assessments/{id}` | | `Assessment` |
| GET | `/api/assessments/{id}/export?format=json\|risklattice\|markdown\|csv` | | file |
| POST | `/api/inspect/tls` | `{target}` | `TLSReport` |
| POST | `/api/inspect/http` | `{target, method:"GET"\|"HEAD", protocol:"auto"\|"h1"\|"h2"\|"h3"}` | `HTTPReport` |
| POST | `/api/inspect/quic` | `{target}` | `QUICReport` |
| POST | `/api/inspect/certificates` | `{target}` | `{chain: Certificate[], verified:boolean, verifyError?:string, ocspStapled:boolean, sctCount:number}` |
| POST | `/api/inspect/fallback` | `{target}` | `FallbackReport` |
| POST | `/api/inspect/pq` | `{target}` | `PQReport` |

```ts
interface Assessment { id; target; host; startedAt; durationMs; scannerVersion;
  dns: DNSReport; tls: TLSReport|null; http: { h1: HTTPProbe; h2: HTTPProbe; h3: HTTP3Probe };
  altSvc: string|null; headers: SecurityHeaders; ech: ECHDiscovery; pq: PQReport|null;
  findings: Finding[]; scores: { transportSecurity: Score; modernisation: Score; privacy: Score };
  limitations: string[]; }
interface HTTPProbe { status:"negotiated"|"not_negotiated"|"failed"|"not_tested"; negotiated: string|null;
  statusCode:number|null; connectMs:number|null; tlsMs:number|null; ttfbMs:number|null; totalMs:number|null; error?:string }
interface HTTP3Probe extends HTTPProbe { state: "advertised"|"attempted"|"negotiated"|"failed"|"unsupported_by_scanner"|"inconclusive"|"not_advertised";
  advertised:boolean; quicVersion:string|null; handshakeMs:number|null; }
interface TLSReport { version; cipherSuite; alpn:string|null; group:string|null; groupIsHybridPQ:boolean;
  serverName; resumed:boolean; handshakeMs:number|null; chain: Certificate[]; verified:boolean;
  verifyError?:string; ocspStapled:boolean; sctCount:number; supportedVersions: {version, supported:boolean|null}[];
  method:string; observedAt:string; confidence:Confidence; limitations:string[] }
interface Certificate { subject; issuer; serial; notBefore; notAfter; daysRemaining:number; sans:string[];
  publicKeyAlgorithm; publicKeyBits:number|null; signatureAlgorithm; keyUsage:string[]; extKeyUsage:string[];
  isCA:boolean; pathLen:number|null; fingerprintSHA256; pem; }
interface DNSReport { a:string[]; aaaa:string[]; cname:string|null; https: SVCBRecord[]; resolver:string; durationMs:number|null; error?:string }
interface SVCBRecord { priority:number; target:string; alpn:string[]; hasECH:boolean; echConfigBytes:number|null;
  ipv4hint:string[]; ipv6hint:string[]; port:number|null; raw:string }
interface ECHDiscovery { configPresent:boolean; source:string|null; publicName:string|null; configs: {version:string, publicName:string, kem:string, cipherSuites:string[]}[];
  state: "not_discovered"|"discovered"|"valid"|"invalid"; note:string }
interface PQReport { offered:string[]; negotiated:string|null; state:"hybrid_confirmed"|"classical_confirmed"|"hybrid_not_negotiated"|"unavailable"|"inconclusive"; tlsVersion:string|null; certificateAlgorithm:string|null; note:string }
interface SecurityHeaders { hsts:{present:boolean, maxAge:number|null, includeSubDomains:boolean, preload:boolean};
  csp:boolean; xContentTypeOptions:boolean; xFrameOptions:boolean; referrerPolicy:boolean; permissionsPolicy:boolean; raw: Record<string,string> }
interface Finding { id; assetTarget; title; observation; testMethod; evidence:string; expected; actual;
  securityImpact; businessImplications; severity:"informational"|"low"|"medium"|"high"|"critical";
  confidence:Confidence; category:"security"|"modernisation"|"privacy"; standards:string[]; controls:string[];
  recommendation; verification; limitations; timestamp }
interface Score { value:number|null /*0..100, null if coverage too low*/; coverage:number /*0..1*/;
  confidence:Confidence; methodologyVersion:string;
  criteria: {id, name, weight:number, points:number|null, maxPoints:number, assessed:boolean, evidence:string}[] }
interface QUICReport { target; attempted:boolean; negotiated:boolean; version:string|null; alpn:string|null;
  handshakeMs:number|null; events: ProtocolEvent[]; transportParameters: Record<string, string|number>|null;
  packetsSent:number|null; packetsReceived:number|null; packetsLost:number|null; minRttMs:number|null; smoothedRttMs:number|null;
  closeReason:string|null; error?:string; limitations:string[] }
interface FallbackReport { target; steps: {requested, offered:string|null, attempted:string, negotiated:string|null,
  result:"success"|"failed"|"fallback", reason:string|null, evidence:string}[]; summary; troubleshooting:string[] }
interface HTTPReport { url; protocol:string|null; method; statusCode:number|null; responseHeaders:Record<string,string>;
  sizeBytes:number|null; compressed:string|null; reused:boolean; redirects:{from,to,status}[]; timing:{dnsMs,connectMs,tlsMs,ttfbMs,totalMs}; altSvc:string|null }
```

## DNS Security Centre
| Method | Path | Body | Result |
|---|---|---|---|
| GET | `/api/dns/resolvers` | | `{id,name,udp?,dot?,doh?,doq?}[]` |
| POST | `/api/dns/query` | `{name, type, transport:"udp"\|"tcp"\|"dot"\|"doh"\|"doq", resolver}` | `{answers:{name,type,ttl,data}[], rcode, ad:boolean, durationMs, sizeBytes, transport, resolver, dnssec:"secure"\|"insecure"\|"bogus"\|"indeterminate"\|"not_requested"}` |
| POST | `/api/dns/compare` | `{name, type, resolver}` | `{results: {transport, durationMs:number|null, ok:boolean, sizeBytes:number|null, error?:string}[]}` |

## Flagship laboratories (Lab profile; respond `capability_unavailable` otherwise)
| Method | Path | Body | Result |
|---|---|---|---|
| GET | `/api/lab/profiles` | | `NetworkProfile[]` |
| POST | `/api/lab/experiments` | `NetSimRequest` | `Job` |
| GET | `/api/lab/experiments/{id}` | | `NetSimResult` |
| POST | `/api/bench` | `BenchRequest` | `Job` |
| GET | `/api/bench` / `/api/bench/{id}` | | `BenchResult[]` / `BenchResult` |
| GET | `/api/bench/{id}/export?format=csv\|json` | | file |
| POST | `/api/handshake/capture` | `{mode:"tcp-tls12"\|"tcp-tls13"\|"h2-tls13"\|"h3"\|"tls13-resumed"\|"h3-resumed"\|"pq-hybrid"\|"classical", profile?:string}` | `HandshakeSession` |
| GET | `/api/sessions` / `/api/sessions/{id}` / `/api/sessions/{id}/trace` | | list / `HandshakeSession` / raw JSON trace |
| POST | `/api/ech/run` | `{mode:"conventional"\|"ech"\|"encrypted-dns"\|"ech-encrypted-dns", dnsTransport?:"doh"\|"dot"}` | `ECHLabResult` |
| POST | `/api/observer/matrix` | `{https:boolean, ech:boolean, dns:"plain"\|"doh"\|"dot"\|"doq", http3:boolean, evidenceSessionId?:string}` | `ObserverMatrix` |
| POST | `/api/lab/migration` | `{transfer:"bulk", pathSwitchAfterMs:number}` | `MigrationResult` |
| POST | `/api/lab/congestion` | `{protocol:"tcp"\|"quic", algorithm:"cubic"\|"bbr"\|"reno"\|"default", profile}` | `Job` → `CongestionResult` |
| GET | `/api/webtransport/info` | | `{available:boolean, url:string|null, certHashSHA256:string|null /*lowercase hex*/, reason?:string}` |
| POST | `/api/packets/upload` | multipart `file` (≤ 25 MiB pcap/pcapng/qlog) | `CaptureSummary` |
| GET | `/api/packets/{id}?offset=&limit=&proto=&src=&dst=&minSize=&maxSize=` | | `{total, packets: PacketRow[], connections: ConnectionGroup[]}` |

```ts
interface Impairment { delayMs:number /*one-way, 0..2000*/; jitterMs:number /*0..500*/; lossPct:number /*0..30*/;
  duplicatePct:number /*0..10*/; reorderPct:number /*0..25*/; rateKbitDown:number|null /*64..1_000_000*/;
  rateKbitUp:number|null; queueLimitPackets:number|null /*10..10000*/; }
interface NetworkProfile { id; name; description; impairment: Impairment; illustrative: true }
interface Workload { requests:number /*1..2000*/; concurrency:number /*1..64*/; payloadBytes:number /*0..50MiB*/;
  warmup:number /*0..50*/; durationSec:number /*1..300*/; reuseConnections:boolean }
interface NetSimRequest { protocol:"h1"|"h2"|"h3"; profileId?:string; impairment:Impairment; workload:Workload }
interface NetSimResult { id; request:NetSimRequest; configured:Impairment; applied: {verified:boolean, qdisc:string|null};
  observed: { rtt:Stats; latency:Stats; ttfb:Stats; throughputBps:number|null; completed:number; failed:number;
    packetsSent:number|null; packetsLost:number|null; retransmissions:number|null; jitterMs:number|null };
  timeline: {t, latencyMs:number|null, ok:boolean}[]; environment: Environment; startedAt; finishedAt }
interface BenchRequest { protocols:("h1"|"h2"|"h3")[]; scenario:"fresh"|"warm"|"sequential"|"concurrent"|"small"|"large"|"many-small"|"mixed";
  iterations:number /*1..1000*/; warmup:number; concurrency:number; payloadBytes:number; reuseConnections:boolean;
  profileId?:string /* requires lab; omitted = direct loopback endpoint */; order:"alternate"|"random"|"sequential" }
interface BenchResult { id; request; startedAt; finishedAt; environment: Environment;
  protocols: { protocol; negotiated:string|null; fallbackCount:number; samples:number; success:number; failed:number;
    connect:Stats; tls:Stats; ttfb:Stats; total:Stats; throughputBps:number|null; requestsPerSec:number|null;
    bytes:number; reusedConnections:number; cpuMs:number|null; memBytes:number|null; raw:{i:number, totalMs:number|null, ttfbMs:number|null, ok:boolean}[] }[];
  notes:string[] }
interface Environment { goVersion; os; arch; quicGo:string; hostname?:string; profile:string; network:string /*"loopback"|"netns-netem"*/; impairment:Impairment|null }
interface HandshakeSession { id; mode; createdAt; events: ProtocolEvent[]; summary: { totalMs:number|null;
  flights:number; packets:number|null; bytes:number|null; negotiatedProtocol:string|null; tlsVersion:string|null;
  group:string|null; certAlgorithm:string|null; resumed:boolean; timeToFirstRequestMs:number|null;
  timeToFirstResponseMs:number|null; observationPoint:string }; sources: Evidence[]; notes:string[] }
interface ECHLabResult { id; mode; states: string[] /* ordered state IDs: config_discovered | config_valid | not_offered | offered | accepted | rejected | retry_config_received | connection_failed | unsupported_client | unsupported_server | inconclusive */; echOffered:boolean; echAccepted:boolean;
  outerSNI:string|null; innerSNI:string|null; dnsTransport:"plain"|"doh"|"dot"|"none"; dnsQueryVisible:boolean;
  observations: {field, visibility:"visible"|"encrypted"|"indirect"|"inferable"|"not_assessed"|"not_applicable", value:string|null, explanation}[];
  events: ProtocolEvent[]; evidence: string; limitations: string[]; createdAt }
interface ObserverMatrix { perspectives: {id:"local_network"|"access_provider"|"dns_resolver"|"tls_terminator"|"destination",
  name, fields: {field, visibility: "visible"|"encrypted"|"indirect"|"inferable"|"not_assessed"|"not_applicable", explanation}[]}[];
  evidence: "laboratory"|"model"; notes:string[] }
interface MigrationResult { id; supported:boolean; migrated:boolean; newConnection:boolean; pathA; pathB;
  interruptionMs:number|null; bytesBefore:number; bytesAfter:number; pathValidated:boolean|null; events:ProtocolEvent[];
  tcpComparison: {survived:boolean, reconnectMs:number|null, note:string}|null; evidence:string; notes:string[] }
interface CongestionResult { id; protocol; algorithm; algorithmVerified:boolean; series: {t, throughputBps:number|null,
  rttMs:number|null, cwndBytes:number|null, bytesInFlight:number|null, lost:number|null}[]; summary:{goodputBps:number|null, retransmissions:number|null}; notes:string[] }
interface CaptureSummary { id; filename; format:"pcap"|"pcapng"|"qlog"; packets:number; durationMs:number|null;
  protocols:Record<string,number>; truncated:boolean; warning:string }
interface PacketRow { n:number; t:number; src; dst; proto; length:number; info; quic?: {header:"long"|"short", type:string|null, version:string|null, dcid:string|null, scid:string|null}; hex?:string }
```

## GRC, reporting and resources
| Method | Path | Result |
|---|---|---|
| GET | `/api/controls` | `{frameworks: {id,name,controls:{id,title,description}[]}[], mappings: {findingRule, controls:string[]}[]}` |
| GET | `/api/assessments/{id}/controls` | `{controlId, framework, title, status:"supported"|"gap"|"partial"|"not_assessed", findings:string[]}[]` |
| GET | `/api/assessments/{id}/advice` | `{phases:{name, items:{title, rationale, effort:"low"|"medium"|"high", priority:number}[]}[]}` |
| POST | `/api/config/generate` | body `{server:"caddy"\|"nginx", http3:boolean, hsts:boolean, ech:boolean, pq:boolean, domain}` → `{config:string, notes:string[]}` |
| GET | `/api/observatory` | aggregates across stored assessments: `{total, http3Pct, echPct, pqPct, tls13Pct, byVersion:Record<string,number>}` |
| GET | `/api/reports` | `{id, kind, target, createdAt, formats:string[]}[]` |
