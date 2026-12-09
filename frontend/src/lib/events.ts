import type { ProtocolEvent } from "./types";

export interface EventFilter {
  protocols: Set<string>;
  directions: Set<string>;
  text: string;
}

export function filterEvents(events: ProtocolEvent[], f: Partial<EventFilter>): ProtocolEvent[] {
  const text = (f.text ?? "").trim().toLowerCase();
  return events.filter((e) => {
    if (f.protocols && f.protocols.size > 0 && !f.protocols.has(e.protocol)) return false;
    if (f.directions && f.directions.size > 0 && !f.directions.has(e.direction)) return false;
    if (text) {
      const hay = `${e.type} ${e.protocol} ${e.packetType ?? ""} ${(e.frames ?? []).join(" ")}`.toLowerCase();
      if (!hay.includes(text)) return false;
    }
    return true;
  });
}

export function sortByTime(events: ProtocolEvent[]): ProtocolEvent[] {
  return [...events].sort((a, b) => a.t - b.t);
}

export interface StateStep {
  layer: "TCP" | "TLS" | "QUIC" | "HTTP";
  state: string;
  t: number;
  eventId: string;
}

/**
 * Derive a connection-state progression strictly from the observed event types.
 * Only events that were actually present advance a state; nothing is inferred from timings.
 */
export function deriveStates(events: ProtocolEvent[]): StateStep[] {
  const out: StateStep[] = [];
  const push = (layer: StateStep["layer"], state: string, e: ProtocolEvent) => {
    const last = [...out].reverse().find((s) => s.layer === layer);
    if (last?.state === state) return;
    out.push({ layer, state, t: e.t, eventId: e.id });
  };
  for (const e of sortByTime(events)) {
    const ty = e.type.toLowerCase();
    if (e.protocol === "tcp") {
      if (ty === "syn") push("TCP", "SYN_SENT", e);
      else if (ty === "syn_ack") push("TCP", "SYN_RECEIVED", e);
      else if (ty === "ack" && out.some((s) => s.layer === "TCP" && s.state === "SYN_RECEIVED")) push("TCP", "ESTABLISHED", e);
      else if (ty === "fin") push("TCP", "FIN_WAIT", e);
      else if (ty === "rst") push("TCP", "RESET", e);
    } else if (e.protocol === "tls" || e.protocol === "ech") {
      if (ty === "client_hello") push("TLS", "CLIENT_HELLO_SENT", e);
      else if (ty === "hello_retry_request") push("TLS", "HELLO_RETRY", e);
      else if (ty === "server_hello") push("TLS", "SERVER_HELLO_RECEIVED", e);
      else if (ty === "certificate") push("TLS", "CERTIFICATE_RECEIVED", e);
      else if (ty === "finished" && e.direction === "server_to_client") push("TLS", "SERVER_FINISHED", e);
      else if (ty === "finished" && e.direction === "client_to_server") push("TLS", "HANDSHAKE_COMPLETE", e);
      else if (ty === "handshake_complete") push("TLS", "HANDSHAKE_COMPLETE", e);
    } else if (e.protocol === "quic") {
      const pt = (e.packetType ?? "").toLowerCase();
      if (ty === "version_negotiation") push("QUIC", "VERSION_NEGOTIATION", e);
      else if (ty === "retry") push("QUIC", "RETRY_RECEIVED", e);
      else if (pt === "initial" && e.direction === "client_to_server") push("QUIC", "INITIAL_SENT", e);
      else if (pt === "handshake") push("QUIC", "HANDSHAKE", e);
      else if (ty === "handshake_done" || (e.frames ?? []).some((f) => f.toLowerCase() === "handshake_done")) push("QUIC", "HANDSHAKE_CONFIRMED", e);
      else if (pt === "1rtt" && !out.some((s) => s.layer === "QUIC" && s.state === "HANDSHAKE_CONFIRMED")) push("QUIC", "1-RTT_KEYS", e);
      else if (ty === "path_challenge") push("QUIC", "PATH_VALIDATING", e);
      else if (ty === "path_response") push("QUIC", "PATH_VALIDATED", e);
      else if (ty === "connection_close") push("QUIC", "CLOSED", e);
    } else if (e.protocol === "http1" || e.protocol === "http2" || e.protocol === "http3") {
      if (ty === "headers" && e.direction === "client_to_server") push("HTTP", "REQUEST_SENT", e);
      else if (ty === "headers" && e.direction === "server_to_client") push("HTTP", "RESPONSE_HEADERS", e);
      else if (ty === "data" && e.direction === "server_to_client") push("HTTP", "RESPONSE_BODY", e);
    }
  }
  return out;
}

export function groupByStream(events: ProtocolEvent[]): { streamId: number | null; events: ProtocolEvent[] }[] {
  const m = new Map<number | null, ProtocolEvent[]>();
  for (const e of events) {
    const k = e.streamId === undefined ? null : e.streamId;
    if (!m.has(k)) m.set(k, []);
    m.get(k)!.push(e);
  }
  return [...m.entries()]
    .sort((a, b) => (a[0] === null ? -1 : b[0] === null ? 1 : a[0] - b[0]))
    .map(([streamId, events]) => ({ streamId, events }));
}

/** Count distinct direction changes ("flights") among handshake-phase events. */
export function countFlights(events: ProtocolEvent[]): number {
  let flights = 0;
  let last: string | null = null;
  for (const e of sortByTime(events)) {
    if (e.direction === "local") continue;
    if (e.direction !== last) {
      flights++;
      last = e.direction;
    }
  }
  return flights;
}

export function sumBytes(events: ProtocolEvent[]): number | null {
  const sized = events.filter((e) => typeof e.size === "number");
  if (sized.length === 0) return null;
  return sized.reduce((a, e) => a + (e.size as number), 0);
}
