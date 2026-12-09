import type { Metadata } from "next";
import { PageHeader, Section } from "@/components/px/page-header";
import { Card, CardBody } from "@/components/ui/card";
import { LogoMark } from "@/components/shell/logo";

export const metadata: Metadata = { title: "About ProtocolX" };

export default function Page() {
  return (
    <>
      <PageHeader eyebrow="Research and resources" title="About ProtocolX" description="Engineering the Next Internet." />
      <div className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_300px]">
        <div className="space-y-6 text-sm leading-relaxed text-fg-muted">
          <Section title="What it is">
            <p>
              ProtocolX is an open-source student research project: a laboratory for measuring, visualising and assessing modern web transport — HTTP/3,
              QUIC, TLS 1.3, Encrypted Client Hello, encrypted DNS and hybrid post-quantum key exchange. HTTPS is not being replaced; the protocols and
              transports underneath it are evolving, and ProtocolX lets you watch that happen with real traffic.
            </p>
          </Section>
          <Section title="Principles">
            <ul className="list-disc space-y-1 pl-5">
              <li>Measure, don&apos;t estimate. Missing capabilities are shown as missing, never simulated.</li>
              <li>Report results honestly — including when HTTP/3 is slower.</li>
              <li>Separate what a passive observer sees from what endpoints see.</li>
              <li>Label every illustration and every prerecorded capture.</li>
              <li>Low-impact scanning of public sites; high-volume testing only in the laboratory.</li>
            </ul>
          </Section>
          <Section title="Scope">
            <p>
              ProtocolX focuses on internet protocols, network performance, transport security and network privacy. It is independent of other projects:
              it does not duplicate a cryptography laboratory or a governance, risk and compliance platform, though assessments can be exported as
              RiskLattice-compatible JSON.
            </p>
          </Section>
          <Section title="Affiliation and licence">
            <p>
              ProtocolX is not affiliated with, endorsed by or sponsored by any protocol vendor, browser maker, CDN or standards organisation. Names of
              protocols and standards are used descriptively. Released under the Apache License 2.0.
            </p>
          </Section>
        </div>
        <Card>
          <CardBody className="flex flex-col items-center gap-3 py-8 text-center">
            <LogoMark className="size-16" />
            <p className="text-base font-semibold text-fg">
              Protocol<span className="text-accent">X</span>
            </p>
            <p className="text-xs text-fg-muted">Two packet paths crossing at a router — one classic, one dashed for the datagrams of the next internet.</p>
          </CardBody>
        </Card>
      </div>
    </>
  );
}
