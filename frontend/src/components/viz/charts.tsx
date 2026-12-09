"use client";

import * as React from "react";
import {
  ResponsiveContainer,
  LineChart,
  Line,
  BarChart,
  Bar,
  XAxis,
  YAxis,
  CartesianGrid,
  Tooltip,
  Legend,
  Cell,
} from "recharts";
import { CHART } from "@/lib/protocols";

export const axisProps = {
  stroke: CHART.axis,
  tick: { fill: "var(--fg-faint)", fontSize: 11 },
  tickLine: false,
  axisLine: { stroke: "var(--line)" },
} as const;

export const tooltipProps = {
  contentStyle: {
    background: CHART.tooltipBg,
    border: `1px solid ${CHART.tooltipBorder}`,
    borderRadius: 6,
    fontSize: 12,
    color: "var(--fg)",
  },
  labelStyle: { color: "var(--fg-muted)" },
  itemStyle: { color: "var(--fg)" },
  cursor: { fill: "var(--accent-soft)", stroke: "var(--line-strong)" },
} as const;

export function ChartBox({ height = 240, children, label }: { height?: number; children: React.ReactElement; label: string }) {
  return (
    <div style={{ height }} role="img" aria-label={label} className="w-full min-w-0">
      <ResponsiveContainer width="100%" height="100%">
        {children}
      </ResponsiveContainer>
    </div>
  );
}

export interface SeriesDef {
  key: string;
  label: string;
  color: string;
}

export function SimpleLine({
  data,
  x,
  series,
  height,
  label,
  yUnit,
  xFormatter,
}: {
  data: Record<string, unknown>[];
  x: string;
  series: SeriesDef[];
  height?: number;
  label: string;
  yUnit?: string;
  xFormatter?: (v: number | string) => string;
}) {
  return (
    <ChartBox height={height} label={label}>
      <LineChart data={data} margin={{ top: 8, right: 12, left: 0, bottom: 0 }}>
        <CartesianGrid stroke={CHART.grid} vertical={false} />
        <XAxis dataKey={x} {...axisProps} tickFormatter={xFormatter} />
        <YAxis {...axisProps} width={52} unit={yUnit} />
        <Tooltip {...tooltipProps} />
        {series.length > 1 && <Legend wrapperStyle={{ fontSize: 11 }} />}
        {series.map((s) => (
          <Line key={s.key} type="monotone" dataKey={s.key} name={s.label} stroke={s.color} dot={false} strokeWidth={1.75} connectNulls={false} isAnimationActive={false} />
        ))}
      </LineChart>
    </ChartBox>
  );
}

export function SimpleBars({
  data,
  x,
  series,
  height,
  label,
  yUnit,
  colorByRow,
}: {
  data: Record<string, unknown>[];
  x: string;
  series: SeriesDef[];
  height?: number;
  label: string;
  yUnit?: string;
  colorByRow?: (row: Record<string, unknown>) => string;
}) {
  return (
    <ChartBox height={height} label={label}>
      <BarChart data={data} margin={{ top: 8, right: 12, left: 0, bottom: 0 }}>
        <CartesianGrid stroke={CHART.grid} vertical={false} />
        <XAxis dataKey={x} {...axisProps} />
        <YAxis {...axisProps} width={52} unit={yUnit} />
        <Tooltip {...tooltipProps} />
        {series.length > 1 && <Legend wrapperStyle={{ fontSize: 11 }} />}
        {series.map((s) => (
          <Bar key={s.key} dataKey={s.key} name={s.label} fill={s.color} radius={[3, 3, 0, 0]} isAnimationActive={false}>
            {colorByRow && data.map((row, i) => <Cell key={i} fill={colorByRow(row)} />)}
          </Bar>
        ))}
      </BarChart>
    </ChartBox>
  );
}
