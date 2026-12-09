import type { Metadata } from "next";
import { PageHeader } from "@/components/px/page-header";
import { ConfigStudio } from "@/features/assurance/config-studio";

export const metadata: Metadata = { title: "Configuration Studio" };

export default function Page() {
  return (
    <>
      <PageHeader eyebrow="Security and assurance" title="Configuration Studio" description="Generate a starting Caddy or nginx configuration for TLS 1.3, HTTP/3, HSTS, hybrid key exchange and ECH." />
      <ConfigStudio />
    </>
  );
}
