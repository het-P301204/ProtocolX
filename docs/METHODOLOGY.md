# Assessment and scoring methodology

Methodology version: `protocolx-scoring/1.0` (stored in every score as `methodologyVersion`). Code: [`backend/internal/assess`](../backend/internal/assess).

## Principles

1. **Evidence first.** Every finding names the evidence it was derived from and a confidence level. Nothing is inferred from a site's reputation, provider or headers alone.
2. **Unknown is not zero.** A criterion that can't be assessed is marked *not assessed* and removed from the denominator. It never counts as a failure.
3. **Coverage is visible.** Each score reports `coverage`, the fraction of criterion weight that was assessed. No value is shown when coverage is below 50%.
4. **Modern ≠ secure.** Missing HTTP/3, ECH or hybrid post-quantum key exchange produces *informational* findings and lowers only the Modernisation or Privacy score, never Transport Security.
5. **External scans are low impact.** One connection per check, bounded response sizes and rate limits, with no load generation.

## Score calculation

For each criterion *i* with weight *wᵢ* (points out of 100) and assessed fraction *fᵢ ∈ [0, 1]*:

```
coverage = Σ wᵢ (assessed) / 100
value    = Σ wᵢ·fᵢ (assessed) / Σ wᵢ (assessed) × 100        — only if coverage ≥ 0.5
confidence: high if coverage ≥ 0.9, medium if ≥ 0.6, otherwise low
```

### A. Transport security

| Criterion | Weight | How *f* is determined |
|---|---|---|
| TLS configuration | 30 | Share of tested versions configured as recommended: TLS 1.3 and 1.2 accepted (TLS 1.3-only also counts), TLS 1.0 and 1.1 refused. A legacy version counts as "supported" only when the server actually negotiated that exact version. |
| Certificate validation | 25 | 1 if the chain verifies against the system roots for the hostname; 0.7 if it expires within 14 days; otherwise 0. |
| Secure cryptographic configuration | 20 | Starts at 1; −0.5 each for a non-AEAD or static-RSA suite, an RSA key under 2048 bits, or a SHA-1 signature. |
| HTTPS enforcement indicators | 15 | HSTS max-age ≥ 180 days → 1; HSTS present with a shorter max-age → 0.6; absent → 0. |
| Supporting security controls | 10 | Share of `X-Content-Type-Options: nosniff`, frame protection (XFO or CSP) and `Referrer-Policy`. |

### B. Modernisation

| Criterion | Weight | *f* |
|---|---|---|
| Modern HTTP protocol support | 30 | HTTP/2 negotiated → 1; only HTTP/1.1 → 0.3 |
| Modern TLS capability | 25 | TLS 1.3 → 1; TLS 1.2 → 0.5 |
| QUIC and HTTP/3 interoperability | 25 | negotiated → 1; advertised but failing → 0.2; not advertised → 0 |
| Hybrid PQ-TLS capability | 20 | hybrid group negotiated → 1; classical → 0; untestable → not assessed |

### C. Privacy

| Criterion | Weight | *f* |
|---|---|---|
| ECH capability and verified negotiation | 35 | A valid ECH config in the HTTPS record → **0.6 at most**. An external scan can't verify acceptance; the remaining 40% needs laboratory verification. Malformed config → 0.2; none → 0. |
| Observed DNS transport protection | 25 | **Always not assessed.** It depends on the visitor's resolver, not on the website. |
| TLS privacy configuration | 20 | TLS 1.3, which encrypts the certificate and most handshake messages → 1; otherwise 0. |
| Other metadata protection indicators | 20 | +0.5 for HSTS `includeSubDomains`, +0.5 for a published HTTPS resource record. |

## Findings

Each finding has an ID, severity, category, evidence, confidence, security impact, business implications, remediation, verification steps, references and mapped controls. Severities:

* **high:** handshake failure, expired or invalid certificate, an RSA key under 2048 bits, or a SHA-1 signature.
* **medium:** legacy TLS accepted, TLS 1.3 missing, a weak cipher suite, HSTS missing, or certificate expiring within 14 days.
* **low:** certificate expiring within 30 days (14 or more days left), a short HSTS max-age, nosniff missing, or HTTP/3 advertised but unreachable.
* **informational:** no CSP on the probed URL, OCSP not stapled, HTTP/2, HTTP/3 or hybrid PQ not negotiated, or no ECH published.

## Control mappings

Findings map to controls in ISO/IEC 27001:2022 Annex A (A.8.9, A.8.20, A.8.21, A.8.24, A.8.26), NIST CSF 2.0, NIST SP 800-52 Rev. 2, PCI DSS v4.0 requirement 4.2.1 and CIS Controls v8 (3.10, 4.1). For each control the status is:

* `gap`, if a medium-or-higher finding maps to it;
* `partial`, if the worst mapped finding is low;
* `supported`, if only informational findings, or none, map to it among the checks that ran;
* `not_assessed`, if no check relevant to it ran.

**These mappings show where a technical observation is relevant to a control. They are not a compliance determination.** An auditor must assess the control in context.

## Benchmarks

* Timings use Go's monotonic clock: connect (TCP connect, or the full QUIC handshake for h3), TLS handshake (null for h3), TTFB (request start to response headers) and total.
* Warm-up iterations are discarded. Protocol order is alternated, randomised or sequential, as configured, and recorded.
* Percentiles are only reported when the sample count supports them: p90 needs n ≥ 10, p95 needs n ≥ 20, p99 needs n ≥ 100. σ is the sample standard deviation.
* A sample whose negotiated protocol differs from the requested one counts as a failure with the reason recorded. HTTP/3 falling back to HTTP/2 is never relabelled.
* Loopback runs measure implementation overhead. Lab runs report the configured impairment, the qdisc the kernel actually applied, and whether the two match.
