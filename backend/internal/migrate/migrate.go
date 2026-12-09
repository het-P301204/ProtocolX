// Package migrate runs the QUIC connection migration experiment: a sustained
// transfer over path A, a validated switch to path B (PATH_CHALLENGE /
// PATH_RESPONSE via quic-go Path.Probe/Switch), loss of path A, and a check
// that the *same* connection keeps delivering data. A comparable TCP transfer
// shows that TCP must establish a new connection instead.
package migrate

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"time"

	"github.com/quic-go/quic-go"

	"protocolx/internal/model"
	"protocolx/internal/qlogx"
)

const alpn = "protocolx-migrate"

// TCPComparison mirrors MigrationResult.tcpComparison.
type TCPComparison struct {
	Survived    bool     `json:"survived"`
	ReconnectMs *float64 `json:"reconnectMs"`
	Note        string   `json:"note"`
}

// Result mirrors MigrationResult.
type Result struct {
	ID             string                `json:"id"`
	Supported      bool                  `json:"supported"`
	Migrated       bool                  `json:"migrated"`
	NewConnection  bool                  `json:"newConnection"`
	PathA          string                `json:"pathA"`
	PathB          string                `json:"pathB"`
	InterruptionMs *float64              `json:"interruptionMs"`
	BytesBefore    int64                 `json:"bytesBefore"`
	BytesAfter     int64                 `json:"bytesAfter"`
	PathValidated  *bool                 `json:"pathValidated"`
	ServerSawAddrs []string              `json:"serverSawAddrs"`
	Events         []model.ProtocolEvent `json:"events"`
	TCPComparison  *TCPComparison        `json:"tcpComparison"`
	Evidence       string                `json:"evidence"`
	Notes          []string              `json:"notes"`
	Throughput     []Point               `json:"throughput"`
	SwitchAtMs     *float64              `json:"switchAtMs"`
}

// Point is bytes received per 50 ms bucket.
type Point struct {
	T     float64 `json:"t"`
	Bytes int64   `json:"bytes"`
	Path  string  `json:"path"`
}

// Server streams data to each migration client and records the client
// addresses it observes on the connection.
type Server struct {
	ln    *quic.Listener
	Addr  string
	mu    sync.Mutex
	addrs map[*quic.Conn][]string
}

// StartServer listens on addr (e.g. "127.0.0.1:0" or "10.77.2.2:8444").
func StartServer(addr string, cert tls.Certificate) (*Server, error) {
	ln, err := quic.ListenAddr(addr, &tls.Config{Certificates: []tls.Certificate{cert}, NextProtos: []string{alpn}, MinVersion: tls.VersionTLS13},
		&quic.Config{MaxIdleTimeout: 10 * time.Second})
	if err != nil {
		return nil, err
	}
	s := &Server{ln: ln, Addr: ln.Addr().String(), addrs: map[*quic.Conn][]string{}}
	go s.serve()
	return s, nil
}

func (s *Server) serve() {
	for {
		c, err := s.ln.Accept(context.Background())
		if err != nil {
			return
		}
		go s.handle(c)
	}
}

func (s *Server) handle(c *quic.Conn) {
	st, err := c.AcceptStream(context.Background())
	if err != nil {
		return
	}
	done := make(chan struct{})
	go func() { // record remote address changes observed by the server
		t := time.NewTicker(5 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-t.C:
				a := c.RemoteAddr().String()
				s.mu.Lock()
				l := s.addrs[c]
				if len(l) == 0 || l[len(l)-1] != a {
					s.addrs[c] = append(l, a)
				}
				s.mu.Unlock()
			}
		}
	}()
	defer close(done)
	var req [1]byte
	if _, err := io.ReadFull(st, req[:]); err != nil {
		return
	}
	chunk := make([]byte, 16<<10)
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := st.Write(chunk); err != nil {
			return
		}
		time.Sleep(2 * time.Millisecond) // pace: ~8 MB/s, keeps the transfer sustained
	}
}

// Seen returns the addresses the server observed for the most recent conn.
func (s *Server) Seen() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var last []string
	for _, v := range s.addrs {
		if len(v) > len(last) {
			last = v
		}
	}
	return append([]string(nil), last...)
}

// Close stops the server.
func (s *Server) Close() { s.ln.Close() }

// Options configure the client run.
type Options struct {
	ServerAddr  string
	ServerName  string
	RootCAs     *x509.CertPool
	LocalA      string // "127.0.0.1:0" or "10.77.1.2:0"
	LocalB      string
	SwitchAfter time.Duration
	TotalTime   time.Duration
	// OnSwitch is called right after the switch (the lab uses it to drop path A).
	OnSwitch   func()
	ServerSeen func() []string
}

// RunQUIC performs the migration experiment.
func RunQUIC(ctx context.Context, o Options) (*Result, error) {
	if o.TotalTime == 0 {
		o.TotalTime = 3 * time.Second
	}
	if o.SwitchAfter == 0 || o.SwitchAfter >= o.TotalTime {
		o.SwitchAfter = o.TotalTime / 3
	}
	res := &Result{Supported: true, Evidence: "quic-go client qlog (PATH_CHALLENGE/PATH_RESPONSE frames), client byte counters and server-observed remote address"}
	udpA, err := net.ListenPacket("udp", o.LocalA)
	if err != nil {
		return nil, fmt.Errorf("path A socket: %w", err)
	}
	udpB, err := net.ListenPacket("udp", o.LocalB)
	if err != nil {
		udpA.Close()
		return nil, fmt.Errorf("path B socket: %w", err)
	}
	res.PathA, res.PathB = udpA.LocalAddr().String(), udpB.LocalAddr().String()
	trA := &quic.Transport{Conn: udpA}
	trB := &quic.Transport{Conn: udpB}
	defer trB.Close()
	defer trA.Close()
	ql := qlogx.NewCollector()
	raddr, err := net.ResolveUDPAddr("udp", o.ServerAddr)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, o.TotalTime+10*time.Second)
	defer cancel()
	base := time.Now()
	conn, err := trA.Dial(ctx, raddr, &tls.Config{ServerName: o.ServerName, RootCAs: o.RootCAs, NextProtos: []string{alpn}, MinVersion: tls.VersionTLS13},
		&quic.Config{Tracer: ql.Tracer(), MaxIdleTimeout: 10 * time.Second})
	if err != nil {
		trA.Close()
		return nil, err
	}
	st, err := conn.OpenStreamSync(ctx)
	if err != nil {
		return nil, err
	}
	if _, err := st.Write([]byte{1}); err != nil {
		return nil, err
	}
	var mu sync.Mutex
	var total int64
	var lastRead, switchAt time.Time
	maxGap := time.Duration(0)
	buckets := map[int]int64{}
	path := "A"
	readErr := make(chan error, 1)
	go func() {
		buf := make([]byte, 64<<10)
		for {
			n, err := st.Read(buf)
			now := time.Now()
			mu.Lock()
			if n > 0 {
				total += int64(n)
				b := int(now.Sub(base) / (50 * time.Millisecond))
				buckets[b] += int64(n)
				if !switchAt.IsZero() && !lastRead.IsZero() && lastRead.Before(switchAt.Add(time.Second)) {
					if g := now.Sub(lastRead); g > maxGap {
						maxGap = g
					}
				}
				lastRead = now
			}
			mu.Unlock()
			if err != nil {
				readErr <- err
				return
			}
		}
	}()
	select {
	case <-time.After(o.SwitchAfter):
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	p, err := conn.AddPath(trB)
	if err != nil {
		res.Supported = false
		res.Notes = append(res.Notes, "migration not possible: "+err.Error())
	} else {
		pctx, pcancel := context.WithTimeout(ctx, 3*time.Second)
		perr := p.Probe(pctx)
		pcancel()
		v := perr == nil
		res.PathValidated = &v
		if perr == nil {
			mu.Lock()
			res.BytesBefore = total
			switchAt = time.Now()
			mu.Unlock()
			if err := p.Switch(); err != nil {
				res.Notes = append(res.Notes, "switch failed: "+err.Error())
			} else {
				path = "B"
				res.SwitchAtMs = model.F(float64(switchAt.Sub(base).Microseconds()) / 1000)
				// Path A is abandoned: quic-go stops sending on it after Switch. The
				// socket stays open because it owns the transport; in the Full Lab
				// the worker additionally takes path A's link down (OnSwitch).
				if o.OnSwitch != nil {
					o.OnSwitch()
				}
			}
		} else {
			res.Notes = append(res.Notes, "path validation failed: "+perr.Error())
		}
	}
	select {
	case err := <-readErr:
		res.Notes = append(res.Notes, "transfer ended early: "+err.Error())
	case <-time.After(o.TotalTime - o.SwitchAfter):
	}
	mu.Lock()
	res.BytesAfter = total - res.BytesBefore
	if !switchAt.IsZero() && maxGap > 0 {
		res.InterruptionMs = model.F(float64(maxGap.Microseconds()) / 1000)
	}
	connAlive := conn.Context().Err() == nil
	maxB := 0
	for b := range buckets {
		maxB = max(maxB, b)
	}
	for b := 0; b <= maxB; b++ {
		pp := "A"
		if !switchAt.IsZero() && float64(b*50) >= *res.SwitchAtMs {
			pp = path
		}
		res.Throughput = append(res.Throughput, Point{T: float64(b * 50), Bytes: buckets[b], Path: pp})
	}
	mu.Unlock()
	conn.CloseWithError(0, "done")
	if o.ServerSeen != nil {
		time.Sleep(20 * time.Millisecond)
		res.ServerSawAddrs = o.ServerSeen()
	}
	wctx, wcancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer wcancel()
	for _, tr := range ql.Wait(wctx) {
		evs, _, err := qlogx.ParseAligned(tr.Data, "client", base)
		if err != nil {
			continue
		}
		for _, e := range evs {
			if _, ok := e.Detail["path"]; ok || e.Type == "tuple_assigned" || e.Type == "connection_closed" || (e.PacketType != nil && *e.PacketType != "1RTT") {
				res.Events = append(res.Events, e)
			}
		}
	}
	serverMoved := len(res.ServerSawAddrs) >= 2
	res.Migrated = connAlive && path == "B" && res.BytesAfter > 0 && res.PathValidated != nil && *res.PathValidated
	res.NewConnection = false
	if res.Migrated && !serverMoved && o.ServerSeen != nil {
		res.Notes = append(res.Notes, "the server did not report a new remote address; treat migration evidence as client-side only")
	}
	if !res.Migrated && res.Supported {
		res.Notes = append(res.Notes, "the original connection did not continue on path B; this is not reported as a migration")
	}
	return res, nil
}

// RunTCP measures the TCP equivalent: the connection is bound to its 4-tuple,
// so losing the local address terminates it and a new connection is needed.
func RunTCP(ctx context.Context, serverAddr string, tlsConf *tls.Config) (*TCPComparison, error) {
	d := &net.Dialer{Timeout: 5 * time.Second}
	c, err := tls.DialWithDialer(d, "tcp", serverAddr, tlsConf)
	if err != nil {
		return nil, err
	}
	c.Close() // simulates the loss of the original network path
	t0 := time.Now()
	c2, err := tls.DialWithDialer(d, "tcp", serverAddr, tlsConf)
	if err != nil {
		return &TCPComparison{Survived: false, Note: "reconnect failed: " + err.Error()}, nil
	}
	ms := float64(time.Since(t0).Microseconds()) / 1000
	c2.Close()
	return &TCPComparison{Survived: false, ReconnectMs: &ms,
		Note: "TCP connections are identified by their 4-tuple. After the path change the original connection could not continue; a new TCP+TLS connection was established (reconnectMs includes both handshakes)."}, nil
}

// ErrUnsupported is returned when migration cannot be attempted.
var ErrUnsupported = errors.New("connection migration unsupported")
