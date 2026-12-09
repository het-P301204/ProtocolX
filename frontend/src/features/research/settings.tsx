"use client";

import * as React from "react";
import { Save, Loader2, Check } from "lucide-react";
import { api } from "@/lib/api";
import { useApi, useAction } from "@/lib/hooks";
import type { Settings as SettingsT } from "@/lib/types";
import { Card, CardBody, CardHeader } from "@/components/ui/card";
import { Button } from "@/components/ui/button";
import { Field, Select } from "@/components/ui/form";
import { Switch } from "@/components/ui/switch";
import { Tabs } from "@/components/ui/tabs";
import { ErrorState } from "@/components/px/states";
import { applyTheme, useTheme } from "@/components/shell/theme";

export function SettingsPage() {
  const settings = useApi(() => api.settings(), []);
  const resolvers = useApi(() => api.resolvers(), []);
  const [edited, setDraft] = React.useState<SettingsT | null>(null);
  // Unsaved edits win; otherwise show what the API returned.
  const draft = edited ?? settings.data;
  const theme = useTheme();
  const save = useAction((s: SettingsT) => api.saveSettings(s));
  const [saved, setSaved] = React.useState(false);


  return (
    <div className="grid gap-4 lg:grid-cols-2">
      <Card>
        <CardHeader title="Appearance" description="Stored in this browser." />
        <CardBody>
          <Tabs
            value={theme}
            onChange={(t) => {
              applyTheme(t);
              if (draft) setDraft({ ...draft, theme: t });
            }}
            items={[
              { value: "dark", label: "Dark" },
              { value: "light", label: "Light" },
            ]}
          />
        </CardBody>
      </Card>
      <Card>
        <CardHeader title="Deployment settings" description="Stored by the API." />
        <CardBody className="space-y-4">
          {settings.error ? (
            <ErrorState error={settings.error} onRetry={settings.reload} compact />
          ) : !draft ? (
            <p className="text-sm text-fg-muted">Loading…</p>
          ) : (
            <>
              <Switch
                checked={draft.demoData}
                onChange={(v) => setDraft({ ...draft, demoData: v })}
                label="Include labelled sample data"
                description="Sample data is always badged as such and can be removed at any time. Off by default."
              />
              <Field label="Default DNS resolver" htmlFor="set-res">
                <Select id="set-res" value={draft.defaultResolver} onChange={(e) => setDraft({ ...draft, defaultResolver: e.target.value })}>
                  {resolvers.data?.map((r) => (
                    <option key={r.id} value={r.id}>
                      {r.name}
                    </option>
                  )) ?? <option value={draft.defaultResolver}>{draft.defaultResolver}</option>}
                </Select>
              </Field>
              <Button
                variant="primary"
                disabled={save.loading}
                onClick={async () => {
                  const r = await save.run(draft);
                  if (r) {
                    setSaved(true);
                    setTimeout(() => setSaved(false), 1500);
                  }
                }}
              >
                {save.loading ? <Loader2 className="animate-spin" /> : saved ? <Check /> : <Save />} {saved ? "Saved" : "Save"}
              </Button>
              {save.error && <ErrorState error={save.error} compact />}
            </>
          )}
        </CardBody>
      </Card>
    </div>
  );
}
