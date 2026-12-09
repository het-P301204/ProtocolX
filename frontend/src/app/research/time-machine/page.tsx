import type { Metadata } from "next";
import { PageHeader } from "@/components/px/page-header";
import { TimeMachine } from "@/features/research/time-machine";

export const metadata: Metadata = { title: "Internet Time Machine" };

export default function Page() {
  return (
    <>
      <PageHeader eyebrow="Research and resources" title="Internet Time Machine" description="How web transport evolved — from HTTP/1.0 and SSL to QUIC, HTTP/3, encrypted DNS, ECH and hybrid post-quantum key exchange." />
      <TimeMachine />
    </>
  );
}
