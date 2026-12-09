"use client";

import * as React from "react";
import { Search, Loader2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/form";

/** Client-side pre-validation only; the API enforces the real SSRF guard. */
export function validateTarget(raw: string): string | null {
  const v = raw.trim();
  if (!v) return "Enter a domain name or https:// URL.";
  if (/^lab:(h1|h2|h3|ech)$/.test(v)) return null;
  if (/^[a-z]+:\/\//i.test(v) && !/^https:\/\//i.test(v)) return "Only https:// URLs are accepted.";
  try {
    const u = new URL(/^https:\/\//i.test(v) ? v : `https://${v}`);
    if (!u.hostname.includes(".")) return "Enter a fully-qualified domain name.";
    if (u.username || u.password) return "URLs with credentials are not accepted.";
  } catch {
    return "That does not look like a valid domain or URL.";
  }
  return null;
}

export function TargetForm({
  onSubmit,
  loading,
  placeholder = "example.com or https://example.com",
  submitLabel = "Run",
  initial = "",
  extra,
  allowLab = false,
}: {
  onSubmit: (target: string) => void;
  loading?: boolean;
  placeholder?: string;
  submitLabel?: string;
  initial?: string;
  extra?: React.ReactNode;
  allowLab?: boolean;
}) {
  const [value, setValue] = React.useState(initial);
  const [err, setErr] = React.useState<string | null>(null);
  const id = React.useId();
  return (
    <form
      className="flex flex-col gap-2"
      onSubmit={(e) => {
        e.preventDefault();
        const v = value.trim();
        const problem = validateTarget(v);
        if (problem) return setErr(problem);
        setErr(null);
        onSubmit(v);
      }}
    >
      <div className="flex flex-col gap-2 sm:flex-row">
        <label htmlFor={id} className="sr-only">
          Target
        </label>
        <Input
          id={id}
          value={value}
          onChange={(e) => setValue(e.target.value)}
          placeholder={placeholder}
          autoComplete="off"
          spellCheck={false}
          className="font-mono sm:flex-1"
          aria-invalid={err ? true : undefined}
          aria-describedby={err ? `${id}-err` : undefined}
        />
        {extra}
        <Button type="submit" variant="primary" disabled={loading}>
          {loading ? <Loader2 className="animate-spin" aria-hidden /> : <Search aria-hidden />}
          {submitLabel}
        </Button>
      </div>
      {err && (
        <p id={`${id}-err`} className="text-xs text-bad">
          {err}
        </p>
      )}
      {allowLab && (
        <p className="text-[11px] text-fg-faint">
          Lab endpoints: <code className="font-mono">lab:h1</code>, <code className="font-mono">lab:h2</code>,{" "}
          <code className="font-mono">lab:h3</code>, <code className="font-mono">lab:ech</code>
        </p>
      )}
    </form>
  );
}
