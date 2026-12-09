export const PROTO_COLOR: Record<string, string> = {
  tcp: "var(--p-tcp)",
  tls: "var(--p-tls)",
  quic: "var(--p-quic)",
  http1: "var(--p-h1)",
  http2: "var(--p-h2)",
  http3: "var(--p-h3)",
  h1: "var(--p-h1)",
  h2: "var(--p-h2)",
  h3: "var(--p-h3)",
  dns: "var(--p-dns)",
  ech: "var(--p-ech)",
  app: "var(--p-app)",
};

export function protoColor(p: string | null | undefined): string {
  if (!p) return "var(--fg-muted)";
  const k = p.toLowerCase().replace("http/1.1", "h1").replace("http/2", "h2").replace("http/3", "h3");
  return PROTO_COLOR[k] ?? "var(--fg-muted)";
}

export const CHART = {
  axis: "var(--fg-faint)",
  grid: "var(--line)",
  tooltipBg: "var(--panel-2)",
  tooltipBorder: "var(--line-strong)",
};
