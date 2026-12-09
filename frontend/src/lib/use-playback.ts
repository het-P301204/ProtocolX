"use client";

import { useCallback, useEffect, useRef, useState } from "react";

/**
 * Event playback. Delays follow the recorded gaps between events, time-dilated and clamped
 * so sub-millisecond handshakes remain watchable. Order and timestamps are never altered.
 */
export function playbackDelay(gapMs: number, speed: number): number {
  const base = Math.max(350, Math.min(1600, gapMs * 25));
  return base / Math.max(0.1, speed);
}

export function usePlayback(times: number[]) {
  const n = times.length;
  const [cursor, setCursor] = useState(n > 0 ? 0 : -1);
  const [playing, setPlaying] = useState(false);
  const [speed, setSpeed] = useState(1);
  const timer = useRef<number | null>(null);

  // A new event list resets playback (adjusting state during render, keyed on content).
  const key = times.join(",");
  const [prevKey, setPrevKey] = useState(key);
  if (prevKey !== key) {
    setPrevKey(key);
    setCursor(n > 0 ? 0 : -1);
    setPlaying(false);
  }

  const atEnd = cursor >= n - 1;
  const active = playing && !atEnd;

  useEffect(() => {
    if (!active) return;
    const gap = (times[cursor + 1] ?? 0) - (times[cursor] ?? 0);
    timer.current = window.setTimeout(() => setCursor((c) => Math.min(n - 1, c + 1)), playbackDelay(gap, speed));
    return () => {
      if (timer.current) window.clearTimeout(timer.current);
    };
  }, [active, cursor, n, speed, times]);

  const seek = useCallback((i: number) => setCursor(Math.max(0, Math.min(n - 1, i))), [n]);
  return {
    cursor,
    playing: active,
    speed,
    setSpeed,
    seek,
    play: () => {
      if (atEnd) setCursor(0);
      setPlaying(true);
    },
    pause: () => setPlaying(false),
    restart: () => {
      setCursor(0);
      setPlaying(true);
    },
    next: () => seek(cursor + 1),
    prev: () => seek(cursor - 1),
    end: () => seek(n - 1),
  };
}
