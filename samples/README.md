# Prerecorded samples

These are **real results recorded from ProtocolX runs** (Core profile, loopback lab endpoints, December 2026) — not generated or simulated data. The Restricted Demo profile, and the "demo data" setting in other profiles, load them. When loaded, each document is marked `demo: true` and `prerecorded: true`, and the UI labels it *Prerecorded*.

| Folder | Contents |
|---|---|
| `sessions/` | handshake captures: TCP+TLS 1.2, TCP+TLS 1.3, HTTP/3, hybrid PQ, classical, HTTP/3 resumed |
| `ech/` | the four ECH lab modes |
| `bench/` | an h1/h2/h3 loopback benchmark (30 iterations each) |
| `migration/` | a QUIC connection migration on loopback, with the TCP comparison |
| `assessments/` | a low-impact public website assessment |

There are no `netsim/` or `congestion/` samples yet, because they can only be recorded on a Linux host running the Full Lab. Machine-specific values (the hostname) were redacted.
