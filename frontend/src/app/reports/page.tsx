import type { Metadata } from "next";
import { PageHeader } from "@/components/px/page-header";
import { Reports } from "@/features/research/reports";

export const metadata: Metadata = { title: "Reports" };

export default function Page() {
  return (
    <>
      <PageHeader eyebrow="Research and resources" title="Reports" description="Download assessment, benchmark and laboratory reports as JSON, CSV, Markdown or RiskLattice-compatible JSON." />
      <Reports />
    </>
  );
}
