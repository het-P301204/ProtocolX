"use client";

import { Play, Pause, SkipBack, SkipForward, RotateCcw, ChevronsRight } from "lucide-react";
import { Button } from "@/components/ui/button";
import type { usePlayback } from "@/lib/use-playback";

export function PlaybackControls({ pb, total, times }: { pb: ReturnType<typeof usePlayback>; total: number; times: number[] }) {
  const disabled = total === 0;
  return (
    <div className="flex flex-wrap items-center gap-2">
      <div className="flex items-center gap-1">
        <Button size="icon" variant="ghost" onClick={pb.prev} disabled={disabled || pb.cursor <= 0} aria-label="Previous event">
          <SkipBack />
        </Button>
        {pb.playing ? (
          <Button size="icon" variant="primary" onClick={pb.pause} disabled={disabled} aria-label="Pause playback">
            <Pause />
          </Button>
        ) : (
          <Button size="icon" variant="primary" onClick={pb.play} disabled={disabled} aria-label={pb.cursor > 0 ? "Resume playback" : "Play"}>
            <Play />
          </Button>
        )}
        <Button size="icon" variant="ghost" onClick={pb.next} disabled={disabled || pb.cursor >= total - 1} aria-label="Next event">
          <SkipForward />
        </Button>
        <Button size="icon" variant="ghost" onClick={pb.end} disabled={disabled} aria-label="Jump to last event">
          <ChevronsRight />
        </Button>
        <Button size="icon" variant="ghost" onClick={pb.restart} disabled={disabled} aria-label="Restart playback">
          <RotateCcw />
        </Button>
      </div>
      <label className="flex min-w-[180px] flex-1 items-center gap-2">
        <span className="sr-only">Scrub timeline</span>
        <input
          type="range"
          min={0}
          max={Math.max(0, total - 1)}
          value={Math.max(0, pb.cursor)}
          onChange={(e) => pb.seek(Number(e.target.value))}
          disabled={disabled}
          className="w-full"
          aria-valuetext={times[pb.cursor] !== undefined ? `${times[pb.cursor].toFixed(2)} ms` : undefined}
        />
      </label>
      <span className="font-mono text-xs text-fg-muted tabular">
        {total ? `${pb.cursor + 1}/${total}` : "0/0"} · {times[pb.cursor] !== undefined ? `${times[pb.cursor].toFixed(2)} ms` : "—"}
      </span>
      <label className="flex items-center gap-1 text-xs text-fg-muted">
        Speed
        <select
          className="h-8 rounded border border-line-strong bg-bg-sunken px-1 text-xs text-fg"
          value={pb.speed}
          onChange={(e) => pb.setSpeed(Number(e.target.value))}
        >
          {[0.25, 0.5, 1, 2, 4].map((s) => (
            <option key={s} value={s}>
              {s}×
            </option>
          ))}
        </select>
      </label>
    </div>
  );
}
