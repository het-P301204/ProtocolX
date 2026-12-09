import type { Metadata } from "next";
import { PageHeader } from "@/components/px/page-header";
import { QUICInspector } from "@/features/inspect/quic";

export const metadata: Metadata = { title: "QUIC Inspector" };

export default function Page() {
  return (
    <>
      <PageHeader eyebrow="Protocol inspection" title="QUIC Inspector" description="Open a real QUIC connection and inspect its version, transport parameters, packets, streams and qlog events — with endpoint-only and network-observable data kept apart." />
      <QUICInspector />
    </>
  );
}
