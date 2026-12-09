import type { Metadata } from "next";
import { PageHeader } from "@/components/px/page-header";
import { ComparisonStudio } from "@/features/advanced/compare";

export const metadata: Metadata = { title: "Protocol Comparison Studio" };

export default function Page() {
  return (
    <>
      <PageHeader eyebrow="Advanced laboratories" title="Protocol Comparison Studio" description="Compare stored benchmark runs and handshake sessions side by side, with warnings when more than one variable differs." />
      <ComparisonStudio />
    </>
  );
}
