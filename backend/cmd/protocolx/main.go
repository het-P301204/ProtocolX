// Command protocolx is the ProtocolX command-line client.
//
//	protocolx scan https://example.com            low-impact public assessment (SSRF-guarded)
//	protocolx bench --target URL --protocol h3 ... measure h1/h2/h3 against a controlled endpoint
//	protocolx handshake --target URL --mode h3    capture a handshake timeline
//	protocolx migrate --target URL --mode quic    QUIC connection migration (or TCP comparison)
//	protocolx ech [--mode ech]                    run the local ECH privacy lab
//	protocolx version
//
// With --jsonl every result is written as one JSON object per line with a
// "type" field; this is the contract the lab worker consumes (docs/LAB.md).
package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"sync"
	"syscall"
	"time"

	"protocolx/internal/api"
	"protocolx/internal/echlab"
	"protocolx/internal/handshake"
	"protocolx/internal/migrate"
	"protocolx/internal/netsafe"
	"protocolx/internal/pki"
	"protocolx/internal/probe"
	"protocolx/internal/scanner"
	"protocolx/internal/stats"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var err error
	switch os.Args[1] {
	case "scan":
		err = cmdScan(ctx, os.Args[2:])
	case "bench":
		err = cmdBench(ctx, os.Args[2:])
	case "handshake":
		err = cmdHandshake(ctx, os.Args[2:])
	case "migrate":
		err = cmdMigrate(ctx, os.Args[2:])
	case "ech":
		err = cmdECH(ctx, os.Args[2:])
	case "version", "--version":
		fmt.Println("protocolx", api.Version)
	case "help", "-h", "--help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n", os.Args[1])
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, `usage: protocolx <command> [flags]

commands:
  scan URL        low-impact TLS/HTTP/QUIC/DNS/ECH/PQ assessment of a public HTTPS site
  bench           benchmark h1/h2/h3 against a controlled (loopback or private) endpoint
  handshake       capture a handshake timeline (modes: tcp-tls12 tcp-tls13 h2-tls13 h3 tls13-resumed h3-resumed pq-hybrid classical)
  migrate         QUIC connection migration between two local addresses (--mode quic|tcp)
  ech             run the local ECH privacy lab (modes: conventional ech encrypted-dns ech-encrypted-dns)
  version         print the version

run "protocolx <command> -h" for flags`)
}

// out writes JSONL or indented JSON.
type out struct {
	jsonl bool
	mu    sync.Mutex
	enc   *json.Encoder
}

func newOut(jsonl bool) *out {
	e := json.NewEncoder(os.Stdout)
	if !jsonl {
		e.SetIndent("", "  ")
	}
	return &out{jsonl: jsonl, enc: e}
}

func (o *out) line(typ string, fields map[string]any) {
	if !o.jsonl {
		return
	}
	fields["type"] = typ
	o.mu.Lock()
	defer o.mu.Unlock()
	_ = o.enc.Encode(fields)
}

func (o *out) result(typ, key string, v any) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.jsonl {
		_ = o.enc.Encode(map[string]any{"type": typ, key: v})
		return
	}
	_ = o.enc.Encode(v)
}

// common flags for commands that talk to a controlled endpoint.
type endpoint struct {
	target     string
	caFile     string
	serverName string
	jsonl      bool
}

func (e *endpoint) register(fs *flag.FlagSet) {
	fs.StringVar(&e.target, "target", "", "base URL of the controlled endpoint, e.g. https://10.77.2.2:8443")
	fs.StringVar(&e.caFile, "ca", "", "PEM CA certificate that signed the endpoint (lab CA); empty uses the system roots")
	fs.StringVar(&e.serverName, "server-name", "", "TLS server name (SNI) if it differs from the target host")
	fs.BoolVar(&e.jsonl, "jsonl", false, "emit JSON lines")
}

func (e *endpoint) parse() (*url.URL, *x509.CertPool, string, error) {
	if e.target == "" {
		return nil, nil, "", errors.New("--target is required")
	}
	u, err := url.Parse(e.target)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return nil, nil, "", errors.New("--target must be an https:// URL")
	}
	var pool *x509.CertPool
	if e.caFile != "" {
		if pool, err = pki.LoadPool(e.caFile); err != nil {
			return nil, nil, "", fmt.Errorf("--ca: %w", err)
		}
	}
	sn := e.serverName
	if sn == "" {
		sn = u.Hostname()
	}
	return u, pool, sn, nil
}

func hostPort(u *url.URL) string {
	if u.Port() != "" {
		return u.Host
	}
	return net.JoinHostPort(u.Hostname(), "443")
}

// controlled ensures the endpoint is loopback or private address space, so
// the benchmark client cannot be pointed at public websites.
func controlled(ctx context.Context, host string) error {
	var addrs []netip.Addr
	if a, err := netip.ParseAddr(host); err == nil {
		addrs = []netip.Addr{a}
	} else {
		ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
		if err != nil {
			return fmt.Errorf("resolve %s: %w", host, err)
		}
		addrs = ips
	}
	for _, a := range addrs {
		if netsafe.IsPublic(a.Unmap()) {
			return fmt.Errorf("%s resolves to public address %s: benchmarks are restricted to controlled (loopback or private) endpoints", host, a)
		}
	}
	return nil
}

// ---------------------------------------------------------------- scan

func cmdScan(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("scan", flag.ExitOnError)
	jsonl := fs.Bool("jsonl", false, "emit a single JSON line")
	_ = fs.Parse(args)
	if fs.NArg() != 1 {
		return errors.New("usage: protocolx scan https://host")
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	a, err := scanner.New(netsafe.NewGuard()).Scan(ctx, fs.Arg(0))
	if err != nil {
		return err
	}
	newOut(*jsonl).result("assessment", "assessment", a)
	return nil
}

// ---------------------------------------------------------------- bench

type benchSample struct {
	probe.Sample
	Warmup bool `json:"warmup,omitempty"`
}

func cmdBench(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("bench", flag.ExitOnError)
	var e endpoint
	e.register(fs)
	proto := fs.String("protocol", "h2", "h1 | h2 | h3")
	requests := fs.Int("requests", 20, "measured requests (max 1000)")
	conc := fs.Int("concurrency", 1, "concurrent requests (max 64)")
	payload := fs.Int("payload", 1024, "response payload bytes (max 50 MiB)")
	warmup := fs.Int("warmup", 2, "warm-up requests, not measured (max 50)")
	reuse := fs.Bool("reuse", false, "reuse connections between requests")
	_ = fs.Parse(args)
	u, pool, sn, err := e.parse()
	if err != nil {
		return err
	}
	switch *proto {
	case "h1", "h2", "h3":
	default:
		return errors.New("--protocol must be h1, h2 or h3")
	}
	if *requests < 1 || *requests > 1000 || *conc < 1 || *conc > 64 || *payload < 0 || *payload > 50<<20 || *warmup < 0 || *warmup > 50 {
		return errors.New("limits: requests 1–1000, concurrency 1–64, payload 0–50 MiB, warmup 0–50")
	}
	if err := controlled(ctx, u.Hostname()); err != nil {
		return err
	}
	c, err := probe.New(probe.Options{Protocol: *proto, RootCAs: pool, ServerName: sn, DialAddr: hostPort(u),
		Reuse: *reuse, Timeout: 30 * time.Second, StrictALPN: true})
	if err != nil {
		return err
	}
	defer c.Close()
	o := newOut(e.jsonl)
	target := fmt.Sprintf("https://%s/payload?bytes=%d", u.Host, *payload)
	start := time.Now()
	var mu sync.Mutex
	var measured []probe.Sample
	run := func(i int, warm bool) {
		s := c.Do(ctx, http.MethodGet, target, int64(*payload)+1024)
		s.I = i
		s.T = float64(time.Since(start).Microseconds())/1000 - zeroIfNil(s.TotalMs)
		if s.T < 0 {
			s.T = 0
		}
		b, _ := json.Marshal(benchSample{Sample: s, Warmup: warm})
		var m map[string]any
		_ = json.Unmarshal(b, &m)
		o.line("sample", m)
		if !warm {
			mu.Lock()
			measured = append(measured, s)
			mu.Unlock()
		}
	}
	for i := 0; i < *warmup && ctx.Err() == nil; i++ {
		run(i, true)
	}
	jobs := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < *conc; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				run(i, false)
			}
		}()
	}
	for i := 0; i < *requests && ctx.Err() == nil; i++ {
		jobs <- i
	}
	close(jobs)
	wg.Wait()

	sum := summarize(*proto, measured, time.Since(start))
	if e.jsonl {
		o.line("summary", sum)
	} else {
		o.result("summary", "summary", sum)
	}
	return ctx.Err()
}

func zeroIfNil(p *float64) float64 {
	if p == nil {
		return 0
	}
	return *p
}

func summarize(proto string, ss []probe.Sample, wall time.Duration) map[string]any {
	var conn, tl, ttfb, total []float64
	ok, failed, reused := 0, 0, 0
	var bytes int64
	neg := map[string]int{}
	for _, s := range ss {
		if !s.OK {
			failed++
			continue
		}
		ok++
		bytes += s.Bytes
		neg[s.Negotiated]++
		if s.Reused {
			reused++
		}
		for _, p := range []struct {
			v   *float64
			dst *[]float64
		}{{s.ConnectMs, &conn}, {s.TLSMs, &tl}, {s.TTFBMs, &ttfb}, {s.TotalMs, &total}} {
			if p.v != nil {
				*p.dst = append(*p.dst, *p.v)
			}
		}
	}
	m := map[string]any{"protocol": proto, "samples": len(ss), "success": ok, "failed": failed, "reusedConnections": reused,
		"bytes": bytes, "negotiated": neg, "connect": stats.Compute(conn), "tls": stats.Compute(tl),
		"ttfb": stats.Compute(ttfb), "total": stats.Compute(total), "wallMs": float64(wall.Microseconds()) / 1000}
	if ok > 0 && wall > 0 {
		m["requestsPerSec"] = float64(ok) / wall.Seconds()
		m["throughputBps"] = float64(bytes*8) / wall.Seconds()
	} else {
		m["requestsPerSec"], m["throughputBps"] = nil, nil
	}
	return m
}

// ---------------------------------------------------------------- handshake

func cmdHandshake(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("handshake", flag.ExitOnError)
	var e endpoint
	e.register(fs)
	mode := fs.String("mode", "tcp-tls13", "capture mode")
	_ = fs.Parse(args)
	u, pool, sn, err := e.parse()
	if err != nil {
		return err
	}
	if err := controlled(ctx, u.Hostname()); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	tgt := &handshake.Target{BaseURL: "https://" + u.Host, DialAddr: hostPort(u), ServerName: sn, RootCAs: pool}
	s, err := handshake.Capture(ctx, *mode, tgt)
	if err != nil {
		return err
	}
	s.Notes = append(s.Notes, "Client-side capture only: server-side TLS records and server qlog are not available to this process.")
	newOut(e.jsonl).result("session", "session", s)
	return nil
}

// ---------------------------------------------------------------- migrate

func cmdMigrate(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("migrate", flag.ExitOnError)
	var e endpoint
	e.register(fs)
	mode := fs.String("mode", "quic", "quic | tcp")
	localA := fs.String("local-a", "127.0.0.1", "local address for path A")
	localB := fs.String("local-b", "127.0.0.1", "local address for path B")
	switchAfter := fs.Int("switch-after-ms", 1000, "switch to path B after this many milliseconds")
	migPort := fs.Int("migrate-port", 0, "QUIC migration endpoint port (default: target port + 1)")
	_ = fs.Parse(args)
	u, pool, sn, err := e.parse()
	if err != nil {
		return err
	}
	if err := controlled(ctx, u.Hostname()); err != nil {
		return err
	}
	if *switchAfter < 100 || *switchAfter > 20000 {
		return errors.New("--switch-after-ms must be 100–20000")
	}
	o := newOut(e.jsonl)
	sw := time.Duration(*switchAfter) * time.Millisecond
	switch *mode {
	case "quic":
		port := *migPort
		if port == 0 {
			p, _ := strconv.Atoi(u.Port())
			if p == 0 {
				p = 443
			}
			port = p + 1
		}
		total := 3 * time.Second
		if sw*2 > total {
			total = sw * 2
		}
		o.line("log", map[string]any{"message": fmt.Sprintf("QUIC migration: path A %s → path B %s after %s", *localA, *localB, sw)})
		res, err := migrate.RunQUIC(ctx, migrate.Options{ServerAddr: net.JoinHostPort(u.Hostname(), strconv.Itoa(port)), ServerName: sn, RootCAs: pool,
			LocalA: net.JoinHostPort(*localA, "0"), LocalB: net.JoinHostPort(*localB, "0"), SwitchAfter: sw, TotalTime: total,
			OnSwitch: func() { o.line("log", map[string]any{"message": "switched to path B"}) }})
		if err != nil {
			return err
		}
		o.result("result", "result", res)
	case "tcp":
		res, err := tcpMigration(ctx, hostPort(u), &tls.Config{ServerName: sn, RootCAs: pool, MinVersion: tls.VersionTLS12, NextProtos: []string{"http/1.1"}}, *localA, *localB, sw)
		if err != nil {
			return err
		}
		o.result("result", "result", res)
	default:
		return errors.New("--mode must be quic or tcp")
	}
	return nil
}

// tcpMigration opens a TLS connection from path A, waits for the switch
// time, checks whether the connection still works, then measures how long a
// new connection from path B takes.
func tcpMigration(ctx context.Context, addr string, tc *tls.Config, localA, localB string, sw time.Duration) (*migrate.TCPComparison, error) {
	dA := &net.Dialer{Timeout: 5 * time.Second, LocalAddr: &net.TCPAddr{IP: net.ParseIP(localA)}}
	c, err := tls.DialWithDialer(dA, "tcp", addr, tc)
	if err != nil {
		return nil, fmt.Errorf("path A connection: %w", err)
	}
	defer c.Close()
	select {
	case <-time.After(sw + 300*time.Millisecond):
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	_ = c.SetDeadline(time.Now().Add(2 * time.Second))
	_, werr := io.WriteString(c, "GET /health HTTP/1.1\r\nHost: "+tc.ServerName+"\r\n\r\n")
	var rerr error
	if werr == nil {
		buf := make([]byte, 64)
		_, rerr = c.Read(buf)
	}
	if werr == nil && rerr == nil {
		return &migrate.TCPComparison{Survived: true, Note: "The original TCP connection still worked after the switch time; path A was not disabled (outside the lab nothing removes the original path)."}, nil
	}
	dB := &net.Dialer{Timeout: 5 * time.Second, LocalAddr: &net.TCPAddr{IP: net.ParseIP(localB)}}
	t0 := time.Now()
	c2, err := tls.DialWithDialer(dB, "tcp", addr, tc)
	if err != nil {
		return &migrate.TCPComparison{Survived: false, Note: "The original connection failed and a reconnect from path B failed: " + err.Error()}, nil
	}
	ms := float64(time.Since(t0).Microseconds()) / 1000
	c2.Close()
	return &migrate.TCPComparison{Survived: false, ReconnectMs: &ms,
		Note: "TCP connections are bound to their 4-tuple. After path A went down the original connection stopped working; reconnectMs is the time for a new TCP+TLS connection from path B (failure detection time is not included)."}, nil
}

// ---------------------------------------------------------------- ech

func cmdECH(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("ech", flag.ExitOnError)
	mode := fs.String("mode", "ech", "conventional | ech | encrypted-dns | ech-encrypted-dns")
	dnsT := fs.String("dns", "doh", "encrypted DNS transport: dot | doh")
	jsonl := fs.Bool("jsonl", false, "emit a single JSON line")
	_ = fs.Parse(args)
	b, err := pki.Generate()
	if err != nil {
		return err
	}
	l, err := echlab.New(b)
	if err != nil {
		return err
	}
	defer l.Close()
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	r, err := l.Run(ctx, *mode, *dnsT)
	if err != nil {
		return err
	}
	newOut(*jsonl).result("result", "result", r)
	return nil
}
