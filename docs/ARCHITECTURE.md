# ProtocolX architecture

Single source of truth for architecture decisions. Keep it short; update it when a decision changes.

## Shape

```
frontend (Next.js, :3000) ──/api──▶ protocolx-api (Go, :8080) ──▶ PostgreSQL (or in-memory store)
                                         │  internal network only, NDJSON streaming
                                         ▼
                                  protocolx-lab (Go worker, :7070, only NET_ADMIN+NET_RAW+SYS_ADMIN)
                                         │ ip netns / tc netem / tcpdump (fixed argv, no shell)
                         ┌───────────────┴────────────────┐
                    netns px-cli ── veth ── netns px-rtr ── veth ── netns px-srv
                    protocolx bench/handshake        netem both ways      protocolx-testserver (h1/h2/h3, ECH)
```

* **One Go module** (`backend/`, module path `protocolx`) builds four binaries:
  * `cmd/protocolx-api` — public API, scanner, inspectors, DNS centre, assessment/scoring, stores results.
  * `cmd/protocolx` — CLI (`scan`, `bench`, `handshake`, `migrate`, `ech`, `version`); also the instrumented lab client. `bench`, `handshake` and `migrate` refuse hosts that resolve to public addresses.
  * `cmd/protocolx-testserver` — deterministic HTTP/1.1 + HTTP/2 (TCP) and HTTP/3 (UDP) on the same port with one handler, plus a QUIC migration endpoint (ALPN `protocolx-migrate`) on port + 1; optional ECH; qlog output.
  * `cmd/protocolx-lab` — privileged-but-minimal lab worker (Linux only at runtime).
* **No Python in v1.** Everything (pcap parsing via pure-Go gopacket readers, statistics, reports) is Go. Python is not needed and would duplicate the backend.
* **ECH and hybrid PQ-TLS use Go `crypto/tls`** (Go ≥1.26: `EncryptedClientHelloKeys`, `ConnectionState.ECHAccepted`, `ConnectionState.CurveID`, `X25519MLKEM768`, `SecP256r1MLKEM768`, `SecP384r1MLKEM1024`). No hand-written HPKE. ProtocolX only serialises the public ECHConfig structure (RFC 9849 §4).
* **QUIC/HTTP/3** via `quic-go` v0.66 (qlog tracer, `Conn.AddPath`/`Path.Probe`/`Path.Switch` for migration). WebTransport via `webtransport-go`.

## Profiles
| Profile | Compose profile | Services | Privileges |
|---|---|---|---|
| A Core | `core` | frontend, api, postgres | none |
| B Full Lab | `lab` | core + lab worker | lab worker only: `cap_add: [NET_ADMIN, NET_RAW, SYS_ADMIN]` (SYS_ADMIN is required by `ip netns add` mount namespace bind-mounts); no docker socket anywhere |
| C Demo | `demo` | frontend, api with `PX_PROFILE=demo` | none; scanner limited to a fixed allow-list, labs serve **prerecorded, labelled** fixtures from `samples/` |

Core still measures for real: benchmarks and handshake captures run against an in-process test server on loopback and are labelled `network: "loopback"` (no impairment). Impaired runs require the lab worker. Nothing is ever estimated in place of a measurement.

## Internal contracts

### CLI JSONL (used by lab worker inside `px-cli`)
Common flags: `--target https://HOST:PORT --ca PEM --server-name NAME --jsonl`. Every stdout line is one JSON object with a `type`; non-JSON lines are treated as logs.

* `protocolx bench --protocol h1|h2|h3 --requests N --concurrency C --payload BYTES --warmup W [--reuse]`
  * `{"type":"sample","i":0,"t":12.3,"protocol":"h3","negotiated":"HTTP/3.0","ok":true,"statusCode":200,"connectMs":1.2,"tlsMs":null,"ttfbMs":3.1,"totalMs":4.0,"bytes":1024,"reused":false,"error":"","warmup":true?}` — `null` = not observable (h3 `connectMs` is the full QUIC handshake, `tlsMs` is null).
  * `{"type":"summary","protocol":…,"samples":…,"success":…,"failed":…,"connect":Stats,"tls":Stats,"ttfb":Stats,"total":Stats,"requestsPerSec":…,"throughputBps":…,"negotiated":{proto:count},"wallMs":…}`
* `protocolx handshake --mode MODE` → `{"type":"session","session":<HandshakeSession>}` (client-side capture).
* `protocolx migrate --mode quic|tcp --local-a IP --local-b IP --switch-after-ms N [--migrate-port P]` → `{"type":"log",…}` lines, then `{"type":"result","result":<MigrationResult>}` (quic) or `{"type":"result","result":{"survived","reconnectMs","note"}}` (tcp).
* `protocolx scan URL` / `protocolx ech --mode M` print one JSON document (`{"type":"assessment"|"result",…}` with `--jsonl`).

`protocolx-testserver --addr HOST:PORT (--cert C --key K | --cert-dir DIR) [--qlog-dir D] [--ech-public-name NAME] [--migrate-addr A|off]` prints a line containing `listening` when ready. Paths: `/payload?bytes=N` (deterministic bytes, `Cache-Control: no-store`), `/health`, `/echo-proto`.

### Lab worker (`:7070`, internal network only)
* `GET /health` → `{"status":"ok"}`
* `GET /capabilities` → `{"items": Capability[]}` (probes: netns, tc netem, tcpdump, UDP, binaries present).
* `POST /run` body `{"kind":"netsim"|"bench"|"handshake"|"congestion"|"migration"|"capture", "params":{…}}` → `application/x-ndjson` stream of `{"type":"log"|"metric"|"sample"|"event"|"result"|"error", ...}`. The final line is `result` or `error`. Closing the request cancels the run; the worker always tears down namespaces/qdiscs (deferred + startup sweep of `px-*` namespaces).

## Safety invariants
* Public scanner: `internal/netsafe` resolves once, rejects loopback/private/link-local/CGNAT/multicast/reserved/metadata IPs (v4+v6, incl. v4-mapped), and dials the **validated IP** (DNS-rebinding safe). Redirects are re-validated. Response bodies capped. Per-IP token bucket rate limit.
* High-volume traffic only targets lab endpoints (`lab:*` ids or the netns server). External targets get single, bounded probes.
* Lab parameters are typed and range-checked (`internal/lab/spec`), converted to argv slices — no shell, no user strings in commands.
* Captures happen only on lab veths inside lab namespaces.
* Uploaded pcaps: size cap, parse with timeout and packet cap, temp files deleted.
* The lab CA lives in the data volume; clients trust it explicitly via `RootCAs`; never `InsecureSkipVerify` in measurement paths; OS trust store never modified.

## Ownership (parallel work)
* `frontend/**` — frontend agent.
* `backend/internal/lab/**`, `backend/cmd/protocolx-lab/**`, `deploy/lab/**`, `docs/LAB.md` — lab agent.
* Everything else in `backend/`, `deploy/`, `.github/`, root docs — core.
* Only core edits `backend/go.mod`/`go.sum`.
