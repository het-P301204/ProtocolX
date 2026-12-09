import { PageHeader } from "@/components/px/page-header";
import { Dashboard } from "@/features/overview/dashboard";

export default function Page() {
  return (
    <>
      <PageHeader
        eyebrow="Overview"
        title="Network engineering dashboard"
        description="Measured results from this deployment: protocol assessments, laboratory experiments, benchmarks and ECH sessions. Nothing here is simulated — when there is no data or no capability, ProtocolX says so."
      />
      <Dashboard />
    </>
  );
}
