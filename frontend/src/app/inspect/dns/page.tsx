import type { Metadata } from "next";
import { PageHeader } from "@/components/px/page-header";
import { DNSCentre } from "@/features/inspect/dns";

export const metadata: Metadata = { title: "DNS Security Centre" };

export default function Page() {
  return (
    <>
      <PageHeader eyebrow="Protocol inspection" title="DNS Security Centre" description="Query conventional DNS, DoT, DoH and DoQ, inspect HTTPS/SVCB records and ECH configurations, and see DNSSEC validation states." />
      <DNSCentre />
    </>
  );
}
