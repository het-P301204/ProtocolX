import type { Metadata } from "next";
import { PageHeader } from "@/components/px/page-header";
import { CertificateExplorer } from "@/features/inspect/certificates";

export const metadata: Metadata = { title: "Certificate Explorer" };

export default function Page() {
  return (
    <>
      <PageHeader eyebrow="Protocol inspection" title="Certificate Explorer" description="Expand and compare certificate chains, inspect extensions, and see validity windows on an expiry timeline." />
      <CertificateExplorer />
    </>
  );
}
