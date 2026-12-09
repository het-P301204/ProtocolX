import type { Metadata } from "next";
import { PageHeader, Section } from "@/components/px/page-header";
import { Code, Callout } from "@/components/ui/misc";

export const metadata: Metadata = { title: "CI/CD Integration" };

const workflow = `name: transport-check
on:
  pull_request:
  schedule:
    - cron: "0 6 * * 1"   # weekly

jobs:
  protocolx:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
        with:
          repository: <your-account>/ProtocolX
          path: protocolx
      - uses: actions/setup-go@v5
        with:
          go-version-file: protocolx/backend/go.mod
      - name: Build CLI
        run: cd protocolx/backend && go build -o "$RUNNER_TEMP/protocolx" ./cmd/protocolx
      - name: Assess staging
        run: "$RUNNER_TEMP/protocolx" scan https://staging.example.com > transport.json
      - uses: actions/upload-artifact@v4
        with:
          name: protocolx-transport-report
          path: transport.json`;

export default function Page() {
  return (
    <>
      <PageHeader
        eyebrow="Research and resources"
        title="CI/CD Integration"
        description="Run the ProtocolX scanner in a pipeline to catch transport regressions — an expiring certificate, a disabled TLS 1.3, HTTP/3 silently failing — before users do."
      />
      <Section title="GitHub Actions example">
        <Code>{workflow}</Code>
        <p className="mt-2 text-xs text-fg-muted">
          <span className="font-mono">protocolx scan</span> prints the full assessment as JSON (add <span className="font-mono">--jsonl</span> for a single{" "}
          <span className="font-mono">{`{"type":"assessment"}`}</span> line). Pin action versions to commit SHAs in production pipelines.
        </p>
      </Section>
      <Section title="Gating on results">
        <Code>{`# fail the job on any high or critical finding
jq -e '[.findings[] | select(.severity=="high" or .severity=="critical")] | length == 0' transport.json`}</Code>
        <p className="mt-2 text-sm text-fg-muted">
          Gate on security findings, not on optional modernisation: a missing HTTP/3 or ECH deployment is not a vulnerability. Assessment JSON follows the{" "}
          <span className="font-mono text-xs">Assessment</span> schema in the API contract, including <span className="font-mono text-xs">findings[].severity</span> and{" "}
          <span className="font-mono text-xs">scores</span>.
        </p>
      </Section>
      <Callout tone="warn" title="Scan only what you are allowed to">
        Point CI scans at your own domains. The scanner is low-impact, but repeated automated scanning of third-party sites may still be unwelcome.
      </Callout>
    </>
  );
}
