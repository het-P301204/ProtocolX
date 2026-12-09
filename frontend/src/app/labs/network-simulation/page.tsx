import type { Metadata } from "next";
import { PageHeader } from "@/components/px/page-header";
import { NetSimLab } from "@/features/labs/netsim-lab";

export const metadata: Metadata = { title: "Network Simulation Lab" };

export default function Page() {
  return (
    <>
      <PageHeader
        eyebrow="Flagship 1 · Real Network Simulation Engine"
        title="Network Simulation Lab"
        description="Apply real latency, jitter, loss, duplication, reordering and bandwidth limits with Linux tc netem inside isolated network namespaces, then measure actual HTTP/1.1, HTTP/2 and HTTP/3 requests through that path. Configured impairments and observed results are always reported separately."
      />
      <NetSimLab />
    </>
  );
}
