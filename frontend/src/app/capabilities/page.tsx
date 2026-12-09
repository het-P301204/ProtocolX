import type { Metadata } from "next";
import { PageHeader } from "@/components/px/page-header";
import { CapabilityCentre } from "@/features/overview/capabilities";

export const metadata: Metadata = { title: "Capability Centre" };

export default function Page() {
  return (
    <>
      <PageHeader eyebrow="Overview" title="Capability Centre" description="What this deployment can actually run — every capability is probed at runtime, with the reason it is or is not available." />
      <CapabilityCentre />
    </>
  );
}
