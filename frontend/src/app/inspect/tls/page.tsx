import type { Metadata } from "next";
import { PageHeader } from "@/components/px/page-header";
import { TLSInspector } from "@/features/inspect/tls";

export const metadata: Metadata = { title: "TLS Inspector" };

export default function Page() {
  return (
    <>
      <PageHeader eyebrow="Protocol inspection" title="TLS Inspector" description="Negotiated TLS version, cipher suite, key exchange group, certificate trust and hybrid post-quantum key establishment — reported only as actually observed." />
      <TLSInspector />
    </>
  );
}
