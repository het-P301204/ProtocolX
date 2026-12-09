import type { Metadata } from "next";
import { PageHeader } from "@/components/px/page-header";
import { FallbackInspector } from "@/features/inspect/fallback";

export const metadata: Metadata = { title: "Protocol Fallback Inspector" };

export default function Page() {
  return (
    <>
      <PageHeader eyebrow="Protocol inspection" title="Protocol Fallback Inspector" description="Trace requested, offered, attempted and negotiated protocols step by step — and distinguish normal fallback from a security problem." />
      <FallbackInspector />
    </>
  );
}
