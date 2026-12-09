import type { Metadata } from "next";
import { PageHeader } from "@/components/px/page-header";
import { WebTransportLab } from "@/features/advanced/webtransport";

export const metadata: Metadata = { title: "WebTransport Lab" };

export default function Page() {
  return (
    <>
      <PageHeader eyebrow="Advanced laboratories" title="WebTransport Lab" description="Open WebTransport streams and send datagrams from your browser to the laboratory server over HTTP/3." />
      <WebTransportLab />
    </>
  );
}
