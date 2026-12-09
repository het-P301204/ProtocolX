import type { Metadata } from "next";
import { PageHeader } from "@/components/px/page-header";
import { ObserverMode } from "@/features/advanced/observer";

export const metadata: Metadata = { title: "Network Observer Mode" };

export default function Page() {
  return (
    <>
      <PageHeader eyebrow="Advanced laboratories" title="Network Observer Mode" description="Toggle HTTPS, ECH, encrypted DNS and HTTP/3, and see what a local network, an access provider, a DNS resolver, a TLS terminator and the destination can each observe." />
      <ObserverMode />
    </>
  );
}
