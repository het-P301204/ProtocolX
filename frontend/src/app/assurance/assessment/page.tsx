import type { Metadata } from "next";
import { PageHeader } from "@/components/px/page-header";
import { TransportAssessment } from "@/features/assurance/assessment";

export const metadata: Metadata = { title: "Transport Security Assessment" };

export default function Page() {
  return (
    <>
      <PageHeader eyebrow="Security and assurance" title="Transport Security Assessment" description="Evidence-driven findings and three transparent scores — Transport Security, Protocol Modernisation and Network Privacy — with coverage and confidence." />
      <TransportAssessment />
    </>
  );
}
