"use client";

import * as React from "react";
import Link from "next/link";
import { api } from "@/lib/api";
import { useApi, useStoredString, writeStorage } from "@/lib/hooks";
import { fmtDate } from "@/lib/format";
import { Field, Select } from "@/components/ui/form";
import { ErrorState, EmptyState } from "@/components/px/states";

const KEY = "px-selected-assessment";

/** Choose a stored assessment; remembers the last choice per browser. */
export function useAssessmentChoice() {
  const list = useApi(() => api.assessments(), []);
  const saved = useStoredString(KEY);
  // Fall back to the newest assessment when nothing (or a deleted one) is remembered.
  const id = saved && list.data?.some((a) => a.id === saved) ? saved : (list.data?.[0]?.id ?? "");
  const setId = (v: string) => writeStorage(KEY, v);
  return { list, id, setId };
}

export function AssessmentPicker({ choice }: { choice: ReturnType<typeof useAssessmentChoice> }) {
  const { list, id, setId } = choice;
  if (list.error) return <ErrorState error={list.error} onRetry={list.reload} />;
  if (list.loading && !list.data) return <p className="text-sm text-fg-muted">Loading assessments…</p>;
  if (!list.data || list.data.length === 0)
    return (
      <EmptyState title="No stored assessments" action={<Link href="/inspect/scanner" className="text-xs text-accent hover:underline">Run the Website Protocol Scanner</Link>}>
        Control mapping, scoring and migration advice are all derived from real assessment evidence.
      </EmptyState>
    );
  return (
    <Field label="Assessment" htmlFor="as-pick" className="max-w-xl">
      <Select id="as-pick" value={id} onChange={(e) => setId(e.target.value)}>
        {list.data.map((a) => (
          <option key={a.id} value={a.id}>
            {a.host ?? a.target} — {fmtDate(a.startedAt)}
          </option>
        ))}
      </Select>
    </Field>
  );
}
