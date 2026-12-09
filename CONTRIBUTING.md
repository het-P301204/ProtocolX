# Contributing to ProtocolX

Thanks for helping. A few rules keep ProtocolX trustworthy:

1. **Never fake a measurement.** If a value can't be observed, return `null` with a reason. Diagrams that are not driven by recorded events must be labelled *Illustrated*; replayed data must be labelled *Prerecorded*.
2. **Cite real sources.** Reference RFCs and drafts by numbers you have checked on rfc-editor.org or datatracker.ietf.org.
3. **Keep external traffic low impact.** Anything that sends more than a handful of requests must target ProtocolX's own lab endpoints.
4. **No shell execution.** Lab commands are typed argv lists built from validated parameters.
5. **Don't over-claim.** ECH is not anonymity; a hybrid key exchange does not make a site quantum-safe; a missing HTTP/3 is not a vulnerability.

## Development

```bash
make check
```

That runs `go vet` (host and Linux), the Go tests, and the frontend lint, typecheck, unit tests and production build. CI also runs the race detector, govulncheck, `npm audit`, a secret scan, container builds and a Full Lab smoke test on a real Linux kernel.

* API changes start in [docs/API.md](docs/API.md), the contract between the backend and the UI.
* Architecture and safety decisions live in [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md).
* Scoring changes must update [docs/METHODOLOGY.md](docs/METHODOLOGY.md) and bump `MethodologyVersion`.
* Lab changes should keep `deploy/lab/smoke.sh` passing.

By contributing you agree that your contributions are licensed under the Apache License 2.0.
