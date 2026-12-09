import type { Metadata } from "next";
import { PageHeader } from "@/components/px/page-header";
import { Observatory } from "@/features/research/observatory";

export const metadata: Metadata = { title: "Internet Observatory" };

export default function Page() {
  return (
    <>
      <PageHeader eyebrow="Research and resources" title="Internet Observatory" description="Aggregated protocol adoption across the endpoints this deployment has assessed." />
      <Observatory />
    </>
  );
}
