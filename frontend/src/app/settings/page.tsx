import type { Metadata } from "next";
import { PageHeader } from "@/components/px/page-header";
import { SettingsPage } from "@/features/research/settings";

export const metadata: Metadata = { title: "Settings" };

export default function Page() {
  return (
    <>
      <PageHeader eyebrow="Research and resources" title="Settings" description="Theme, default resolver and labelled sample data." />
      <SettingsPage />
    </>
  );
}
