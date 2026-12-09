import type { Metadata } from "next";
import { PageHeader } from "@/components/px/page-header";
import { ECHLab } from "@/features/labs/ech-lab";

export const metadata: Metadata = { title: "ECH Privacy Lab" };

export default function Page() {
  return (
    <>
      <PageHeader
        eyebrow="Flagship 3 · ECH Privacy Laboratory"
        title="ECH Privacy Lab"
        description="Compare conventional HTTPS, Encrypted Client Hello, encrypted DNS and both together using real ECH-capable endpoints in a controlled laboratory — and see exactly which metadata a network observer can still read."
      />
      <ECHLab />
    </>
  );
}
