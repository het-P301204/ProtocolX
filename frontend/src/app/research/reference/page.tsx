import type { Metadata } from "next";
import { PageHeader } from "@/components/px/page-header";
import { ReferenceLibrary } from "@/features/research/reference";

export const metadata: Metadata = { title: "Protocol Reference Library" };

export default function Page() {
  return (
    <>
      <PageHeader eyebrow="Research and resources" title="Protocol Reference Library" description="The standards ProtocolX is built around, with final standards and drafts clearly separated." />
      <ReferenceLibrary />
    </>
  );
}
