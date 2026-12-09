import type { Metadata } from "next";
import { PageHeader } from "@/components/px/page-header";
import { PacketExplorer } from "@/features/advanced/packets";

export const metadata: Metadata = { title: "Packet Explorer" };

export default function Page() {
  return (
    <>
      <PageHeader eyebrow="Advanced laboratories" title="Packet Explorer" description="Inspect pcap, pcapng and qlog files: filter, group connections, read QUIC long-header fields, view hex and replay a connection." />
      <PacketExplorer />
    </>
  );
}
