import type { Metadata } from "next";
import { PageHeader } from "@/components/px/page-header";
import { MigrationLab } from "@/features/advanced/migration";

export const metadata: Metadata = { title: "Connection Migration Lab" };

export default function Page() {
  return (
    <>
      <PageHeader eyebrow="Advanced laboratories" title="Connection Migration Lab" description="Move a live QUIC connection from a Wi-Fi-like path to a cellular-like path and measure whether the same connection survives." />
      <MigrationLab />
    </>
  );
}
