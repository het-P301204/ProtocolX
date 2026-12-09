// Package echlab runs the ECH Privacy Laboratory: a controlled DNS server that
// publishes an HTTPS record with an ECH configuration, an ECH-capable TLS
// server, and an instrumented client whose wire bytes are inspected to report
// what a network observer can read. ECH acceptance is verified with
// crypto/tls ConnectionState.ECHAccepted on both endpoints, never inferred
// from DNS or from the presence of an ECH extension.
package echlab

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/miekg/dns"

	"protocolx/internal/dnsx"
	"protocolx/internal/ech"
	"protocolx/internal/model"
	"protocolx/internal/pki"
	"protocolx/internal/testserver"
	"protocolx/internal/tlswire"
)

// Observation is one row of the observer table.
type Observation struct {
	Field       string  `json:"field"`
	Visibility  string  `json:"visibility"` // visible|encrypted|indirect|inferable|not_assessed|not_applicable
	Value       *string `json:"value"`
	Explanation string  `json:"explanation"`
}

// Result mirrors ECHLabResult in docs/API.md.
type Result struct {
	ID              string                `json:"id"`
	Mode            string                `json:"mode"`
	States          []string              `json:"states"` // stable state IDs, see docs/API.md
	ECHOffered      bool                  `json:"echOffered"`
	ECHAccepted     bool                  `json:"echAccepted"`
	OuterSNI        *string               `json:"outerSNI"`
	InnerSNI        *string               `json:"innerSNI"`
	DNSTransport    string                `json:"dnsTransport"`
	DNSQueryVisible bool                  `json:"dnsQueryVisible"`
	Observations    []Observation         `json:"observations"`
	Events          []model.ProtocolEvent `json:"events"`
	Evidence        string                `json:"evidence"`
	Limitations     []string              `json:"limitations"`
	CreatedAt       time.Time             `json:"createdAt"`
	ClientHello     *tlswire.Hello        `json:"clientHello"`
	ServerSawSNI    *string               `json:"serverSawSNI"`
}

// Lab holds the long-lived controlled infrastructure.
type Lab struct {
	mu      sync.Mutex
	runMu   sync.Mutex // one run at a time: DNS observations and server state are per run
	bundle  *pki.Bundle
	keys    *ech.KeySet
	srv     *testserver.Server
	dns     *dnsx.LabServer
	lastSNI string
	lastECH bool
}

// New starts the lab infrastructure on loopback.
func New(b *pki.Bundle) (*Lab, error) {
	k, err := ech.Generate(1, pki.LabPublicName)
	if err != nil {
		return nil, err
	}
	l := &Lab{bundle: b, keys: k}
	l.srv, err = testserver.Start(testserver.Options{Cert: b.Leaf, ECHKeys: k.ServerKeys(), OnTLS: func(_ string, cs tls.ConnectionState) {
		l.mu.Lock()
		l.lastSNI, l.lastECH = cs.ServerName, cs.ECHAccepted
		l.mu.Unlock()
	}})
	if err != nil {
		return nil, err
	}
	l.dns, err = dnsx.StartLabServer(map[string]net.IP{pki.LabSecretName: net.ParseIP("127.0.0.1"), pki.LabPublicName: net.ParseIP("127.0.0.1")}, k.ConfigList, b.Leaf)
	if err != nil {
		l.srv.Close()
		return nil, err
	}
	return l, nil
}

// Close stops the lab.
func (l *Lab) Close() {
	l.srv.Close()
	l.dns.Close()
}

// Run executes one mode: conventional | ech | encrypted-dns | ech-encrypted-dns.
func (l *Lab) Run(ctx context.Context, mode, dnsTransport string) (*Result, error) {
	useECH := mode == "ech" || mode == "ech-encrypted-dns"
	encDNS := mode == "encrypted-dns" || mode == "ech-encrypted-dns"
	if !useECH && !encDNS && mode != "conventional" {
		return nil, fmt.Errorf("unknown mode %q", mode)
	}
	transport := "udp"
	if encDNS {
		transport = "doh"
		if dnsTransport == "dot" {
			transport = "dot"
		}
	}
	res := &Result{Mode: mode, CreatedAt: time.Now().UTC(), Evidence: "controlled laboratory: client socket bytes, lab DNS server wire capture, crypto/tls endpoint state"}
	res.DNSTransport = map[string]string{"udp": "plain", "doh": "doh", "dot": "dot"}[transport]
	resolver := l.dns.Resolver(l.bundle.Pool)
	l.runMu.Lock()
	defer l.runMu.Unlock()
	l.dns.Reset()
	base := time.Now()
	var events []model.ProtocolEvent
	// 1. DNS: HTTPS record (carries ECH config) and A record
	qtype := "A"
	if useECH {
		qtype = "HTTPS"
	}
	dres, err := dnsx.Query(ctx, resolver, pki.LabSecretName, qtype, transport, false)
	if err != nil {
		return nil, fmt.Errorf("lab DNS query: %w", err)
	}
	events = append(events, model.ProtocolEvent{Protocol: "dns", Type: "query_" + strings.ToLower(qtype), T: 0, Direction: model.DirC2S,
		Src: "client", Dst: "resolver", Evidence: model.EvidenceDNS, Confidence: model.ConfidenceHigh, Visibility: "client",
		Detail: map[string]any{"transport": transport, "durationMs": dres.DurationMs}})
	qname := dns.Fqdn(pki.LabSecretName)
	for _, o := range l.dns.Snapshot() {
		if o.Transport == "udp" && bytes.Contains(o.Wire, wireName(qname)) {
			res.DNSQueryVisible = true
		}
	}
	var echList []byte
	if useECH {
		recs := dnsx.ParseSVCB(dres.Msg)
		if len(recs) > 0 && recs[0].HasECH {
			res.States = append(res.States, "config_discovered")
			echList = recs[0].ECHConfigList
			if len(recs[0].ECHConfigs) > 0 && recs[0].ECHConfigs[0].Supported {
				res.States = append(res.States, "config_valid")
			}
		} else {
			res.States = append(res.States, "inconclusive")
			return res, errors.New("HTTPS record carried no ECH configuration")
		}
	}
	// 2. TLS with a tapped socket
	var tap *tlswire.Tap
	tc := &tls.Config{ServerName: pki.LabSecretName, RootCAs: l.bundle.Pool, MinVersion: tls.VersionTLS13, NextProtos: []string{"http/1.1"},
		EncryptedClientHelloConfigList: echList}
	dctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	raw, err := (&net.Dialer{}).DialContext(dctx, "tcp", l.srv.TCPAddr)
	if err != nil {
		return nil, err
	}
	tap = tlswire.NewTap(raw)
	conn := tls.Client(tap, tc)
	herr := conn.HandshakeContext(dctx)
	var rej *tls.ECHRejectionError
	switch {
	case herr == nil:
		cs := conn.ConnectionState()
		res.ECHAccepted = cs.ECHAccepted
		_, _ = conn.Write([]byte("GET /health HTTP/1.1\r\nHost: " + pki.LabSecretName + "\r\nConnection: close\r\n\r\n"))
		buf := make([]byte, 512)
		_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		_, _ = conn.Read(buf)
		conn.Close()
	case errors.As(herr, &rej):
		res.States = append(res.States, "rejected")
		if len(rej.RetryConfigList) > 0 {
			res.States = append(res.States, "retry_config_received")
		}
		raw.Close()
	default:
		res.States = append(res.States, "connection_failed")
		raw.Close()
		return res, herr
	}
	time.Sleep(20 * time.Millisecond)
	l.mu.Lock()
	serverSNI, serverECH := l.lastSNI, l.lastECH
	l.mu.Unlock()
	if serverSNI != "" {
		res.ServerSawSNI = &serverSNI
	}
	for _, r := range tlswire.Records(tap.Snapshot()) {
		dir, src, dst := model.DirS2C, "server", "client"
		if r.Out {
			dir, src, dst = model.DirC2S, "client", "server"
		}
		typ := tlswire.ContentTypeName(r.Type)
		if len(r.Messages) > 0 {
			typ = strings.Join(r.Messages, "+")
		} else if r.Encrypted {
			typ = "encrypted_record"
		}
		size := int64(r.Length + 5)
		d := map[string]any{}
		if r.Hello != nil {
			d["hello"] = r.Hello
			if r.Hello.Kind == "client_hello" {
				res.ClientHello = r.Hello
				if r.Hello.SNI != "" {
					res.OuterSNI = model.S(r.Hello.SNI)
				}
				res.ECHOffered = r.Hello.HasECH && r.Hello.ECHType == "outer"
			}
		}
		events = append(events, model.ProtocolEvent{Protocol: "tls", Type: typ, T: float64(r.At.Sub(base).Microseconds()) / 1000,
			Direction: dir, Src: src, Dst: dst, Size: &size, Frames: r.Messages, Evidence: model.EvidenceObserved,
			Confidence: model.ConfidenceHigh, Visibility: "passive", Detail: d})
	}
	if useECH {
		if res.ECHOffered {
			res.States = append(res.States, "offered")
		}
		if res.ECHAccepted && serverECH {
			res.States = append(res.States, "accepted")
			res.InnerSNI = model.S(pki.LabSecretName)
		} else if herr == nil {
			res.States = append(res.States, "rejected")
		}
	} else {
		res.States = append(res.States, "not_offered")
	}
	for i := range events {
		events[i].ID = fmt.Sprintf("e%d", i)
	}
	res.Events = events
	res.Observations = observations(res)
	res.Limitations = []string{
		"Single-host laboratory: the observer view is derived from bytes captured at the client socket and the lab DNS server, not from a separate tap device.",
		"ECH protects the inner ClientHello (including the intended server name); it does not hide IP addresses, ports, timing, packet sizes or traffic volume.",
		"Encrypted DNS hides queries from on-path observers but the selected resolver still sees every query.",
		"Results apply to the ProtocolX lab client and server (Go crypto/tls); other implementations may behave differently.",
	}
	return res, nil
}

func wireName(fqdn string) []byte {
	var b []byte
	for _, l := range strings.Split(strings.TrimSuffix(fqdn, "."), ".") {
		b = append(b, byte(len(l)))
		b = append(b, l...)
	}
	return b
}

func observations(r *Result) []Observation {
	v := func(s string) *string { return &s }
	o := []Observation{
		{Field: "Destination IP address", Visibility: "visible", Value: v("127.0.0.1 (lab)"), Explanation: "IP headers are never encrypted by TLS or ECH."},
		{Field: "Source IP address", Visibility: "visible", Value: v("127.0.0.1 (lab)"), Explanation: "Required for routing replies."},
		{Field: "Destination port", Visibility: "visible", Value: v("TCP 443-equivalent lab port"), Explanation: "Transport headers are not encrypted."},
	}
	if r.OuterSNI != nil {
		o = append(o, Observation{Field: "Outer server name (SNI)", Visibility: "visible", Value: r.OuterSNI,
			Explanation: "Read directly from the plaintext ClientHello captured on the wire."})
	}
	if r.ECHAccepted {
		o = append(o, Observation{Field: "Intended hostname", Visibility: "encrypted", Value: nil,
			Explanation: "Carried only in the encrypted inner ClientHello; the server confirmed ECH acceptance."})
	} else {
		o = append(o, Observation{Field: "Intended hostname", Visibility: "visible", Value: r.OuterSNI,
			Explanation: "Without accepted ECH the real server name is sent in plaintext SNI."})
	}
	switch {
	case r.DNSTransport == "plain" && r.DNSQueryVisible:
		o = append(o, Observation{Field: "DNS queries", Visibility: "visible", Value: v(pki.LabSecretName),
			Explanation: "The query name was found in plaintext in the UDP payload received by the lab resolver."})
	case r.DNSTransport == "plain":
		o = append(o, Observation{Field: "DNS queries", Visibility: "not_assessed", Explanation: "Plain DNS was used but the query was not captured."})
	default:
		o = append(o, Observation{Field: "DNS queries", Visibility: "encrypted", Value: nil,
			Explanation: "Query carried inside " + strings.ToUpper(r.DNSTransport) + " (TLS). The resolver itself still sees the name."})
	}
	o = append(o,
		Observation{Field: "Packet sizes", Visibility: "visible", Explanation: "Record lengths are in plaintext record headers; ECH padding reduces but does not remove size signals."},
		Observation{Field: "Packet timing", Visibility: "visible", Explanation: "Arrival times are always observable."},
		Observation{Field: "Traffic volume", Visibility: "visible", Explanation: "Total bytes transferred can be measured by any on-path observer."},
		Observation{Field: "TLS version indicators", Visibility: "visible", Explanation: "supported_versions in the (outer) ClientHello and ServerHello are plaintext."},
	)
	if r.ClientHello != nil {
		o = append(o, Observation{Field: "Observable handshake information", Visibility: "visible",
			Value:       v(fmt.Sprintf("ALPN %v, groups %v, ECH extension %v", r.ClientHello.ALPN, r.ClientHello.Groups, r.ClientHello.HasECH)),
			Explanation: "Outer ClientHello fields. With ECH, the inner ALPN and other inner fields are encrypted."})
	}
	o = append(o,
		Observation{Field: "Server certificate", Visibility: "encrypted", Explanation: "In TLS 1.3 the Certificate message is encrypted."},
		Observation{Field: "Encrypted application content", Visibility: "encrypted", Explanation: "HTTP requests and responses are inside TLS application_data records."},
		Observation{Field: "Visited site (inference)", Visibility: "inferable", Explanation: "Destination IP, timing and volume can still allow inference, especially for sites with dedicated IPs."},
	)
	return o
}
