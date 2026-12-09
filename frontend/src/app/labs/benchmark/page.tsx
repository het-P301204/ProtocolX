import type { Metadata } from "next";
import { PageHeader } from "@/components/px/page-header";
import { BenchmarkLab } from "@/features/labs/benchmark-lab";

export const metadata: Metadata = { title: "HTTP/3 Benchmark Lab" };

export default function Page() {
  return (
    <>
      <PageHeader
        eyebrow="Flagship 4 · HTTP/3 Benchmarking"
        title="HTTP/3 Benchmark Lab"
        description="Reproducible HTTP/1.1, HTTP/2 and HTTP/3 comparisons: identical payloads, controlled conditions, alternating execution order, and full statistics with sample counts. Results are reported as measured — including when HTTP/3 is slower."
      />
      <BenchmarkLab />
    </>
  );
}
