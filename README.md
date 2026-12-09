<div align="center">

<img src="docs/media/banner.png" alt="ProtocolX. Engineering the next internet, measured, not estimated." width="100%">

### An open-source laboratory for TLS 1.3, QUIC, HTTP/3, Encrypted Client Hello, encrypted DNS and hybrid post-quantum key exchange.

[![CI](https://github.com/het-P301204/ProtocolX/actions/workflows/ci.yml/badge.svg)](https://github.com/het-P301204/ProtocolX/actions/workflows/ci.yml)
[![License: Apache-2.0](https://img.shields.io/badge/license-Apache--2.0-8b5cf6)](LICENSE)
![Go 1.27](https://img.shields.io/badge/Go-1.27-22d3ee?logo=go&logoColor=white)
![Next.js 16](https://img.shields.io/badge/Next.js-16-0b0b12?logo=nextdotjs&logoColor=white)
![QUIC · HTTP/3](https://img.shields.io/badge/QUIC%20%C2%B7%20HTTP%2F3-RFC%209000%20%7C%209114-8b5cf6)
![ECH](https://img.shields.io/badge/ECH-RFC%209849-3ddc97)
![X25519MLKEM768](https://img.shields.io/badge/hybrid%20PQ-X25519MLKEM768-a78bfa)

[Quick start](#quick-start) · [Laboratories](#the-four-flagship-laboratories) · [Screenshots](#screenshots) · [Architecture](#architecture) · [Safety](#safety-by-design) · [API](docs/API.md) · [Methodology](docs/METHODOLOGY.md) · [Lab guide](docs/LAB.md)

</div>

---

ProtocolX runs **real** connections over the protocols that carry the modern web, records every handshake message from the socket or from qlog, impairs the network with the Linux kernel's own `tc netem`, and measures what actually happens. When something can't be observed, ProtocolX shows `null` with the reason instead of an estimate. Illustrative diagrams and prerecorded data are always labelled.

<p align="center">
  <img src="docs/media/handshake-replay.gif" width="860" alt="Animated replay of a captured HTTP/3 connection: packets travel between client and server while the event log and the qlog event detail update.">
  <br>
  <sub>The <b>Live Handshake Visualizer</b> replaying a real HTTP/3 connection, captured from quic-go qlog at both endpoints: 97 events, 14 packets, <code>X25519MLKEM768</code>, 4.21 ms to the first response. Playback is time-dilated for readability; the recorded timestamps are unchanged.</sub>
</p>

> [!IMPORTANT]
> **Status: 1.0.0.** A working local laboratory for learning, protocol engineering and low-impact assessment. It has not been independently audited. The Core profile runs on any OS; network impairment (netns, netem, tcpdump) needs a Linux kernel. See [what has and hasn't been verified](#project-status).

## Why ProtocolX

| Principle | What it means in practice |
|---|---|
| **Measured, not estimated** | Timings, sizes, packets and handshake steps come from connections that actually ran. An unobservable value is `null` with an explanation, never a guess. |
| **Real protocol stacks** | Go `crypto/tls` for TLS 1.3, ECH and hybrid ML-KEM groups; quic-go for QUIC, HTTP/3, qlog and path migration. No hand-written cryptography. |
| **Honest wording** | ECH hides the intended hostname; it is not anonymity. A hybrid key exchange is not a "quantum-safe" site. A missing HTTP/3 is not a vulnerability. HTTP/3 is reported as slower when it is. |
| **Low impact by default** | Public targets get single, bounded probes. High-volume traffic only ever goes to ProtocolX's own lab endpoints. |
| **Local by default** | Every port binds to `127.0.0.1`. The lab CA is never added to a trust store, and certificate verification is never switched off to make an experiment pass. |

## The four flagship laboratories

| | Laboratory | What it does |
|---|---|---|
| 1 | **Real Network Simulation Engine** | Builds an isolated `client ⇄ router ⇄ server` topology from Linux network namespaces and applies `tc netem` delay, jitter, loss, reordering and bandwidth limits. It reads back the kernel's applied qdisc to verify it, then runs real HTTP/1.1, HTTP/2 and HTTP/3 traffic through it. Ten editable presets (LAN, 4G-like, satellite-like and others) are labelled as illustrative conditions, not measurements of real carriers. |
| 2 | **Live Handshake Visualizer** | Captures real TCP+TLS 1.2/1.3, HTTP/2, QUIC/HTTP/3, resumed (PSK) and hybrid post-quantum (X25519MLKEM768) handshakes. Each capture comes from TLS records on the socket or from client and server qlog, and replays as a sequence diagram, packet flow, timeline, event table or state view. Two sessions can be compared side by side. |
| 3 | **ECH Privacy Lab** | Runs conventional HTTPS, real Encrypted Client Hello, encrypted DNS (DoH/DoT) and both combined against a controlled ECH server and a lab resolver. It shows exactly what an on-path observer can still read (outer SNI, IPs, sizes, timing, DNS when unencrypted) and what is encrypted. Acceptance is verified on both endpoints. |
| 4 | **HTTP/3 Benchmark Lab** | Compares h1, h2 and h3 on identical deterministic payloads with warm-up, alternating or randomised order, and full statistics (n, median, mean, σ, p90/p95/p99 only when the sample count supports them). Results are reported as measured, including when HTTP/3 is slower. |

### Also included

- **Protocol inspection.** A low-impact website scanner, plus TLS, certificate, HTTP and QUIC inspectors, a DNS Security Centre (DNS, DoT, DoH, DoQ, DNSSEC, HTTPS/SVCB records) and a protocol fallback inspector that traces negotiation step by step.
- **Advanced laboratories.** A pcap/pcapng/qlog packet explorer, real QUIC connection migration (PATH_CHALLENGE/PATH_RESPONSE) compared with TCP, a WebTransport playground, congestion control, a network-observer matrix and a protocol comparison studio.
- **Assurance.** Assessments become evidence-backed findings and three transparent scores (Transport Security, Protocol Modernisation, Network Privacy) with coverage and confidence; ISO 27001, NIST CSF, SP 800-52, PCI DSS and CIS control mappings; a migration advisor; configuration snippets; and JSON, Markdown and CSV exports.
- **Research and resources.** A protocol observatory, an RFC and draft reference, a protocol time machine, CLI and CI docs, a capability centre that says what this deployment can actually run and why, and dark and light themes.

## Screenshots

<table>
  <tr>
    <td width="50%"><img src="docs/screenshots/dashboard-dark.png" alt="Network engineering dashboard with measured counts and flagship lab status"><br><sub><b>Dashboard.</b> Measured results from this deployment and the live status of every lab. Sample data is badged as such.</sub></td>
    <td width="50%"><img src="docs/screenshots/handshake-sequence-dark.png" alt="Sequence diagram of a hybrid post-quantum TLS 1.3 handshake with TCP and TLS arrows"><br><sub><b>Hybrid PQ handshake.</b> TCP + TLS 1.3 with <code>X25519MLKEM768</code>, replayed event by event. The 1,455-byte ClientHello carries the ML-KEM key share.</sub></td>
  </tr>
  <tr>
    <td><img src="docs/screenshots/handshake-compare-dark.png" alt="TCP plus TLS 1.3 and HTTP/3 over QUIC captures compared side by side"><br><sub><b>Side-by-side comparison.</b> TCP + TLS 1.3 next to HTTP/3 over QUIC, metric by metric and arrow by arrow.</sub></td>
    <td><img src="docs/screenshots/ech-lab-dark.png" alt="ECH lab showing outer and inner ClientHello and the network observer view"><br><sub><b>ECH Privacy Lab.</b> Real ECH acceptance: the wire shows <code>public.protocolx.test</code>, the true host <code>secret.protocolx.test</code> travels encrypted.</sub></td>
  </tr>
  <tr>
    <td><img src="docs/screenshots/ech-modes-dark.png" alt="Matrix of metadata visibility across four ECH and encrypted DNS modes"><br><sub><b>Observer matrix.</b> What an on-path observer can read in each of the four modes. IPs, sizes and timing stay visible in all of them.</sub></td>
    <td><img src="docs/screenshots/benchmark-dark.png" alt="HTTP/1.1, HTTP/2 and HTTP/3 benchmark results with median and p95 bars"><br><sub><b>HTTP/3 Benchmark Lab.</b> 50 fresh-connection samples per protocol after 5 discarded warm-ups. On loopback, HTTP/3 was slightly slower, and it says so.</sub></td>
  </tr>
  <tr>
    <td><img src="docs/screenshots/assessment-dark.png" alt="Transport security assessment with three scores, coverage and HTTP protocol support"><br><sub><b>Transport security assessment.</b> Three scores with coverage and confidence, and HTTP/3 shown as negotiated, not just advertised. Prerecorded sample from <code>samples/</code>.</sub></td>
    <td><img src="docs/screenshots/migration-light.png" alt="QUIC connection migration lab in the light theme"><br><sub><b>Connection migration.</b> A live QUIC connection moves to a new path and keeps going; the comparable TCP session has to reconnect.</sub></td>
  </tr>
  <tr>
    <td><img src="docs/screenshots/capabilities-light.png" alt="Capability centre listing runtime-probed capabilities in the light theme"><br><sub><b>Capability Centre.</b> Every capability is probed at runtime, with the reason it is or isn't available.</sub></td>
    <td align="center"><img src="docs/screenshots/mobile-light.png" width="250" alt="ECH Privacy Lab on a phone in the light theme"><br><sub><b>On a phone.</b> The ECH lab at 390 px.</sub></td>
  </tr>
</table>

<sub>Captured from the Core profile on Windows 11 (amd64), with every lab running against ProtocolX's own loopback endpoints. The assessment view and some dashboard totals use the labelled samples in <a href="samples/">samples/</a>; everything else was measured while the screenshots were taken.</sub>

## Quick start

### Option 1: Docker (recommended)

Run one profile at a time, then open <http://localhost:3000>:

```bash
make env
```

```bash
docker compose --profile core up -d --build
```

| Profile | Command | Use it for | Host |
|---|---|---|---|
| **Core** | `docker compose --profile core up -d --build` | Scanner, inspectors, handshake visualizer, ECH lab, loopback benchmarks, migration, WebTransport, packet explorer, GRC | any OS with Docker |
| **Full Lab** | `docker compose --profile lab up -d --build` | Everything in Core, plus netns/netem network simulation, impaired benchmarks, congestion control and captured handshakes | Linux host, or a Linux VM (Lima, Colima, UTM, WSL2): see [docs/LAB.md](docs/LAB.md) |
| **Restricted Demo** | `docker compose --profile demo up -d --build` | Showing ProtocolX safely: scans limited to an allowlist, labs replay prerecorded samples, nothing heavy runs | any OS |

Every port binds to `127.0.0.1`. The compose file is meant for local use and is not a hardened internet deployment.

### Option 2: from source

You need Go 1.27+ and Node 24+.

```bash
make run-api
```

```bash
make run-web
```

`run-api` starts the Core profile with an in-memory store on `:8080`; set `PX_DATABASE_URL` to use PostgreSQL. Without `make`, set `PX_PROFILE=core`, `PX_CERT_DIR=../.data/certs` and `PX_SAMPLES_DIR=../samples`, then run `go run ./cmd/protocolx-api` from `backend/`. This works on Windows too.

### The command-line tool

```bash
make build
```

```bash
backend/bin/protocolx scan https://example.com
```

```bash
backend/bin/protocolx-testserver --addr 127.0.0.1:8443 --cert-dir .data/certs
```

```bash
backend/bin/protocolx bench --target https://127.0.0.1:8443 --ca .data/certs/ca.pem --server-name localhost --protocol h3 --requests 50
```

`bench`, `handshake` and `migrate` only accept loopback or private-network endpoints. See the in-app **CLI** page or `protocolx <command> -h`.

### A five-minute tour

1. **Live Handshake Visualizer.** Capture *HTTP/3 over QUIC*, open *Packet flow* and press play. Then capture *Hybrid PQ key exchange* and compare the two side by side.
2. **ECH Privacy Lab.** Click *Run all four modes* and read the observer matrix: what ECH hides, and what it doesn't.
3. **HTTP/3 Benchmark Lab.** Run the default plan and look at the spread, not just the medians.
4. **Connection Migration Lab.** Move a live QUIC connection to a second path and watch the TCP comparison reconnect.
5. **Capability Centre.** See exactly what this deployment can run, and what the Full Lab would add.

## Architecture

```mermaid
flowchart LR
  B[Browser] -->|same-origin /api/*| W[Next.js 16 UI<br/>:3000]
  W -->|rewrite| A[protocolx-api<br/>Go · :8080]
  A --> D[(PostgreSQL<br/>or in-memory)]
  A --> S[scanner + inspectors<br/>SSRF guard · pinned IP]
  A --> T[in-process lab endpoints<br/>h1 · h2 · h3 · ECH · DNS]
  A --> WT[WebTransport<br/>:4433/udp]
  A -->|internal network only<br/>NDJSON stream| L[protocolx-lab<br/>Go worker]
  L --> N[ip netns · tc netem · tcpdump<br/>fixed argv, no shell]
  N --> P[px-cli ⇄ px-rtr ⇄ px-srv]
  S -->|single bounded probes| I[(Public HTTPS sites)]
```

- **One Go module** ([backend/](backend)) builds four binaries: `protocolx-api` (API, scanner, inspectors, DNS centre, assessment and scoring), `protocolx` (the CLI and the instrumented lab client), `protocolx-testserver` (deterministic h1/h2/h3 on one port, optional ECH, a QUIC migration endpoint and qlog) and `protocolx-lab` (the minimal-privilege Linux lab worker).
- **Real stacks.** Go `crypto/tls` for ECH and the hybrid ML-KEM groups, quic-go for QUIC, HTTP/3, qlog and path migration, webtransport-go, miekg/dns for UDP/TCP/DoT/DoH/DoQ, and gopacket for pcap parsing.
- **Core still measures.** Without the lab worker, benchmarks and captures run against an in-process test server on loopback and are labelled `network: "loopback"`. Impaired runs need the Full Lab.
- **Frontend.** Next.js 16 and React 19 with Tailwind CSS 4, Recharts, D3, React Flow, TanStack Table and Motion ([frontend/](frontend)).

Contracts live in [docs/API.md](docs/API.md) (HTTP API) and [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) (internal contracts and safety invariants). Scoring is specified in [docs/METHODOLOGY.md](docs/METHODOLOGY.md), and the lab topology and setup in [docs/LAB.md](docs/LAB.md).

## Safety by design

- **Public scanning is low impact and SSRF-guarded.** Targets must be `https://` on port 443 or 8443. Every resolved address must be public: loopback, private, link-local, CGNAT, multicast, reserved and cloud-metadata ranges are refused for IPv4, IPv6 and IPv4-mapped addresses. ProtocolX dials the IP it validated, which defeats DNS rebinding, and re-validates every redirect. Requests are rate-limited.
- **No load testing of other people's sites.** High-volume traffic only goes to ProtocolX's own lab endpoints.
- **No shell, ever.** Lab parameters are typed, range-checked and turned into fixed argv lists. Users can't supply commands.
- **Minimal privileges.** No container is privileged or uses host networking, and none can see the Docker socket. Only the lab worker gets `NET_ADMIN`, `NET_RAW` and `SYS_ADMIN`, and it sits on an internal-only network.
- **The lab CA is never trusted globally.** Clients trust it explicitly; it is never added to an OS trust store, and certificate verification is never disabled to make an experiment pass.

See [SECURITY.md](SECURITY.md) to report a vulnerability.

> [!WARNING]
> Only scan systems you are authorised to assess.

## What the results mean, and don't mean

- A missing HTTP/3, ECH or post-quantum key exchange is an informational finding, not a vulnerability.
- **ECH hides the intended hostname from on-path observers. It is not anonymity.** IP addresses, timing, sizes and (unless DNS is encrypted) DNS queries remain visible.
- **A negotiated hybrid group such as X25519MLKEM768 protects that key exchange against future quantum attacks.** It does not make a site "quantum-safe": certificates and signatures are still classical.
- Loopback benchmarks show protocol and implementation overhead, not network behaviour. Use the Full Lab profile for impaired conditions.
- Scores state their coverage and confidence. A score is only shown when at least half of its criteria could be assessed. See [docs/METHODOLOGY.md](docs/METHODOLOGY.md).

## Testing

| Check | Command |
|---|---|
| Go vet (host and Linux) | `make vet` |
| Go tests | `make test` |
| Frontend lint, typecheck, unit tests and production build | `make frontend-check` |
| Everything CI runs except container builds | `make check` |
| End to end (Playwright, against a running stack) | `cd frontend && npx playwright install chromium && npm run test:e2e` |
| Full Lab smoke test (Linux with Docker) | `deploy/lab/smoke.sh` |

CI also runs the race detector, govulncheck, `npm audit`, a secret scan, container builds with a check that no service is privileged, uses host networking or mounts the Docker socket, and the Full Lab smoke test on GitHub's Ubuntu runner.

## Project status

| Area | State |
|---|---|
| Go backend, h1/h2/h3 measurement, all eight handshake capture modes, ECH (acceptance and retry), encrypted DNS, QUIC migration, WebTransport, website scanner, frontend | Verified on a development machine. See [docs/PROJECT_STATE.md](docs/PROJECT_STATE.md) for the evidence behind each line. |
| Full Lab (netns, netem, tcpdump, congestion control) on a real kernel | Covered by unit tests with a fake executor; runs on a real kernel in the CI `lab` job. |
| Docker images and compose profiles | Validated and booted in the CI `containers` job. |
| Network-simulation and congestion samples | None shipped yet. They can only come from a real Linux lab run, so none were invented. |

**Known limitations:** lab presets are illustrative conditions, not measurements of real networks; CLI handshake captures are client-side only; an unverified external ECH criterion is capped at 60% in the privacy score; the migration lab uses veth paths, not real Wi-Fi or cellular links.

## Design

ProtocolX shares its colour system with [LatticeZero](https://github.com/het-P301204/LatticeZero), its post-quantum sibling: graphite-violet surfaces, one violet accent for primary actions and QUIC/HTTP/3, and signal colours that are always paired with a text label.

| Role | Dark | Light |
|---|---|---|
| Background · panel | `#09090F` · `#101018` | `#F6F6FA` · `#FFFFFF` |
| Accent (lattice violet) | `#A78BFA` | `#6D3BE8` |
| QUIC · HTTP/3 | `#8B5CF6` | `#6D3BE8` |
| TLS · info (qubit cyan) | `#22D3EE` | `#0B8FA8` |
| OK · ECH (mint) | `#3DDC97` | `#108A57` |
| Warning · DNS (amber) | `#F5B544` | `#A86400` |
| Error (rose) | `#F47174` | `#C4303A` |

The tokens live in [frontend/src/app/globals.css](frontend/src/app/globals.css).

## Repository layout

| Path | Contents |
|---|---|
| `backend/cmd/` | `protocolx-api`, `protocolx` (CLI), `protocolx-testserver`, `protocolx-lab` |
| `backend/internal/` | scanner, probes, benchmark, handshake capture, ECH, DNS, QUIC migration, WebTransport, packets, assessment and scoring, lab worker |
| `frontend/` | the web application |
| `samples/` | real prerecorded runs, labelled as such, used by the demo profile |
| `deploy/` | Dockerfiles, the lab smoke test and an optional AppArmor override |
| `docs/` | API, architecture, lab guide, scoring methodology, project state, screenshots and media |

## Contributing

Contributions are welcome. See [CONTRIBUTING.md](CONTRIBUTING.md): never fake a measurement, cite real sources, keep external traffic low impact, no shell execution, and don't over-claim. Report security issues privately as described in [SECURITY.md](SECURITY.md).

## License

[Apache License 2.0](LICENSE). See also [NOTICE](NOTICE).

## References

- IETF [RFC 8446](https://www.rfc-editor.org/rfc/rfc8446) (TLS 1.3), [RFC 9849](https://www.rfc-editor.org/rfc/rfc9849) (TLS Encrypted Client Hello), [draft-ietf-tls-ecdhe-mlkem](https://datatracker.ietf.org/doc/draft-ietf-tls-ecdhe-mlkem/) (hybrid ML-KEM key agreement)
- IETF [RFC 9000](https://www.rfc-editor.org/rfc/rfc9000) (QUIC), [RFC 9001](https://www.rfc-editor.org/rfc/rfc9001) (QUIC-TLS), [RFC 9002](https://www.rfc-editor.org/rfc/rfc9002) (loss detection and congestion control), [RFC 9369](https://www.rfc-editor.org/rfc/rfc9369) (QUIC v2), [draft-ietf-quic-qlog-main-schema](https://datatracker.ietf.org/doc/draft-ietf-quic-qlog-main-schema/) (qlog)
- IETF [RFC 9114](https://www.rfc-editor.org/rfc/rfc9114) (HTTP/3), [RFC 9204](https://www.rfc-editor.org/rfc/rfc9204) (QPACK), [RFC 9113](https://www.rfc-editor.org/rfc/rfc9113) (HTTP/2), [RFC 9112](https://www.rfc-editor.org/rfc/rfc9112) (HTTP/1.1), [RFC 9110](https://www.rfc-editor.org/rfc/rfc9110) (HTTP semantics)
- IETF [RFC 8484](https://www.rfc-editor.org/rfc/rfc8484) (DoH), [RFC 7858](https://www.rfc-editor.org/rfc/rfc7858) (DoT), [RFC 9250](https://www.rfc-editor.org/rfc/rfc9250) (DoQ), [RFC 9460](https://www.rfc-editor.org/rfc/rfc9460) (SVCB and HTTPS records), [RFC 4033](https://www.rfc-editor.org/rfc/rfc4033) (DNSSEC)
- NIST [FIPS 203](https://csrc.nist.gov/pubs/fips/203/final) (ML-KEM)
- [Go crypto/tls](https://pkg.go.dev/crypto/tls) · [quic-go](https://github.com/quic-go/quic-go) · [webtransport-go](https://github.com/quic-go/webtransport-go) · [miekg/dns](https://github.com/miekg/dns) · [gopacket](https://github.com/google/gopacket)

<div align="center"><sub>ProtocolX is an open-source student research project. It is not affiliated with any protocol vendor or standards body.</sub></div>
