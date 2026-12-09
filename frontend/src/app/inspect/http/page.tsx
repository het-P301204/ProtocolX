import type { Metadata } from "next";
import { PageHeader } from "@/components/px/page-header";
import { HTTPInspector } from "@/features/inspect/http";

export const metadata: Metadata = { title: "HTTP Inspector" };

export default function Page() {
  return (
    <>
      <PageHeader eyebrow="Protocol inspection" title="HTTP Inspector" description="See the negotiated HTTP version, response headers, timing, redirects and connection reuse for a single bounded request." />
      <HTTPInspector />
    </>
  );
}
