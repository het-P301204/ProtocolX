import type { Metadata } from "next";
import { PageHeader } from "@/components/px/page-header";
import { Scanner } from "@/features/inspect/scanner";

export const metadata: Metadata = { title: "Website Protocol Scanner" };

export default function Page() {
  return (
    <>
      <PageHeader eyebrow="Protocol inspection" title="Website Protocol Scanner" description="A safe, low-impact transport assessment: DNS, TLS, certificates, HTTP/1.1, HTTP/2, a genuine HTTP/3 attempt, security headers, ECH discovery and hybrid PQ key exchange." />
      <Scanner />
    </>
  );
}
