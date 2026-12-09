# Project state

Last updated: 2026-12-09. Version 1.0.0.

## Verified on a development machine (macOS, arm64)

| Area | Evidence |
|---|---|
| Go backend | `go vet` on the host and with `GOOS=linux`; every test package passes, including 3 consecutive runs under the race detector. The Linux cross-build succeeds. |
| HTTP/1.1, HTTP/2, HTTP/3 measurement | Real loopback benchmarks through the API, the CLI and the UI (SSE streaming, statistics, CSV/JSON export). |
| Handshake capture | All eight modes, including X25519MLKEM768 hybrid and h3 resumption; replay works in the UI. |
| ECH | Real ECH acceptance (outer `public.protocolx.test`, inner `secret.protocolx.test`), the rejection/retry path, and all four lab modes in the UI. |
| Encrypted DNS | The lab resolver over UDP, DoT and DoH; public resolver queries, including DoQ. |
| QUIC connection migration | Real path migration with PATH_CHALLENGE/PATH_RESPONSE, observed by the server (API and CLI). |
| WebTransport | A browser session to the API's endpoint using `serverCertificateHashes`; Go echo tests. |
| Website scanner | A live, low-impact scan of a public site; SSRF rejection tests. |
| Frontend | Lint (0 errors), typecheck, 53 unit tests, production build, and all routes returning 200. |
| Samples | Recorded from real runs of the Core profile ([samples/](../samples)). |

## Not yet verified

| Area | Why | How it will be verified |
|---|---|---|
| Full Lab (netns, netem, tcpdump, congestion control) on a real kernel | Needs Linux; the development machine is macOS. Unit tests cover argv generation, netem parsing and verification, and the runner using a fake executor. | The CI job `lab` runs `deploy/lab/smoke.sh` on GitHub's Ubuntu runner. Locally: `deploy/lab/smoke.sh` on any Linux host with Docker. |
| Docker images and compose profiles | Docker isn't installed on the development machine. The compose file parses, and its merge keys resolve to the intended capabilities. | The CI job `containers` validates each profile, asserts there are no privileged, host-network or Docker-socket containers, builds both images and boots the Core profile. |
| Playwright end-to-end tests | The Playwright browser isn't installed locally. | `cd frontend && npx playwright install chromium && npm run test:e2e` |
| Network-simulation and congestion samples | They can only come from a real Linux lab run, so none are shipped rather than inventing data. | Record them from a Full Lab run and add them under `samples/netsim/` and `samples/congestion/`. |

## Known limitations

* Lab presets are illustrative laboratory conditions, not measurements of real networks or carriers.
* CLI handshake captures are client-side only. In the API (Core profile) both endpoints are instrumented.
* External ECH acceptance can't be verified by a scan, so the privacy score caps an unverified ECH criterion at 60%.
* The migration lab uses veth paths, not real Wi-Fi or cellular links.
* On hosts whose AppArmor profile blocks `ip netns add`, the Full Lab needs `deploy/compose.lab-apparmor.yml` (see [LAB.md](LAB.md)).
