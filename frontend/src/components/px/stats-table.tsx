import { Table, THead, TBody, TR, TH, TD } from "@/components/ui/table";
import { Val } from "./value";
import { fmtMs } from "@/lib/format";
import { percentileSupported, sampleNote } from "@/lib/stats";
import type { Stats } from "@/lib/types";

export function StatsTable({ rows, unit = "ms" }: { rows: { label: string; stats: Stats }[]; unit?: "ms" }) {
  void unit;
  const cell = (s: Stats, k: keyof Omit<Stats, "n">, pct?: "p50" | "p90" | "p95" | "p99") => {
    if (pct && !percentileSupported(pct, s.n))
      return <span className="text-fg-faint" title={`Not shown: n=${s.n} is too small for ${pct}`}>n/a</span>;
    return <Val v={fmtMs(s[k])} compact />;
  };
  const notes = rows.map((r) => ({ label: r.label, note: sampleNote(r.stats.n) })).filter((x) => x.note);
  return (
    <div>
      <Table>
        <THead>
          <TR>
            <TH>Metric</TH>
            <TH className="text-right">n</TH>
            <TH className="text-right">min</TH>
            <TH className="text-right">median</TH>
            <TH className="text-right">mean</TH>
            <TH className="text-right">σ</TH>
            <TH className="text-right">p90</TH>
            <TH className="text-right">p95</TH>
            <TH className="text-right">p99</TH>
            <TH className="text-right">max</TH>
          </TR>
        </THead>
        <TBody>
          {rows.map(({ label, stats: s }) => (
            <TR key={label}>
              <TD className="font-medium">{label}</TD>
              <TD className="text-right font-mono text-xs tabular">{s.n}</TD>
              <TD className="text-right font-mono text-xs">{cell(s, "min")}</TD>
              <TD className="text-right font-mono text-xs">{cell(s, "median", "p50")}</TD>
              <TD className="text-right font-mono text-xs">{cell(s, "mean")}</TD>
              <TD className="text-right font-mono text-xs">{cell(s, "stddev")}</TD>
              <TD className="text-right font-mono text-xs">{cell(s, "p90", "p90")}</TD>
              <TD className="text-right font-mono text-xs">{cell(s, "p95", "p95")}</TD>
              <TD className="text-right font-mono text-xs">{cell(s, "p99", "p99")}</TD>
              <TD className="text-right font-mono text-xs">{cell(s, "max")}</TD>
            </TR>
          ))}
        </TBody>
      </Table>
      {notes.length > 0 && (
        <ul className="mt-2 space-y-0.5 text-[11px] text-warn">
          {notes.map((n) => (
            <li key={n.label}>
              {n.label}: {n.note}
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
