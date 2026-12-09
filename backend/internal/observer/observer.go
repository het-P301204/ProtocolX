// Package observer builds the Network Observer Mode visibility matrix: for a
// chosen combination of HTTPS, ECH, DNS transport and HTTP/3, which entity can
// observe which piece of metadata. The base matrix is a protocol model; when
// an ECH-lab session is supplied its measured observations override the model.
package observer

import "strings"

// Field visibility values.
const (
	Visible       = "visible"
	Encrypted     = "encrypted"
	Indirect      = "indirect"
	Inferable     = "inferable"
	NotAssessed   = "not_assessed"
	NotApplicable = "not_applicable"
)

// Request mirrors the /api/observer/matrix body.
type Request struct {
	HTTPS             bool   `json:"https"`
	ECH               bool   `json:"ech"`
	DNS               string `json:"dns"` // plain | doh | dot | doq
	HTTP3             bool   `json:"http3"`
	EvidenceSessionID string `json:"evidenceSessionId,omitempty"`
}

// Cell is one field for one perspective.
type Cell struct {
	Field       string `json:"field"`
	Visibility  string `json:"visibility"`
	Explanation string `json:"explanation"`
}

// Perspective is one observer.
type Perspective struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Fields []Cell `json:"fields"`
}

// Matrix mirrors ObserverMatrix.
type Matrix struct {
	Perspectives []Perspective `json:"perspectives"`
	Evidence     string        `json:"evidence"`
	Notes        []string      `json:"notes"`
}

// LabObservation is a measured field from the ECH lab.
type LabObservation struct {
	Field      string
	Visibility string
	Note       string
}

// Fields in display order.
var Fields = []string{"Destination IP address", "Source IP address", "Transport and port", "DNS query name",
	"Intended hostname (SNI)", "Outer SNI (ECH public name)", "TLS version indicators", "Server certificate",
	"URL path and headers", "Response content", "Packet sizes", "Packet timing", "Traffic volume"}

// Build computes the matrix.
func Build(r Request, lab []LabObservation) Matrix {
	if r.DNS == "" {
		r.DNS = "plain"
	}
	if !r.HTTPS {
		r.ECH, r.HTTP3 = false, false
	}
	onPath := func(id, name string, isp bool) Perspective {
		p := Perspective{ID: id, Name: name}
		add := func(f, v, e string) { p.Fields = append(p.Fields, Cell{f, v, e}) }
		add("Destination IP address", Visible, "IP headers are never encrypted.")
		if isp {
			add("Source IP address", Visible, "The provider sees your public address (after any home NAT).")
		} else {
			add("Source IP address", Visible, "The local network sees your device's local address and MAC.")
		}
		tp := "TCP 443"
		if r.HTTP3 {
			tp = "UDP 443 (QUIC)"
		}
		if !r.HTTPS {
			tp = "TCP 80"
		}
		add("Transport and port", Visible, tp+" is visible in plaintext transport headers.")
		switch r.DNS {
		case "plain":
			add("DNS query name", Visible, "Plaintext DNS (UDP/TCP 53) exposes every query name.")
		case "doh":
			add("DNS query name", Encrypted, "Queries travel inside HTTPS to the resolver; the observer sees a TLS connection to the resolver's IP.")
		default:
			add("DNS query name", Encrypted, "Queries are encrypted, but port 853 reveals that DNS-over-"+strings.ToUpper(r.DNS[2:])+" is in use (indirect signal).")
		}
		switch {
		case !r.HTTPS:
			add("Intended hostname (SNI)", Visible, "Without TLS the Host header is plaintext.")
			add("Outer SNI (ECH public name)", NotApplicable, "No TLS.")
		case r.ECH:
			add("Intended hostname (SNI)", Encrypted, "Carried in the encrypted inner ClientHello when ECH is accepted.")
			add("Outer SNI (ECH public name)", Visible, "The client-facing server's public name is sent in the outer ClientHello.")
		case r.HTTP3:
			add("Intended hostname (SNI)", Visible, "QUIC Initial packets are protected with keys any observer can derive from the connection ID, so the SNI is readable.")
			add("Outer SNI (ECH public name)", NotApplicable, "ECH not used.")
		default:
			add("Intended hostname (SNI)", Visible, "Plaintext SNI in the TLS ClientHello.")
			add("Outer SNI (ECH public name)", NotApplicable, "ECH not used.")
		}
		if r.HTTPS {
			add("TLS version indicators", Visible, "supported_versions in ClientHello/ServerHello are plaintext.")
			add("Server certificate", Encrypted, "Encrypted in TLS 1.3 (visible in TLS 1.2).")
			add("URL path and headers", Encrypted, "Inside TLS application data.")
			add("Response content", Encrypted, "Inside TLS application data.")
		} else {
			add("TLS version indicators", NotApplicable, "No TLS.")
			add("Server certificate", NotApplicable, "No TLS.")
			add("URL path and headers", Visible, "Plain HTTP.")
			add("Response content", Visible, "Plain HTTP.")
		}
		add("Packet sizes", Visible, "Lengths are always observable; padding only blurs them.")
		add("Packet timing", Visible, "Arrival times are always observable.")
		add("Traffic volume", Visible, "Enables traffic-analysis inference of the site or activity.")
		return p
	}
	resolver := Perspective{ID: "dns_resolver", Name: "DNS resolver"}
	radd := func(f, v, e string) { resolver.Fields = append(resolver.Fields, Cell{f, v, e}) }
	radd("Destination IP address", Inferable, "The resolver knows the addresses it returned.")
	radd("Source IP address", Visible, "The resolver sees the querying address (or the provider's, via ECS/NAT).")
	radd("Transport and port", NotApplicable, "The resolver is not on the web connection's path.")
	radd("DNS query name", Visible, "Encrypted DNS protects the query in transit, not from the resolver itself.")
	radd("Intended hostname (SNI)", Inferable, "Usually the same name that was resolved.")
	radd("Outer SNI (ECH public name)", NotApplicable, "Not on path.")
	for _, f := range []string{"TLS version indicators", "Server certificate", "URL path and headers", "Response content", "Packet sizes", "Packet timing", "Traffic volume"} {
		radd(f, NotApplicable, "Not on the web connection's path.")
	}
	terminator := Perspective{ID: "tls_terminator", Name: "TLS termination service (CDN/proxy)"}
	dest := Perspective{ID: "destination", Name: "Destination server"}
	for _, p := range []*Perspective{&terminator, &dest} {
		for _, f := range Fields {
			v, e := Visible, "The endpoint that terminates TLS decrypts the connection."
			switch f {
			case "DNS query name":
				v, e = NotApplicable, "Not involved in name resolution (unless it is also the resolver)."
			case "Outer SNI (ECH public name)":
				if r.ECH {
					v, e = Visible, "Receives the outer ClientHello."
				} else {
					v, e = NotApplicable, "ECH not used."
				}
			}
			if p.ID == "destination" && f == "Source IP address" && r.HTTPS {
				v, e = Indirect, "If a CDN terminates TLS, the origin sees the CDN's address and may get the client IP via headers."
			}
			p.Fields = append(p.Fields, Cell{f, v, e})
		}
	}
	m := Matrix{Perspectives: []Perspective{onPath("local_network", "Local network observer (e.g. Wi-Fi)", false),
		onPath("access_provider", "Access network provider (ISP)", true), resolver, terminator, dest}, Evidence: "model"}
	m.Notes = []string{
		"No configuration provides anonymity. Destination IP, timing and volume remain visible to on-path observers.",
		"Encrypted DNS shifts trust to the chosen resolver; it does not remove it.",
		"ECH protects the intended hostname only when the server accepts it; a published config alone does not prove protection.",
	}
	if len(lab) > 0 {
		m.Evidence = "laboratory"
		for pi := range m.Perspectives[:2] {
			for fi, c := range m.Perspectives[pi].Fields {
				for _, o := range lab {
					if labField(o.Field) == c.Field {
						m.Perspectives[pi].Fields[fi].Visibility = o.Visibility
						m.Perspectives[pi].Fields[fi].Explanation = "Measured in the ECH lab: " + o.Note
					}
				}
			}
		}
		m.Notes = append(m.Notes, "On-path rows were overridden by measured ECH-lab observations where available.")
	}
	return m
}

func labField(f string) string {
	switch f {
	case "Outer server name (SNI)":
		return "Outer SNI (ECH public name)"
	case "Intended hostname":
		return "Intended hostname (SNI)"
	case "DNS queries":
		return "DNS query name"
	}
	return f
}
