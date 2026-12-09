import type { Metadata } from "next";
import { PageHeader } from "@/components/px/page-header";
import { CongestionLab } from "@/features/advanced/congestion";

export const metadata: Metadata = { title: "Congestion Control Lab" };

export default function Page() {
  return (
    <>
      <PageHeader eyebrow="Advanced laboratories" title="Congestion Control Lab" description="Compare TCP and QUIC congestion controllers under controlled impairment, with throughput, RTT and congestion-window telemetry." />
      <CongestionLab />
    </>
  );
}
