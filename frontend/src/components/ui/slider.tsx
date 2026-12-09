"use client";

import * as React from "react";
import { cn } from "@/lib/cn";

export function Slider({
  id,
  label,
  value,
  min,
  max,
  step = 1,
  unit,
  onChange,
  hint,
  disabled,
  format,
}: {
  id: string;
  label: string;
  value: number;
  min: number;
  max: number;
  step?: number;
  unit?: string;
  onChange: (v: number) => void;
  hint?: string;
  disabled?: boolean;
  format?: (v: number) => string;
}) {
  const pct = ((value - min) / (max - min)) * 100;
  return (
    <div className={cn(disabled && "opacity-50")}>
      <div className="mb-1 flex items-baseline justify-between gap-2">
        <label htmlFor={id} className="text-xs font-medium text-fg-muted">
          {label}
        </label>
        <span className="font-mono text-xs text-fg tabular">
          {format ? format(value) : value}
          {unit && !format ? <span className="text-fg-faint"> {unit}</span> : null}
        </span>
      </div>
      <input
        id={id}
        type="range"
        min={min}
        max={max}
        step={step}
        value={value}
        disabled={disabled}
        onChange={(e) => onChange(Number(e.target.value))}
        className="h-1.5 w-full cursor-pointer appearance-none rounded-full bg-line"
        style={{ background: `linear-gradient(to right, var(--accent) ${pct}%, var(--line) ${pct}%)` }}
      />
      {hint && <p className="mt-1 text-[11px] text-fg-faint">{hint}</p>}
    </div>
  );
}
