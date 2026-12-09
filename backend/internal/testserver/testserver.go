// Package testserver implements the controlled ProtocolX protocol endpoint:
// HTTP/1.1 and HTTP/2 over TLS/TCP and HTTP/3 over QUIC/UDP on the same port,
// all served by one deterministic handler so protocol comparisons are fair.
package testserver

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/quic-go/quic-go"
	"github.com/quic-go/quic-go/http3"

	"protocolx/internal/qlogx"
)

const MaxPayload = 50 << 20

// Options configure a test server.
type Options struct {
	Addr     string // e.g. "127.0.0.1:0" or ":8443"
	Cert     tls.Certificate
	ECHKeys  []tls.EncryptedClientHelloKey
	Qlog     *qlogx.Collector // optional server-side qlog
	QUICConf *quic.Config     // optional overrides
	// OnTLS is called with every completed TLS/QUIC handshake (server telemetry).
	OnTLS func(proto string, cs tls.ConnectionState)
	// WrapConn wraps each accepted TCP connection before TLS (server telemetry taps).
	WrapConn func(net.Conn) net.Conn
}

type wrapListener struct {
	net.Listener
	wrap func(net.Conn) net.Conn
}

func (w wrapListener) Accept() (net.Conn, error) {
	c, err := w.Listener.Accept()
	if err != nil {
		return nil, err
	}
	return w.wrap(c), nil
}

// Server is a running test endpoint.
type Server struct {
	Port    int
	TCPAddr string
	tcpSrv  *http.Server
	h3Srv   *http3.Server
	udp     net.PacketConn
	tcpLn   net.Listener
	wg      sync.WaitGroup
}

// Handler is the deterministic application handler shared by all protocols.
func Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
	mux.HandleFunc("/echo-proto", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write([]byte(r.Proto))
	})
	mux.HandleFunc("/payload", func(w http.ResponseWriter, r *http.Request) {
		n, err := strconv.Atoi(r.URL.Query().Get("bytes"))
		if err != nil || n < 0 || n > MaxPayload {
			http.Error(w, "bytes must be 0..52428800", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Length", strconv.Itoa(n))
		writePattern(w, n)
	})
	return mux
}

var pattern = func() []byte {
	b := make([]byte, 32<<10)
	for i := range b {
		b[i] = byte('a' + i%26)
	}
	return b
}()

func writePattern(w http.ResponseWriter, n int) {
	for n > 0 {
		c := min(n, len(pattern))
		if _, err := w.Write(pattern[:c]); err != nil {
			return
		}
		n -= c
	}
}

// Start launches the server and returns once both listeners are bound.
func Start(o Options) (*Server, error) {
	if o.Addr == "" {
		o.Addr = "127.0.0.1:0"
	}
	tlsConf := &tls.Config{
		Certificates:             []tls.Certificate{o.Cert},
		MinVersion:               tls.VersionTLS12, // TLS 1.2 is accepted so the visualiser can compare handshakes
		NextProtos:               []string{"h2", "http/1.1"},
		EncryptedClientHelloKeys: o.ECHKeys,
	}
	if o.OnTLS != nil {
		tlsConf.VerifyConnection = func(cs tls.ConnectionState) error {
			proto := cs.NegotiatedProtocol
			if proto == "" {
				proto = "http/1.1"
			}
			o.OnTLS(proto, cs)
			return nil
		}
	}
	var (
		ln  net.Listener
		udp net.PacketConn
		err error
	)
	// Bind TCP and UDP on the same port; retry when an ephemeral port is taken on UDP.
	for attempt := 0; attempt < 10; attempt++ {
		ln, err = net.Listen("tcp", o.Addr)
		if err != nil {
			return nil, err
		}
		udp, err = net.ListenPacket("udp", ln.Addr().String())
		if err == nil {
			break
		}
		ln.Close()
	}
	if err != nil {
		return nil, fmt.Errorf("bind udp: %w", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	h := Handler()
	qc := o.QUICConf
	if qc == nil {
		qc = &quic.Config{}
	}
	qc = qc.Clone()
	if o.Qlog != nil {
		qc.Tracer = o.Qlog.Tracer()
	}
	h3tls := tlsConf.Clone()
	h3tls.NextProtos = []string{http3.NextProtoH3}
	h3tls.MinVersion = tls.VersionTLS13
	h3 := &http3.Server{Handler: h, TLSConfig: http3.ConfigureTLSConfig(h3tls), QUICConfig: qc}
	altSvc := fmt.Sprintf(`h3=":%d"; ma=3600`, port)
	tcp := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Alt-Svc", altSvc)
			h.ServeHTTP(w, r)
		}),
		TLSConfig:         tlsConf,
		ReadHeaderTimeout: 10 * time.Second,
		Protocols:         protocols(),
	}
	s := &Server{Port: port, TCPAddr: ln.Addr().String(), tcpSrv: tcp, h3Srv: h3, udp: udp, tcpLn: ln}
	s.wg.Add(2)
	var inner net.Listener = ln
	if o.WrapConn != nil {
		inner = wrapListener{Listener: ln, wrap: o.WrapConn}
	}
	go func() { defer s.wg.Done(); _ = tcp.Serve(tls.NewListener(inner, tlsConf)) }()
	go func() { defer s.wg.Done(); _ = h3.Serve(udp) }()
	return s, nil
}

func protocols() *http.Protocols {
	p := new(http.Protocols)
	p.SetHTTP1(true)
	p.SetHTTP2(true)
	return p
}

// Close shuts the server down.
func (s *Server) Close() error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	err := errors.Join(s.tcpSrv.Shutdown(ctx), s.h3Srv.Close())
	s.udp.Close()
	s.wg.Wait()
	return err
}

// URL returns the base https URL using host (which must match the certificate).
func (s *Server) URL(host string) string { return fmt.Sprintf("https://%s:%d", host, s.Port) }
