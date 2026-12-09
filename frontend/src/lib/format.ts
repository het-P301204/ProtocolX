// Formatting helpers. Every helper treats null/undefined as "not observable" and never as zero.

export const NOT_OBSERVABLE = "not observable";

export function isObservable(v: number | null | undefined): v is number {
  return typeof v === "number" && Number.isFinite(v);
}

export function fmtMs(v: number | null | undefined, digits?: number): string | null {
  if (!isObservable(v)) return null;
  const d = digits ?? (Math.abs(v) >= 100 ? 0 : Math.abs(v) >= 10 ? 1 : 2);
  if (Math.abs(v) >= 10_000) return `${(v / 1000).toFixed(1)} s`;
  return `${v.toFixed(d)} ms`;
}

export function fmtBytes(v: number | null | undefined): string | null {
  if (!isObservable(v)) return null;
  const units = ["B", "KiB", "MiB", "GiB"];
  let n = v;
  let i = 0;
  while (Math.abs(n) >= 1024 && i < units.length - 1) {
    n /= 1024;
    i++;
  }
  return `${i === 0 ? n.toFixed(0) : n.toFixed(n >= 100 ? 0 : 1)} ${units[i]}`;
}

/** Bits per second, decimal units (network convention). */
export function fmtBps(v: number | null | undefined): string | null {
  if (!isObservable(v)) return null;
  const units = ["bit/s", "kbit/s", "Mbit/s", "Gbit/s"];
  let n = v;
  let i = 0;
  while (Math.abs(n) >= 1000 && i < units.length - 1) {
    n /= 1000;
    i++;
  }
  return `${n.toFixed(n >= 100 || i === 0 ? 0 : 1)} ${units[i]}`;
}

export function fmtPct(v: number | null | undefined, digits = 1, isFraction = false): string | null {
  if (!isObservable(v)) return null;
  return `${(isFraction ? v * 100 : v).toFixed(digits)}%`;
}

export function fmtNum(v: number | null | undefined, digits = 0): string | null {
  if (!isObservable(v)) return null;
  return v.toLocaleString("en-GB", { maximumFractionDigits: digits, minimumFractionDigits: digits });
}

export function fmtKbit(v: number | null | undefined): string | null {
  if (!isObservable(v)) return null;
  return fmtBps(v * 1000);
}

export function fmtDate(iso: string | null | undefined): string | null {
  if (!iso) return null;
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return null;
  return d.toLocaleString("en-GB", {
    year: "numeric",
    month: "short",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
  });
}

export function fmtRelative(iso: string | null | undefined, now: number = Date.now()): string | null {
  if (!iso) return null;
  const t = new Date(iso).getTime();
  if (Number.isNaN(t)) return null;
  const s = Math.round((now - t) / 1000);
  if (s < 60) return `${s}s ago`;
  if (s < 3600) return `${Math.round(s / 60)}m ago`;
  if (s < 86400) return `${Math.round(s / 3600)}h ago`;
  return `${Math.round(s / 86400)}d ago`;
}

export function fmtDuration(sec: number | null | undefined): string | null {
  if (!isObservable(sec)) return null;
  const h = Math.floor(sec / 3600);
  const m = Math.floor((sec % 3600) / 60);
  const s = Math.floor(sec % 60);
  if (h) return `${h}h ${m}m`;
  if (m) return `${m}m ${s}s`;
  return `${s}s`;
}

export const PROTO_LABEL: Record<string, string> = {
  h1: "HTTP/1.1",
  h2: "HTTP/2",
  h3: "HTTP/3",
  http1: "HTTP/1.1",
  http2: "HTTP/2",
  http3: "HTTP/3",
  tcp: "TCP",
  tls: "TLS",
  quic: "QUIC",
  dns: "DNS",
  ech: "ECH",
  app: "App",
};

export function protoLabel(p: string | null | undefined): string {
  if (!p) return "—";
  return PROTO_LABEL[p] ?? p;
}

export function humanize(s: string): string {
  return s.replace(/[_-]+/g, " ").replace(/^\w/, (c) => c.toUpperCase());
}
