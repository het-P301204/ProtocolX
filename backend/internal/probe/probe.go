// Package probe provides instrumented HTTP/1.1, HTTP/2 and HTTP/3 clients that
// record what was actually negotiated and how long each phase took.
//
// Timing methodology (identical for every protocol, monotonic clock):
//   - connectMs: TCP connect (h1/h2) or full QUIC handshake (h3, transport and
//     TLS are combined in QUIC and cannot be separated from the client side).
//   - tlsMs: TLS handshake over TCP (h1/h2); null for h3.
//   - ttfbMs: request start until response headers were received.
//   - totalMs: request start until the body was fully read.
package probe

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"sync"
	"time"

	"github.com/quic-go/quic-go"
	"github.com/quic-go/quic-go/http3"

	"protocolx/internal/model"
	"protocolx/internal/netsafe"
	"protocolx/internal/qlogx"
)

// Options configure a client.
type Options struct {
	Protocol      string // h1 | h2 | h3
	RootCAs       *x509.CertPool
	ServerName    string // SNI override (lab)
	DialAddr      string // host:port override (lab endpoints only)
	Guard         *netsafe.Guard
	Reuse         bool
	Timeout       time.Duration
	Qlog          *qlogx.Collector
	MaxTLSVersion uint16
	Curves        []tls.CurveID
	ECHConfigList []byte
	SessionCache  tls.ClientSessionCache
	StrictALPN    bool // offer only the requested protocol's ALPN
	QUICConf      *quic.Config
}

// Sample is one measured request.
type Sample struct {
	I          int                  `json:"i"`
	T          float64              `json:"t"`
	Protocol   string               `json:"protocol"`
	Negotiated string               `json:"negotiated"`
	OK         bool                 `json:"ok"`
	StatusCode int                  `json:"statusCode"`
	ConnectMs  *float64             `json:"connectMs"`
	TLSMs      *float64             `json:"tlsMs"`
	TTFBMs     *float64             `json:"ttfbMs"`
	TotalMs    *float64             `json:"totalMs"`
	Bytes      int64                `json:"bytes"`
	Reused     bool                 `json:"reused"`
	Error      string               `json:"error"`
	Header     http.Header          `json:"-"`
	TLS        *tls.ConnectionState `json:"-"`
	RemoteAddr string               `json:"-"`
}

// Client is an instrumented single-protocol HTTP client.
type Client struct {
	o     Options
	h12   *http.Transport
	h3    *http3.Transport
	start time.Time
}

type dialInfoKey struct{}

// dialInfo records whether this request's context triggered a QUIC dial.
type dialInfo struct {
	mu     sync.Mutex
	dialed bool
	ms     *float64
}

// New constructs a client.
func New(o Options) (*Client, error) {
	if o.Timeout == 0 {
		o.Timeout = 15 * time.Second
	}
	if o.DialAddr == "" && o.Guard == nil {
		return nil, errors.New("public targets require a netsafe guard")
	}
	c := &Client{o: o, start: time.Now()}
	tc := &tls.Config{RootCAs: o.RootCAs, ServerName: o.ServerName, MinVersion: tls.VersionTLS12,
		MaxVersion: o.MaxTLSVersion, CurvePreferences: o.Curves, EncryptedClientHelloConfigList: o.ECHConfigList,
		ClientSessionCache: o.SessionCache}
	if len(o.ECHConfigList) > 0 {
		tc.MinVersion = tls.VersionTLS13
	}
	switch o.Protocol {
	case "h1", "h2":
		dialer := &net.Dialer{Timeout: 8 * time.Second}
		dial := func(ctx context.Context, network, addr string) (net.Conn, error) {
			if o.DialAddr != "" {
				return dialer.DialContext(ctx, network, o.DialAddr)
			}
			return o.Guard.DialContext(ctx, network, addr)
		}
		p := new(http.Protocols)
		if o.Protocol == "h1" {
			tc.NextProtos = []string{"http/1.1"}
			p.SetHTTP1(true)
		} else {
			p.SetHTTP2(true)
			tc.NextProtos = []string{"h2"}
			if !o.StrictALPN {
				p.SetHTTP1(true)
				tc.NextProtos = []string{"h2", "http/1.1"}
			}
		}
		c.h12 = &http.Transport{DialContext: dial, TLSClientConfig: tc, Protocols: p, DisableKeepAlives: !o.Reuse,
			TLSHandshakeTimeout: 10 * time.Second, ResponseHeaderTimeout: o.Timeout, MaxIdleConnsPerHost: 64,
			DisableCompression: true, ForceAttemptHTTP2: o.Protocol == "h2"}
	case "h3":
		tc.NextProtos = []string{http3.NextProtoH3}
		tc.MinVersion = tls.VersionTLS13
		qc := o.QUICConf
		if qc == nil {
			qc = &quic.Config{HandshakeIdleTimeout: 8 * time.Second, MaxIdleTimeout: 20 * time.Second}
		}
		qc = qc.Clone()
		if o.Qlog != nil {
			qc.Tracer = o.Qlog.Tracer()
		}
		c.h3 = &http3.Transport{TLSClientConfig: tc, QUICConfig: qc, DisableCompression: true,
			Dial: func(ctx context.Context, addr string, tlsCfg *tls.Config, cfg *quic.Config) (*quic.Conn, error) {
				var udpAddr *net.UDPAddr
				var err error
				if o.DialAddr != "" {
					udpAddr, err = net.ResolveUDPAddr("udp", o.DialAddr)
				} else {
					host, port, _ := net.SplitHostPort(addr)
					udpAddr, err = o.Guard.UDPAddr(ctx, host, port)
				}
				if err != nil {
					return nil, err
				}
				t0 := time.Now()
				conn, err := quic.DialAddr(ctx, udpAddr.String(), tlsCfg, cfg)
				if err == nil {
					if di, ok := ctx.Value(dialInfoKey{}).(*dialInfo); ok {
						di.mu.Lock()
						di.dialed, di.ms = true, model.F(ms(time.Since(t0)))
						di.mu.Unlock()
					}
				}
				return conn, err
			}}
	default:
		return nil, fmt.Errorf("unknown protocol %q", o.Protocol)
	}
	return c, nil
}

func ms(d time.Duration) float64 { return float64(d.Nanoseconds()) / 1e6 }

// Do performs one bounded request and reads at most bodyLimit bytes.
func (c *Client) Do(ctx context.Context, method, url string, bodyLimit int64) Sample {
	s := Sample{Protocol: c.o.Protocol, T: ms(time.Since(c.start))}
	ctx, cancel := context.WithTimeout(ctx, c.o.Timeout)
	defer cancel()
	// net/http may run dial callbacks on a goroutine that outlives this
	// request (a dial it started can finish after it got another connection),
	// so trace state is locked and the timings are captured at GotConn: only
	// a dial that completed before the request received a fresh connection
	// is attributed to it.
	var tmu sync.Mutex
	var connStart, connDone, tlsStart, tlsDone time.Time
	var gotConn bool
	var connMs, tlsMs *float64
	reused := false
	if c.h12 != nil {
		ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
			ConnectStart:      func(string, string) { tmu.Lock(); connStart = time.Now(); tmu.Unlock() },
			ConnectDone:       func(string, string, error) { tmu.Lock(); connDone = time.Now(); tmu.Unlock() },
			TLSHandshakeStart: func() { tmu.Lock(); tlsStart = time.Now(); tmu.Unlock() },
			TLSHandshakeDone:  func(tls.ConnectionState, error) { tmu.Lock(); tlsDone = time.Now(); tmu.Unlock() },
			GotConn: func(i httptrace.GotConnInfo) {
				tmu.Lock()
				defer tmu.Unlock()
				if gotConn {
					return
				}
				gotConn, reused = true, i.Reused
				if i.Conn != nil {
					s.RemoteAddr = i.Conn.RemoteAddr().String()
				}
				if i.Reused {
					return
				}
				if !connStart.IsZero() && !connDone.IsZero() {
					connMs = model.F(ms(connDone.Sub(connStart)))
				}
				if !tlsStart.IsZero() && !tlsDone.IsZero() {
					tlsMs = model.F(ms(tlsDone.Sub(tlsStart)))
				}
			},
		})
	}
	di := &dialInfo{}
	ctx = context.WithValue(ctx, dialInfoKey{}, di)
	req, err := http.NewRequestWithContext(ctx, method, url, nil)
	if err != nil {
		s.Error = err.Error()
		return s
	}
	req.Header.Set("User-Agent", "ProtocolX/1 (+open-source protocol laboratory)")
	t0 := time.Now()
	var resp *http.Response
	if c.h12 != nil {
		resp, err = c.h12.RoundTrip(req)
	} else {
		resp, err = c.h3.RoundTripOpt(req, http3.RoundTripOpt{})
	}
	if err != nil {
		s.Error = err.Error()
		return s
	}
	s.TTFBMs = model.F(ms(time.Since(t0)))
	n, rerr := io.Copy(io.Discard, io.LimitReader(resp.Body, bodyLimit))
	resp.Body.Close()
	s.TotalMs = model.F(ms(time.Since(t0)))
	s.Bytes = n
	s.StatusCode = resp.StatusCode
	s.Negotiated = resp.Proto
	s.Header = resp.Header
	s.TLS = resp.TLS
	if c.h12 != nil {
		tmu.Lock()
		s.Reused, s.ConnectMs, s.TLSMs = reused, connMs, tlsMs
		tmu.Unlock()
	} else {
		di.mu.Lock()
		s.Reused = !di.dialed
		s.ConnectMs = di.ms
		di.mu.Unlock()
	}
	s.OK = rerr == nil && resp.StatusCode < 500 && NegotiatedMatches(c.o.Protocol, resp.Proto)
	if rerr != nil {
		s.Error = rerr.Error()
	} else if !NegotiatedMatches(c.o.Protocol, resp.Proto) {
		s.Error = fmt.Sprintf("requested %s but negotiated %s", c.o.Protocol, resp.Proto)
	}
	return s
}

// NegotiatedMatches reports whether the response protocol is the one requested.
func NegotiatedMatches(requested, proto string) bool {
	switch requested {
	case "h1":
		return proto == "HTTP/1.1" || proto == "HTTP/1.0"
	case "h2":
		return proto == "HTTP/2.0"
	case "h3":
		return proto == "HTTP/3.0"
	}
	return false
}

// Close releases idle connections.
func (c *Client) Close() {
	if c.h12 != nil {
		c.h12.CloseIdleConnections()
	}
	if c.h3 != nil {
		_ = c.h3.Close()
	}
}
