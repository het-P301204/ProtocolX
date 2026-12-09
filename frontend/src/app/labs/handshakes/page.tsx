import type { Metadata } from "next";
import { PageHeader } from "@/components/px/page-header";
import { HandshakeLab } from "@/features/labs/handshake-lab";

export const metadata: Metadata = { title: "Live Handshake Visualizer" };

export default function Page() {
  return (
    <>
      <PageHeader
        eyebrow="Flagship 2 · Live Handshake Visualizer"
        title="Live Handshake Visualizer"
        description="Turn recorded TCP, TLS and QUIC events — from qlog, packet captures and endpoint telemetry — into replayable sequence diagrams, packet flows, timelines and state views. Compare fresh, resumed, classical and hybrid post-quantum handshakes side by side."
      />
      <HandshakeLab />
    </>
  );
}
