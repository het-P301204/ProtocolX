import type { Metadata } from "next";
import { PageHeader } from "@/components/px/page-header";
import { AssessmentHistory } from "@/features/assurance/history";

export const metadata: Metadata = { title: "Assessment History" };

export default function Page() {
  return (
    <>
      <PageHeader eyebrow="Security and assurance" title="Assessment History" description="Every stored assessment with scores, HTTP/3 state and exports." />
      <AssessmentHistory />
    </>
  );
}
