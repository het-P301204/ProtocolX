// Package handshake captures real TCP+TLS and QUIC handshakes against the
// controlled test server and converts them into normalised ProtocolEvents.
//
// Evidence sources:
//   - TCP+TLS: record-layer bytes observed at the client and server sockets
//     (internal/tlswire) plus connect()/accept() timing. Both endpoints run in
//     one process, so all timestamps share one monotonic clock (the documented
//     common observation point). Individual TCP segments are not visible from
//     user space; packet-level evidence is added by the lab worker's pcap.
//   - QUIC: qlog traces from both quic-go endpoints, aligned on reference_time.
package handshake

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"protocolx/internal/model"
	"protocolx/internal/pki"
	"protocolx/internal/probe"
	"protocolx/internal/qlogx"
	"protocolx/internal/testserver"
	"protocolx/internal/tlswire"
)

// Modes supported by Capture.
var Modes = []string{"tcp-tls12", "tcp-tls13", "h2-tls13", "h3", "tls13-resumed", "h3-resumed", "pq-hybrid", "classical"}

// Summary mirrors HandshakeSession.summary.
type Summary struct {
	TotalMs               *float64 `json:"totalMs"`
	Flights               int      `json:"flights"`
	Packets               *int     `json:"packets"`
	Bytes                 *int64   `json:"bytes"`
	NegotiatedProtocol    *string  `json:"negotiatedProtocol"`
	TLSVersion            *string  `json:"tlsVersion"`
	Group                 *string  `json:"group"`
	CertAlgorithm         *string  `json:"certAlgorithm"`
	Resumed               bool     `json:"resumed"`
	TimeToFirstRequestMs  *float64 `json:"timeToFirstRequestMs"`
	TimeToFirstResponseMs *float64 `json:"timeToFirstResponseMs"`
	ObservationPoint      string   `json:"observationPoint"`
}

// Session mirrors HandshakeSession.
type Session struct {
	ID        string                `json:"id"`
	Mode      string                `json:"mode"`
	CreatedAt time.Time             `json:"createdAt"`
	Events    []model.ProtocolEvent `json:"events"`
	Summary   Summary               `json:"summary"`
	Sources   []model.Evidence      `json:"sources"`
	Notes     []string              `json:"notes"`
	Trace     map[string]any        `json:"-"` // raw traces for export
}

// Target is a running controlled endpoint.
type Target struct {
	BaseURL    string
	DialAddr   string
	ServerName string
	RootCAs    *x509.CertPool
	// ServerTaps, if set, returns server-side taps captured since it was armed.
	ServerTaps func() []*tlswire.Tap
	ServerQlog *qlogx.Collector
}

// Local starts an in-process instrumented test server on loopback and returns
// a Target plus a cleanup function. Used by the Core profile.
func Local(b *pki.Bundle) (*Target, func(), error) {
	var mu sync.Mutex
	var taps []*tlswire.Tap
	sq := qlogx.NewCollector()
	srv, err := testserver.Start(testserver.Options{Cert: b.Leaf, Qlog: sq, WrapConn: func(c net.Conn) net.Conn {
		t := tlswire.NewTap(c)
		mu.Lock()
		taps = append(taps, t)
		mu.Unlock()
		return t
	}})
	if err != nil {
		return nil, nil, err
	}
	t := &Target{BaseURL: srv.URL(pki.LabHost), DialAddr: srv.TCPAddr, ServerName: pki.LabHost, RootCAs: b.Pool,
		ServerQlog: sq, ServerTaps: func() []*tlswire.Tap {
			mu.Lock()
			defer mu.Unlock()
			out := taps
			taps = nil
			return out
		}}
	return t, func() { srv.Close() }, nil
}

// Capture runs one handshake of the given mode.
func Capture(ctx context.Context, mode string, tgt *Target) (*Session, error) {
	s := &Session{Mode: mode, CreatedAt: time.Now().UTC(), Trace: map[string]any{}}
	switch mode {
	case "h3", "h3-resumed":
		return s, captureQUIC(ctx, s, tgt, mode == "h3-resumed")
	case "tcp-tls12", "tcp-tls13", "h2-tls13", "tls13-resumed", "pq-hybrid", "classical":
		return s, captureTCP(ctx, s, tgt)
	}
	return nil, fmt.Errorf("unknown mode %q", mode)
}

func msSince(base, t time.Time) float64 { return float64(t.Sub(base).Nanoseconds()) / 1e6 }

func captureTCP(ctx context.Context, s *Session, tgt *Target) error {
	tc := &tls.Config{RootCAs: tgt.RootCAs, ServerName: tgt.ServerName, MinVersion: tls.VersionTLS12}
	alpn := "http/1.1"
	switch s.Mode {
	case "tcp-tls12":
		tc.MaxVersion = tls.VersionTLS12
	case "h2-tls13":
		alpn = "h2"
		tc.MinVersion = tls.VersionTLS13
	case "pq-hybrid":
		tc.MinVersion = tls.VersionTLS13
		tc.CurvePreferences = []tls.CurveID{tls.X25519MLKEM768}
	case "classical":
		tc.MinVersion = tls.VersionTLS13
		tc.CurvePreferences = []tls.CurveID{tls.X25519}
	default:
		tc.MinVersion = tls.VersionTLS13
	}
	tc.NextProtos = []string{alpn}
	if s.Mode == "tls13-resumed" {
		tc.ClientSessionCache = tls.NewLRUClientSessionCache(4)
		// priming connection: obtains a session ticket; not part of the capture
		if err := doTCP(ctx, tgt, tc, alpn, nil, nil); err != nil {
			return fmt.Errorf("priming connection: %w", err)
		}
		if tgt.ServerTaps != nil {
			tgt.ServerTaps()
		}
		s.Notes = append(s.Notes, "a priming connection obtained a TLS 1.3 session ticket; only the resumed connection is shown")
	}
	if tgt.ServerTaps != nil {
		tgt.ServerTaps() // discard taps from earlier activity
	}
	var connStart, connDone time.Time
	var tap *tlswire.Tap
	base := time.Now()
	var cs tls.ConnectionState
	var reqWrite, respRead time.Time
	err := doTCP(ctx, tgt, tc, alpn, func(c net.Conn, start, done time.Time) net.Conn {
		connStart, connDone = start, done
		tap = tlswire.NewTap(c)
		return tap
	}, func(st tls.ConnectionState, w, r time.Time) { cs, reqWrite, respRead = st, w, r })
	if err != nil {
		return err
	}
	ev := &builder{base: base}
	ev.add(model.ProtocolEvent{Protocol: "tcp", Type: "syn", T: msSince(base, connStart), Direction: model.DirC2S,
		Src: "client", Dst: "server", Evidence: model.EvidenceEndpoint, Confidence: model.ConfidenceMedium, Visibility: "client",
		Detail: map[string]any{"note": "connect() called; the kernel sends SYN"}})
	ev.add(model.ProtocolEvent{Protocol: "tcp", Type: "established", T: msSince(base, connDone), Direction: model.DirLocal,
		Src: "client", Evidence: model.EvidenceEndpoint, Confidence: model.ConfidenceMedium, Visibility: "client",
		Detail: map[string]any{"note": "connect() returned: SYN-ACK received and ACK sent (one round trip)"}})
	var serverTap *tlswire.Tap
	if tgt.ServerTaps != nil {
		if ts := tgt.ServerTaps(); len(ts) > 0 {
			serverTap = ts[len(ts)-1]
			ev.add(model.ProtocolEvent{Protocol: "tcp", Type: "accepted", T: msSince(base, serverTap.Accepted), Direction: model.DirLocal,
				Src: "server", Evidence: model.EvidenceEndpoint, Confidence: model.ConfidenceMedium, Visibility: "server",
				Detail: map[string]any{"note": "accept() returned on the server"}})
		}
	}
	var bytes int64
	flights, lastDir := 0, ""
	var hsDone time.Time
	clientRecs := tlswire.Records(tap.Snapshot())
	for _, r := range clientRecs {
		dir := model.DirS2C
		src, dst := "server", "client"
		if r.Out {
			dir, src, dst = model.DirC2S, "client", "server"
		}
		pe := recordEvent(r, base, dir, src, dst)
		ev.add(pe)
		if hsDone.IsZero() {
			bytes += int64(r.Length + 5)
			if dir != lastDir {
				flights++
				lastDir = dir
			}
		}
		if r.Out && r.Type == 23 && hsDone.IsZero() && !reqWrite.IsZero() && !r.At.Before(reqWrite.Add(-time.Millisecond)) {
			hsDone = r.At
		}
	}
	if serverTap != nil {
		for _, r := range tlswire.Records(serverTap.Snapshot()) {
			if !r.Out {
				continue // the server's view of inbound records duplicates the client's outbound ones
			}
			pe := recordEvent(r, base, model.DirS2C, "server", "client")
			pe.Type = "server_sent_" + pe.Type
			pe.Visibility = "server"
			pe.Evidence = model.EvidenceEndpoint
			ev.add(pe)
		}
		s.Sources = append(s.Sources, model.EvidenceEndpoint)
	}
	s.Events = ev.done()
	s.Sources = append(s.Sources, model.EvidenceObserved)
	sum := Summary{Flights: flights, Resumed: cs.DidResume, ObservationPoint: "client and server sockets in one process (shared monotonic clock)"}
	if !hsDone.IsZero() {
		sum.TotalMs = model.F(msSince(connStart, hsDone))
	}
	sum.Bytes = &bytes
	setTLSSummary(&sum, cs)
	if !reqWrite.IsZero() {
		sum.TimeToFirstRequestMs = model.F(msSince(connStart, reqWrite))
	}
	if !respRead.IsZero() {
		sum.TimeToFirstResponseMs = model.F(msSince(connStart, respRead))
	}
	s.Summary = sum
	s.Notes = append(s.Notes, "TCP segments are not observable from user space in the Core profile; packet counts are null. Run in the Full Lab profile for pcap evidence.",
		"Encrypted TLS records are shown as opaque; their contents are labelled only from endpoint knowledge.")
	return nil
}

func recordEvent(r tlswire.Record, base time.Time, dir, src, dst string) model.ProtocolEvent {
	typ := tlswire.ContentTypeName(r.Type)
	detail := map[string]any{"recordVersion": tlswire.VersionName(r.Version), "contentType": typ}
	if len(r.Messages) > 0 {
		typ = strings.Join(r.Messages, "+")
	} else if r.Encrypted {
		typ = "encrypted_record"
		detail["note"] = "opaque to a passive observer"
	}
	if r.Hello != nil {
		detail["hello"] = r.Hello
	}
	size := int64(r.Length + 5)
	return model.ProtocolEvent{Protocol: "tls", Type: typ, T: msSince(base, r.At), Direction: dir, Src: src, Dst: dst,
		Size: &size, Frames: r.Messages, Evidence: model.EvidenceObserved, Confidence: model.ConfidenceHigh,
		Visibility: "passive", Detail: detail}
}

func setTLSSummary(sum *Summary, cs tls.ConnectionState) {
	if cs.Version == 0 {
		return
	}
	sum.TLSVersion = model.S(tls.VersionName(cs.Version))
	if cs.NegotiatedProtocol != "" {
		sum.NegotiatedProtocol = model.S(cs.NegotiatedProtocol)
	}
	if cs.CurveID != 0 {
		sum.Group = model.S(cs.CurveID.String())
	}
	if len(cs.PeerCertificates) > 0 {
		sum.CertAlgorithm = model.S(cs.PeerCertificates[0].SignatureAlgorithm.String() + " / " + cs.PeerCertificates[0].PublicKeyAlgorithm.String())
	}
}

type wrapFn func(c net.Conn, start, done time.Time) net.Conn
type doneFn func(cs tls.ConnectionState, reqWrite, respRead time.Time)

func doTCP(ctx context.Context, tgt *Target, tc *tls.Config, alpn string, wrap wrapFn, done doneFn) error {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	var reqWrite, respRead time.Time
	var tconn *tls.Conn
	p := new(http.Protocols)
	if alpn == "h2" {
		p.SetHTTP2(true)
	} else {
		p.SetHTTP1(true)
	}
	tr := &http.Transport{Protocols: p, DisableKeepAlives: true, ForceAttemptHTTP2: alpn == "h2", TLSClientConfig: tc,
		DialTLSContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			start := time.Now()
			c, err := (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, "tcp", tgt.DialAddr)
			if err != nil {
				return nil, err
			}
			var nc net.Conn = c
			if wrap != nil {
				nc = wrap(c, start, time.Now())
			}
			tconn = tls.Client(nc, tc)
			if err := tconn.HandshakeContext(ctx); err != nil {
				c.Close()
				return nil, err
			}
			return tconn, nil
		}}
	defer tr.CloseIdleConnections()
	req, _ := http.NewRequestWithContext(ctx, "GET", tgt.BaseURL+"/payload?bytes=1024", nil)
	req = req.WithContext(withTrace(ctx, &reqWrite, &respRead))
	resp, err := tr.RoundTrip(req)
	if err != nil {
		return err
	}
	buf := make([]byte, 4096)
	for {
		if _, err := resp.Body.Read(buf); err != nil {
			break
		}
	}
	resp.Body.Close()
	if done != nil && tconn != nil {
		done(tconn.ConnectionState(), reqWrite, respRead)
	}
	return nil
}

func captureQUIC(ctx context.Context, s *Session, tgt *Target, resumed bool) error {
	cache := tls.NewLRUClientSessionCache(4)
	if resumed {
		c, err := probe.New(probe.Options{Protocol: "h3", RootCAs: tgt.RootCAs, ServerName: tgt.ServerName, DialAddr: tgt.DialAddr, SessionCache: cache})
		if err != nil {
			return err
		}
		ps := c.Do(ctx, "GET", tgt.BaseURL+"/payload?bytes=16", 1<<20)
		c.Close()
		if !ps.OK {
			return fmt.Errorf("priming connection failed: %s", ps.Error)
		}
		time.Sleep(50 * time.Millisecond) // let the session ticket arrive and the trace close
		s.Notes = append(s.Notes, "a priming QUIC connection obtained a session ticket; only the resumed connection is shown")
	}
	if tgt.ServerQlog != nil {
		tgt.ServerQlog.Wait(ctx) // flush earlier traces
	}
	cq := qlogx.NewCollector()
	sq := tgt.ServerQlog
	var sqBefore int
	if sq != nil {
		sqBefore = len(sq.Wait(ctx))
	}
	base := time.Now()
	c, err := probe.New(probe.Options{Protocol: "h3", RootCAs: tgt.RootCAs, ServerName: tgt.ServerName, DialAddr: tgt.DialAddr, Qlog: cq, SessionCache: cache})
	if err != nil {
		return err
	}
	smp := c.Do(ctx, "GET", tgt.BaseURL+"/payload?bytes=1024", 1<<20)
	c.Close()
	if !smp.OK {
		return fmt.Errorf("HTTP/3 request failed: %s", smp.Error)
	}
	wctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	ev := &builder{base: base}
	var sum qlogx.Summary
	for _, tr := range cq.Wait(wctx) {
		evs, su, err := qlogx.ParseAligned(tr.Data, "client", base)
		if err != nil {
			continue
		}
		sum = su
		for _, e := range evs {
			ev.add(e)
		}
		s.Trace["client.sqlog"] = string(tr.Data)
	}
	if sq != nil {
		all := sq.Wait(wctx)
		if len(all) > sqBefore {
			tr := all[len(all)-1]
			if evs, _, err := qlogx.ParseAligned(tr.Data, "server", base); err == nil {
				for _, e := range evs {
					if e.Type == "packet_received" {
						continue // server receipt is shown by the client-side send; keep server sends
					}
					ev.add(e)
				}
				s.Trace["server.sqlog"] = string(tr.Data)
			}
		}
	}
	s.Events = ev.done()
	s.Sources = []model.Evidence{model.EvidenceQlog}
	pk := int(sum.PacketsSent + sum.PacketsReceived)
	sumOut := Summary{Packets: &pk, Resumed: smp.TLS != nil && smp.TLS.DidResume, NegotiatedProtocol: model.S("h3"),
		ObservationPoint: "quic-go qlog at client and server, aligned on qlog reference_time (same host)"}
	var bytes int64
	flights, lastDir := 0, ""
	for _, e := range s.Events {
		if e.Visibility != "client" || (e.Type != "packet_sent" && e.Type != "packet_received") {
			continue
		}
		if e.Size != nil && (sum.HandshakeDoneMs == nil || e.T <= *sum.HandshakeDoneMs) {
			bytes += *e.Size
			if e.Direction != lastDir {
				flights++
				lastDir = e.Direction
			}
		}
	}
	sumOut.Bytes = &bytes
	sumOut.Flights = flights
	sumOut.TotalMs = smp.ConnectMs
	if smp.TLS != nil {
		setTLSSummary(&sumOut, *smp.TLS)
	}
	sumOut.TimeToFirstResponseMs = smp.TTFBMs
	if smp.ConnectMs != nil {
		sumOut.TimeToFirstRequestMs = smp.ConnectMs
		if smp.TTFBMs != nil {
			sumOut.TimeToFirstResponseMs = smp.TTFBMs
		}
	}
	s.Summary = sumOut
	s.Notes = append(s.Notes, "QUIC packet payloads are encrypted on the wire; frame details come from endpoint qlog, not passive observation.",
		"Long-header fields (packet type, version, connection IDs) are visible to a passive observer; frames are not.")
	return nil
}

type builder struct {
	base time.Time
	evs  []model.ProtocolEvent
}

func (b *builder) add(e model.ProtocolEvent) { b.evs = append(b.evs, e) }

func (b *builder) done() []model.ProtocolEvent {
	sort.SliceStable(b.evs, func(i, j int) bool { return b.evs[i].T < b.evs[j].T })
	for i := range b.evs {
		b.evs[i].ID = fmt.Sprintf("e%d", i)
		if b.evs[i].Frames == nil {
			b.evs[i].Frames = nil
		}
	}
	return b.evs
}
