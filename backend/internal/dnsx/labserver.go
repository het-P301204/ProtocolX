package dnsx

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/miekg/dns"
)

// LabServer is a controlled authoritative DNS server for the reserved lab zone.
// It serves A and HTTPS records (optionally with an ECH configuration) over
// plain UDP, DoT and DoH, and records the raw query bytes each transport
// received so the ECH lab can show what a network observer could read.
type LabServer struct {
	Zone     map[string]net.IP // fqdn → address
	ECHList  []byte            // ECHConfigList advertised in HTTPS records
	UDPAddr  string
	DoTAddr  string
	DoHURL   string
	udp      *dns.Server
	dot      *dns.Server
	doh      *http.Server
	mu       sync.Mutex
	Observed []Observed // guarded by mu; use Reset and Snapshot
}

// Observed is what the server received on the wire for one query.
type Observed struct {
	Transport string
	Wire      []byte // bytes on the wire as an observer would see them (TLS-encrypted for DoT/DoH)
	QName     string
}

func (s *LabServer) handle(w dns.ResponseWriter, r *dns.Msg) {
	m := new(dns.Msg)
	m.SetReply(r)
	m.Authoritative = true
	for _, q := range r.Question {
		ip, ok := s.Zone[strings.ToLower(q.Name)]
		if !ok {
			m.Rcode = dns.RcodeNameError
			continue
		}
		hdr := dns.RR_Header{Name: q.Name, Class: dns.ClassINET, Ttl: 60}
		switch q.Qtype {
		case dns.TypeA:
			hdr.Rrtype = dns.TypeA
			m.Answer = append(m.Answer, &dns.A{Hdr: hdr, A: ip.To4()})
		case dns.TypeHTTPS:
			hdr.Rrtype = dns.TypeHTTPS
			rr := &dns.HTTPS{SVCB: dns.SVCB{Hdr: hdr, Priority: 1, Target: "."}}
			rr.Value = append(rr.Value, &dns.SVCBAlpn{Alpn: []string{"h3", "h2"}})
			if len(s.ECHList) > 0 {
				rr.Value = append(rr.Value, &dns.SVCBECHConfig{ECH: s.ECHList})
			}
			m.Answer = append(m.Answer, rr)
		}
	}
	_ = w.WriteMsg(m)
}

// StartLabServer starts UDP, DoT and DoH listeners on 127.0.0.1.
func StartLabServer(zone map[string]net.IP, echList []byte, cert tls.Certificate) (*LabServer, error) {
	s := &LabServer{Zone: map[string]net.IP{}, ECHList: echList}
	for k, v := range zone {
		s.Zone[dns.Fqdn(strings.ToLower(k))] = v
	}
	handler := dns.HandlerFunc(func(w dns.ResponseWriter, r *dns.Msg) {
		tr := "udp"
		if _, ok := w.LocalAddr().(*net.TCPAddr); ok {
			tr = "dot"
		}
		if len(r.Question) > 0 {
			wire, _ := r.Pack()
			s.record(Observed{Transport: tr, Wire: wire, QName: r.Question[0].Name})
		}
		s.handle(w, r)
	})
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	s.UDPAddr = pc.LocalAddr().String()
	s.udp = &dns.Server{PacketConn: pc, Handler: handler}
	tlsConf := &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}
	ln, err := tls.Listen("tcp", "127.0.0.1:0", tlsConf)
	if err != nil {
		pc.Close()
		return nil, err
	}
	s.DoTAddr = ln.Addr().String()
	s.dot = &dns.Server{Listener: ln, Net: "tcp-tls", Handler: handler}
	hl, err := tls.Listen("tcp", "127.0.0.1:0", tlsConf)
	if err != nil {
		pc.Close()
		ln.Close()
		return nil, err
	}
	s.DoHURL = "https://" + hl.Addr().String() + "/dns-query"
	s.doh = &http.Server{ReadHeaderTimeout: 5 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/dns-message" {
			http.Error(w, "unsupported", http.StatusUnsupportedMediaType)
			return
		}
		body, err := io.ReadAll(io.LimitReader(r.Body, 65535))
		if err != nil {
			return
		}
		q := new(dns.Msg)
		if err := q.Unpack(body); err != nil {
			http.Error(w, "bad message", http.StatusBadRequest)
			return
		}
		if len(q.Question) > 0 {
			s.record(Observed{Transport: "doh", Wire: body, QName: q.Question[0].Name})
		}
		rw := &dohWriter{}
		s.handle(rw, q)
		out, _ := rw.msg.Pack()
		w.Header().Set("Content-Type", "application/dns-message")
		_, _ = w.Write(out)
	})}
	go func() { _ = s.udp.ActivateAndServe() }()
	go func() { _ = s.dot.ActivateAndServe() }()
	go func() { _ = s.doh.Serve(hl) }()
	return s, nil
}

func (s *LabServer) record(o Observed) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.Observed) < 1000 {
		s.Observed = append(s.Observed, o)
	}
}

// Reset clears the observations recorded so far.
func (s *LabServer) Reset() {
	s.mu.Lock()
	s.Observed = nil
	s.mu.Unlock()
}

// Snapshot returns a copy of the observations recorded so far.
func (s *LabServer) Snapshot() []Observed {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Observed(nil), s.Observed...)
}

// Close stops all listeners.
func (s *LabServer) Close() {
	_ = s.udp.Shutdown()
	_ = s.dot.Shutdown()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_ = s.doh.Shutdown(ctx)
}

// Resolver returns an approved-resolver entry pointing at this lab server.
// The lab certificate carries a 127.0.0.1 IP SAN, so DoT/DoH verify normally.
func (s *LabServer) Resolver(pool *x509.CertPool) Resolver {
	return Resolver{ID: "lab", Name: "ProtocolX lab resolver", UDP: s.UDPAddr, DoT: s.DoTAddr, DoH: s.DoHURL, RootCAs: pool, Lab: true}
}

type dohWriter struct{ msg *dns.Msg }

func (d *dohWriter) LocalAddr() net.Addr       { return &net.TCPAddr{} }
func (d *dohWriter) RemoteAddr() net.Addr      { return &net.TCPAddr{} }
func (d *dohWriter) WriteMsg(m *dns.Msg) error { d.msg = m; return nil }
func (d *dohWriter) Write(b []byte) (int, error) {
	m := new(dns.Msg)
	if err := m.Unpack(b); err != nil {
		return 0, err
	}
	d.msg = m
	return len(b), nil
}
func (d *dohWriter) Close() error        { return nil }
func (d *dohWriter) TsigStatus() error   { return nil }
func (d *dohWriter) TsigTimersOnly(bool) {}
func (d *dohWriter) Hijack()             {}
func (d *dohWriter) Network() string     { return "tcp" }
