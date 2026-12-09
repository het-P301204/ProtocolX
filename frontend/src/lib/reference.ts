/**
 * Protocol reference data. RFC numbers in the core table come from the ProtocolX
 * specification (docs). Status values marked `verify` must be confirmed against the
 * RFC Editor before being relied on; ProtocolX never invents identifiers.
 */

export type RefStatus =
  | "Internet Standard"
  | "Proposed Standard"
  | "Experimental"
  | "Informational"
  | "Internet-Draft"
  | "NIST standard"
  | "verify";

export interface RefEntry {
  area: string;
  name: string;
  id: string; // "RFC 9114", "draft-ietf-…", "FIPS 203"
  status: RefStatus;
  core: boolean; // listed in the ProtocolX specification table
  note?: string;
  url?: string;
}

const rfc = (n: number) => `https://www.rfc-editor.org/rfc/rfc${n}`;

export const REFERENCES: RefEntry[] = [
  { area: "HTTP", name: "HTTP Semantics", id: "RFC 9110", status: "Internet Standard", core: true, note: "STD 97", url: rfc(9110) },
  { area: "HTTP", name: "HTTP/1.1", id: "RFC 9112", status: "Internet Standard", core: true, note: "STD 99", url: rfc(9112) },
  { area: "HTTP", name: "HTTP/2", id: "RFC 9113", status: "Proposed Standard", core: true, note: "Obsoletes RFC 7540", url: rfc(9113) },
  { area: "HTTP", name: "HTTP/3", id: "RFC 9114", status: "Proposed Standard", core: true, url: rfc(9114) },
  { area: "HTTP", name: "QPACK: Field Compression for HTTP/3", id: "RFC 9204", status: "Proposed Standard", core: true, url: rfc(9204) },
  { area: "QUIC", name: "QUIC: A UDP-Based Multiplexed and Secure Transport", id: "RFC 9000", status: "Proposed Standard", core: true, url: rfc(9000) },
  { area: "QUIC", name: "Using TLS to Secure QUIC", id: "RFC 9001", status: "Proposed Standard", core: true, url: rfc(9001) },
  { area: "QUIC", name: "QUIC Loss Detection and Congestion Control", id: "RFC 9002", status: "Proposed Standard", core: true, url: rfc(9002) },
  { area: "QUIC", name: "QUIC Version 2", id: "RFC 9369", status: "Proposed Standard", core: true, url: rfc(9369) },
  { area: "TLS", name: "TLS 1.3", id: "RFC 8446", status: "Proposed Standard", core: true, url: rfc(8446) },
  { area: "TLS", name: "Application-Layer Protocol Negotiation (ALPN)", id: "RFC 7301", status: "Proposed Standard", core: true, url: rfc(7301) },
  { area: "TLS", name: "TLS Extensions incl. Server Name Indication", id: "RFC 6066", status: "Proposed Standard", core: true, url: rfc(6066) },
  { area: "TLS", name: "TLS Encrypted Client Hello (ECH)", id: "RFC 9849", status: "Proposed Standard", core: true, note: "Published March 2026", url: rfc(9849) },
  { area: "DNS", name: "Bootstrapping TLS Encrypted ClientHello with DNS Service Bindings", id: "RFC 9848", status: "Proposed Standard", core: true, note: "Published March 2026", url: rfc(9848) },
  { area: "TLS", name: "Post-Quantum Traditional (PQ/T) Hybrid Key Agreement Mechanisms for TLS 1.3", id: "RFC 10024", status: "Proposed Standard", core: true, note: "Published August 2026", url: rfc(10024) },
  { area: "DNS", name: "Service Binding (SVCB) and HTTPS DNS records", id: "RFC 9460", status: "Proposed Standard", core: true, url: rfc(9460) },
  { area: "DNS", name: "DNS Queries over HTTPS (DoH)", id: "RFC 8484", status: "Proposed Standard", core: true, url: rfc(8484) },
  { area: "DNS", name: "DNS over TLS (DoT)", id: "RFC 7858", status: "Proposed Standard", core: true, url: rfc(7858) },
  { area: "DNS", name: "DNS over Dedicated QUIC Connections (DoQ)", id: "RFC 9250", status: "Proposed Standard", core: true, url: rfc(9250) },
  { area: "DNS", name: "DNSSEC: Introduction and Requirements", id: "RFC 4033", status: "Proposed Standard", core: true, url: rfc(4033) },
  { area: "DNS", name: "DNSSEC: Resource Records", id: "RFC 4034", status: "Proposed Standard", core: true, url: rfc(4034) },
  { area: "DNS", name: "DNSSEC: Protocol Modifications", id: "RFC 4035", status: "Proposed Standard", core: true, url: rfc(4035) },

  { area: "QUIC", name: "An Unreliable Datagram Extension to QUIC", id: "RFC 9221", status: "Proposed Standard", core: false, url: rfc(9221) },
  { area: "QUIC", name: "Compatible Version Negotiation for QUIC", id: "RFC 9368", status: "Proposed Standard", core: false, url: rfc(9368) },
  { area: "HTTP", name: "HTTP Datagrams and the Capsule Protocol", id: "RFC 9297", status: "Proposed Standard", core: false, url: rfc(9297) },
  { area: "HTTP", name: "WebTransport over HTTP/3", id: "draft-ietf-webtrans-http3", status: "Internet-Draft", core: false, note: "Work in progress" },
  { area: "QUIC", name: "qlog: main logging schema", id: "draft-ietf-quic-qlog-main-schema", status: "Internet-Draft", core: false, note: "Work in progress; tooling uses specific draft versions" },
  { area: "QUIC", name: "qlog: QUIC event definitions", id: "draft-ietf-quic-qlog-quic-events", status: "Internet-Draft", core: false, note: "Work in progress" },
  { area: "Transport", name: "CUBIC for Fast and Long-Distance Networks", id: "RFC 9438", status: "Proposed Standard", core: false, url: rfc(9438) },
  { area: "Transport", name: "BBR Congestion Control", id: "draft-ietf-ccwg-bbr", status: "Internet-Draft", core: false, note: "Work in progress" },
  { area: "Transport", name: "Transmission Control Protocol (TCP)", id: "RFC 9293", status: "Internet Standard", core: false, note: "STD 7", url: rfc(9293) },
  { area: "HTTP", name: "HTTP Alternative Services (Alt-Svc)", id: "RFC 7838", status: "Proposed Standard", core: false, url: rfc(7838) },
  { area: "HTTP", name: "HTTP Strict Transport Security (HSTS)", id: "RFC 6797", status: "Proposed Standard", core: false, url: rfc(6797) },
  { area: "HTTP", name: "HPACK: Header Compression for HTTP/2", id: "RFC 7541", status: "Proposed Standard", core: false, url: rfc(7541) },
  { area: "PKI", name: "X.509 PKI Certificate and CRL Profile", id: "RFC 5280", status: "Proposed Standard", core: false, url: rfc(5280) },
  { area: "PKI", name: "Online Certificate Status Protocol (OCSP)", id: "RFC 6960", status: "Proposed Standard", core: false, url: rfc(6960) },
  { area: "PKI", name: "Certificate Transparency", id: "RFC 6962", status: "Experimental", core: false, url: rfc(6962) },
  { area: "Crypto", name: "Module-Lattice-Based Key-Encapsulation Mechanism (ML-KEM)", id: "FIPS 203", status: "NIST standard", core: false, note: "Published by NIST in 2024" },
];

export interface Milestone {
  year: number;
  area: "HTTP" | "TLS" | "QUIC" | "DNS" | "Privacy" | "PQ";
  title: string;
  detail: string;
  ref?: string;
}

/** Historical milestones. Years are publication years of the cited documents. */
export const MILESTONES: Milestone[] = [
  { year: 1983, area: "DNS", title: "Domain Name System specified", detail: "The original DNS specifications are published.", ref: "RFC 882, RFC 883" },
  { year: 1987, area: "DNS", title: "DNS concepts and implementation", detail: "The DNS specifications still in use today.", ref: "RFC 1034, RFC 1035" },
  { year: 1996, area: "HTTP", title: "HTTP/1.0 documented", detail: "Informational description of HTTP/1.0 as deployed.", ref: "RFC 1945" },
  { year: 1997, area: "HTTP", title: "HTTP/1.1", detail: "Persistent connections and Host header become standard.", ref: "RFC 2068" },
  { year: 1999, area: "TLS", title: "TLS 1.0", detail: "SSL 3.0 evolves into TLS under the IETF.", ref: "RFC 2246" },
  { year: 1999, area: "HTTP", title: "HTTP/1.1 revised", detail: "The long-lived HTTP/1.1 specification.", ref: "RFC 2616" },
  { year: 2000, area: "HTTP", title: "HTTP over TLS", detail: "How HTTPS uses TLS.", ref: "RFC 2818" },
  { year: 2003, area: "TLS", title: "Server Name Indication", detail: "SNI lets one IP host many TLS sites — and exposes the hostname in clear text.", ref: "RFC 3546" },
  { year: 2005, area: "DNS", title: "DNSSEC", detail: "Origin authentication and integrity for DNS data.", ref: "RFC 4033–4035" },
  { year: 2006, area: "TLS", title: "TLS 1.1", detail: "Fixes for CBC attacks.", ref: "RFC 4346" },
  { year: 2008, area: "TLS", title: "TLS 1.2", detail: "AEAD cipher suites and SHA-256-based PRF.", ref: "RFC 5246" },
  { year: 2012, area: "HTTP", title: "HTTP Strict Transport Security", detail: "Sites can require HTTPS.", ref: "RFC 6797" },
  { year: 2014, area: "TLS", title: "ALPN", detail: "Protocol negotiation inside the TLS handshake (used for h2 and h3).", ref: "RFC 7301" },
  { year: 2015, area: "HTTP", title: "HTTP/2", detail: "Binary framing, multiplexing and HPACK over one TCP connection.", ref: "RFC 7540, RFC 7541" },
  { year: 2016, area: "DNS", title: "DNS over TLS", detail: "Encrypted DNS transport on port 853.", ref: "RFC 7858" },
  { year: 2018, area: "TLS", title: "TLS 1.3", detail: "One round-trip handshake, encrypted certificates, legacy algorithms removed.", ref: "RFC 8446" },
  { year: 2018, area: "DNS", title: "DNS over HTTPS", detail: "DNS queries carried over HTTPS.", ref: "RFC 8484" },
  { year: 2018, area: "Privacy", title: "Encrypted SNI drafts begin", detail: "The IETF TLS working group starts work on encrypting the server name.", ref: "draft-ietf-tls-esni" },
  { year: 2021, area: "QUIC", title: "QUIC version 1", detail: "UDP-based, encrypted, multiplexed transport with TLS 1.3 built in.", ref: "RFC 9000, RFC 9001, RFC 9002" },
  { year: 2022, area: "HTTP", title: "HTTP/3 and the HTTP core revision", detail: "HTTP/3 over QUIC, QPACK, and HTTP semantics / HTTP/1.1 / HTTP/2 republished.", ref: "RFC 9110–9114, RFC 9204" },
  { year: 2022, area: "DNS", title: "DNS over QUIC", detail: "Encrypted DNS over dedicated QUIC connections.", ref: "RFC 9250" },
  { year: 2023, area: "QUIC", title: "QUIC version 2", detail: "A second QUIC version to exercise version negotiation and resist ossification.", ref: "RFC 9369" },
  { year: 2023, area: "DNS", title: "SVCB and HTTPS records", detail: "DNS can advertise ALPN (h3) and ECH configurations.", ref: "RFC 9460" },
  { year: 2024, area: "PQ", title: "ML-KEM standardised", detail: "NIST publishes the module-lattice KEM used in hybrid TLS key exchange.", ref: "FIPS 203" },
  { year: 2024, area: "PQ", title: "Hybrid key exchange reaches browsers", detail: "Major browsers and TLS libraries ship X25519MLKEM768 hybrid key agreement.", ref: "draft-ietf-tls-ecdhe-mlkem" },
];
