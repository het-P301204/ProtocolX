# Security policy

ProtocolX makes network connections on its users' behalf, so its safety controls matter as much as its features.

## Reporting a vulnerability

Please report suspected vulnerabilities privately through GitHub's **"Report a vulnerability"** button (Security → Advisories) on this repository rather than in a public issue. Include the affected component, steps to reproduce and the impact you expect. We aim to acknowledge reports within five working days.

These issues are especially in scope:

* Bypassing the SSRF guard (`backend/internal/netsafe`): reaching loopback, private, link-local, metadata or other non-public addresses through scans, redirects, DNS rebinding, IPv6 or IPv4-mapped forms.
* Using ProtocolX to generate high-volume traffic against third-party hosts.
* Command or argument injection into the lab worker (`backend/internal/lab`).
* Escaping the lab worker's container or namespaces, or reaching the worker from outside the internal network.
* Parser crashes or resource exhaustion from uploaded pcap, pcapng or qlog files.
* Cross-site scripting or request forgery in the web UI.

## Design invariants

* External targets get single, bounded, low-impact probes, and every resolved address is validated before dialling.
* Lab parameters are typed and range-checked, then executed as fixed argv lists. There is no shell.
* No container runs privileged, uses host networking or mounts the Docker socket. Only the lab worker has extra capabilities (`NET_ADMIN`, `NET_RAW`, `SYS_ADMIN`).
* The lab CA is generated at runtime, stored in a volume and trusted only explicitly by ProtocolX clients. It is never added to an OS trust store, and certificate verification is never disabled in measurement paths.
* All compose ports bind to `127.0.0.1`. Exposing ProtocolX to a network is the operator's decision and needs additional controls such as authentication, TLS termination and stricter rate limits.
