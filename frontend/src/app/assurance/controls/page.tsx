import type { Metadata } from "next";
import { PageHeader } from "@/components/px/page-header";
import { ControlMapping } from "@/features/assurance/controls";

export const metadata: Metadata = { title: "Technical Control Mapping" };

export default function Page() {
  return (
    <>
      <PageHeader eyebrow="Security and assurance" title="Technical Control Mapping" description="Map verified technical observations to potentially relevant control areas, without claiming compliance." />
      <ControlMapping />
    </>
  );
}
