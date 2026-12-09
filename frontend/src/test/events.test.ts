import { describe, expect, it } from "vitest";
import { countFlights, deriveStates, filterEvents, groupByStream, sumBytes } from "@/lib/events";
import type { ProtocolEvent } from "@/lib/types";

let n = 0;
function ev(p: Partial<ProtocolEvent> & Pick<ProtocolEvent, "protocol" | "type" | "direction" | "t">): ProtocolEvent {
  n++;
  return { id: `e${n}`, evidence: "observed", confidence: "high", visibility: "client", ...p } as ProtocolEvent;
}

describe("deriveStates", () => {
  it("derives TCP and TLS states only from observed events", () => {
    const events = [
      ev({ protocol: "tcp", type: "syn", direction: "client_to_server", t: 0 }),
      ev({ protocol: "tcp", type: "syn_ack", direction: "server_to_client", t: 1 }),
      ev({ protocol: "tcp", type: "ack", direction: "client_to_server", t: 2 }),
      ev({ protocol: "tls", type: "client_hello", direction: "client_to_server", t: 3 }),
      ev({ protocol: "tls", type: "server_hello", direction: "server_to_client", t: 4 }),
      ev({ protocol: "tls", type: "finished", direction: "client_to_server", t: 6 }),
    ];
    const states = deriveStates(events).map((s) => `${s.layer}:${s.state}`);
    expect(states).toEqual([
      "TCP:SYN_SENT",
      "TCP:SYN_RECEIVED",
      "TCP:ESTABLISHED",
      "TLS:CLIENT_HELLO_SENT",
      "TLS:SERVER_HELLO_RECEIVED",
      "TLS:HANDSHAKE_COMPLETE",
    ]);
  });

  it("does not invent ESTABLISHED without a SYN-ACK", () => {
    const states = deriveStates([ev({ protocol: "tcp", type: "ack", direction: "client_to_server", t: 0 })]);
    expect(states).toEqual([]);
  });

  it("derives QUIC states from packet types and frames", () => {
    const states = deriveStates([
      ev({ protocol: "quic", type: "packet_sent", packetType: "initial", direction: "client_to_server", t: 0 }),
      ev({ protocol: "quic", type: "packet_received", packetType: "handshake", direction: "server_to_client", t: 1 }),
      ev({ protocol: "quic", type: "packet_received", packetType: "1rtt", frames: ["HANDSHAKE_DONE"], direction: "server_to_client", t: 2 }),
    ]).map((s) => s.state);
    expect(states).toEqual(["INITIAL_SENT", "HANDSHAKE", "HANDSHAKE_CONFIRMED"]);
  });

  it("sorts by time before deriving", () => {
    const states = deriveStates([
      ev({ protocol: "tcp", type: "syn_ack", direction: "server_to_client", t: 5 }),
      ev({ protocol: "tcp", type: "syn", direction: "client_to_server", t: 1 }),
    ]).map((s) => s.state);
    expect(states).toEqual(["SYN_SENT", "SYN_RECEIVED"]);
  });
});

describe("event helpers", () => {
  const events = [
    ev({ protocol: "http3", type: "headers", direction: "client_to_server", t: 0, streamId: 0, size: 100 }),
    ev({ protocol: "http3", type: "data", direction: "server_to_client", t: 1, streamId: 0, size: null }),
    ev({ protocol: "http3", type: "headers", direction: "client_to_server", t: 2, streamId: 4, size: 50 }),
  ];
  it("groups by stream", () => {
    expect(groupByStream(events).map((g) => g.events.length).sort()).toEqual([1, 2]);
  });
  it("sums only observed sizes", () => {
    expect(sumBytes(events)).toBe(150);
    expect(sumBytes([events[1]])).toBeNull();
  });
  it("filters by protocol", () => {
    expect(filterEvents(events, { protocols: new Set(["tcp"]) })).toHaveLength(0);
    expect(filterEvents(events, { protocols: new Set(["http3"]), text: "data" })).toHaveLength(1);
  });
  it("counts direction changes as flights", () => {
    expect(countFlights(events)).toBe(3);
  });
});
