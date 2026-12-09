// Package wt runs the WebTransport laboratory endpoint (WebTransport over
// HTTP/3, quic-go/webtransport-go). It echoes bidirectional streams,
// unidirectional streams and datagrams so the browser can compare reliable and
// unreliable delivery. Browsers trust it through serverCertificateHashes,
// which requires the short-lived (<= 14 day) ECDSA lab certificate.
package wt

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"io"
	"net"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/quic-go/quic-go"
	"github.com/quic-go/quic-go/http3"
	"github.com/quic-go/webtransport-go"
)

// Server is a running WebTransport echo endpoint.
type Server struct {
	URL      string
	CertHash string // base64 SHA-256 of the leaf (for serverCertificateHashes)
	CertHex  []byte
	srv      *webtransport.Server
	pc       net.PacketConn
	Sessions atomic.Int64
}

// Start listens on addr (UDP). publicHost is what browsers use in the URL.
func Start(addr, publicHost string, cert tls.Certificate, allowedOrigins []string) (*Server, error) {
	pc, err := net.ListenPacket("udp", addr)
	if err != nil {
		return nil, err
	}
	_, port, _ := net.SplitHostPort(pc.LocalAddr().String())
	sum := sha256.Sum256(cert.Certificate[0])
	s := &Server{URL: "https://" + net.JoinHostPort(publicHost, port) + "/wt", CertHash: base64.StdEncoding.EncodeToString(sum[:]), CertHex: sum[:], pc: pc}
	h3 := &http3.Server{TLSConfig: http3.ConfigureTLSConfig(&tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS13}),
		QUICConfig: &quic.Config{EnableDatagrams: true, EnableStreamResetPartialDelivery: true, MaxIdleTimeout: 30 * time.Second}}
	webtransport.ConfigureHTTP3Server(h3)
	mux := http.NewServeMux()
	h3.Handler = mux
	allowed := map[string]bool{}
	for _, o := range allowedOrigins {
		allowed[o] = true
	}
	s.srv = &webtransport.Server{H3: h3, CheckOrigin: func(r *http.Request) bool {
		o := r.Header.Get("Origin")
		return o == "" || allowed[o] || len(allowed) == 0
	}}
	mux.HandleFunc("/wt", func(w http.ResponseWriter, r *http.Request) {
		sess, err := s.srv.Upgrade(w, r)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		s.Sessions.Add(1)
		go s.handle(sess)
	})
	go func() { _ = s.srv.Serve(pc) }()
	return s, nil
}

const maxMsg = 64 << 10

func (s *Server) handle(sess *webtransport.Session) {
	ctx, cancel := context.WithTimeout(sess.Context(), 10*time.Minute)
	defer cancel()
	go func() { // bidirectional echo
		for {
			st, err := sess.AcceptStream(ctx)
			if err != nil {
				return
			}
			go func() {
				defer st.Close()
				_, _ = io.Copy(st, io.LimitReader(st, maxMsg))
			}()
		}
	}()
	go func() { // unidirectional: echo back on a new server-initiated uni stream
		for {
			rs, err := sess.AcceptUniStream(ctx)
			if err != nil {
				return
			}
			go func() {
				b, err := io.ReadAll(io.LimitReader(rs, maxMsg))
				if err != nil {
					return
				}
				ss, err := sess.OpenUniStreamSync(ctx)
				if err != nil {
					return
				}
				_, _ = ss.Write(b)
				ss.Close()
			}()
		}
	}()
	for { // datagrams: echo (unreliable, may be dropped)
		d, err := sess.ReceiveDatagram(ctx)
		if err != nil {
			return
		}
		_ = sess.SendDatagram(d)
	}
}

// Close stops the server.
func (s *Server) Close() { _ = s.srv.Close(); s.pc.Close() }
