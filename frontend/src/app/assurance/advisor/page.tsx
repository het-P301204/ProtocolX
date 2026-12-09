import type { Metadata } from "next";
import { PageHeader } from "@/components/px/page-header";
import { MigrationAdvisor } from "@/features/assurance/advisor";

export const metadata: Metadata = { title: "Migration Advisor" };

export default function Page() {
  return (
    <>
      <PageHeader eyebrow="Security and assurance" title="Migration Advisor" description="Phased, prioritised recommendations derived from an assessment — security fixes first, optional modernisation after." />
      <MigrationAdvisor />
    </>
  );
}
