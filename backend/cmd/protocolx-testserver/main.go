// Command protocolx-testserver runs the controlled ProtocolX endpoint: HTTP/1.1
// and HTTP/2 over TLS on TCP and HTTP/3 over QUIC on UDP, all on the same
// port, plus a QUIC migration endpoint (ALPN "protocolx-migrate") on port+1.
//
// It only serves fixed, deterministic routes (/health, /echo-proto,
// /payload?bytes=N). It prints a line containing "listening" when ready; the
// lab worker waits for that line.
//
//	protocolx-testserver --addr 10.77.2.2:8443 --cert leaf.pem --key leaf-key.pem [--qlog-dir DIR] [--ech-public-name NAME]
package main

import (
	"context"
	"crypto/tls"
	"encoding/base64"
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"

	"github.com/quic-go/quic-go"
	"github.com/quic-go/quic-go/qlogwriter"

	"protocolx/internal/ech"
	"protocolx/internal/migrate"
	"protocolx/internal/pki"
	"protocolx/internal/testserver"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8443", "listen address (TCP and UDP)")
	certFile := flag.String("cert", "", "PEM certificate (chain); empty generates an ephemeral lab certificate")
	keyFile := flag.String("key", "", "PEM private key")
	certDir := flag.String("cert-dir", "", "load or create a lab CA and leaf (ca.pem, leaf.pem, leaf-key.pem) in this directory; never installed in any trust store")
	qlogDir := flag.String("qlog-dir", "", "write one qlog JSON-SEQ file per QUIC connection into this directory")
	echName := flag.String("ech-public-name", "", "enable ECH with a freshly generated key; this is the outer (public) name")
	migrateAddr := flag.String("migrate-addr", "", "QUIC migration endpoint (default: same host, port+1; \"off\" disables)")
	flag.Parse()
	log.SetFlags(0)

	var cert tls.Certificate
	var err error
	if *certDir != "" {
		var b *pki.Bundle
		if b, err = pki.LoadOrCreate(*certDir); err == nil {
			cert = b.Leaf
			fmt.Printf("lab CA: %s\n", filepath.Join(*certDir, "ca.pem"))
		}
	} else {
		cert, err = loadCert(*certFile, *keyFile)
	}
	if err != nil {
		log.Fatalf("certificate: %v", err)
	}
	opts := testserver.Options{Addr: *addr, Cert: cert}
	if *qlogDir != "" {
		if err := os.MkdirAll(*qlogDir, 0o755); err != nil {
			log.Fatalf("qlog dir: %v", err)
		}
		opts.QUICConf = &quic.Config{Tracer: fileTracer(*qlogDir)}
	}
	if *echName != "" {
		ks, err := ech.Generate(1, *echName)
		if err != nil {
			log.Fatalf("ech: %v", err)
		}
		opts.ECHKeys = ks.ServerKeys()
		fmt.Printf("ech-config-list %s\n", base64.StdEncoding.EncodeToString(ks.ConfigList))
	}
	srv, err := testserver.Start(opts)
	if err != nil {
		log.Fatalf("start: %v", err)
	}
	defer srv.Close()

	var mig *migrate.Server
	if *migrateAddr != "off" {
		ma := *migrateAddr
		if ma == "" {
			host, _, _ := net.SplitHostPort(srv.TCPAddr)
			ma = net.JoinHostPort(host, strconv.Itoa(srv.Port+1))
		}
		if mig, err = migrate.StartServer(ma, cert); err != nil {
			log.Fatalf("migration endpoint: %v", err)
		}
		defer mig.Close()
	}
	if mig != nil {
		fmt.Printf("listening on %s (tcp h1/h2, udp h3); migration endpoint %s\n", srv.TCPAddr, mig.Addr)
	} else {
		fmt.Printf("listening on %s (tcp h1/h2, udp h3)\n", srv.TCPAddr)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	<-ctx.Done()
	fmt.Println("shutting down")
}

func loadCert(certFile, keyFile string) (tls.Certificate, error) {
	if certFile == "" && keyFile == "" {
		b, err := pki.Generate()
		if err != nil {
			return tls.Certificate{}, err
		}
		fmt.Fprintln(os.Stderr, "no --cert given: using an ephemeral lab certificate (clients need its CA; it is not written anywhere)")
		return b.Leaf, nil
	}
	return tls.LoadX509KeyPair(certFile, keyFile)
}

// fileTracer writes each connection's qlog to DIR/<odcid>_server.sqlog.
func fileTracer(dir string) func(context.Context, bool, quic.ConnectionID) qlogwriter.Trace {
	return func(_ context.Context, isClient bool, id quic.ConnectionID) qlogwriter.Trace {
		role := "server"
		if isClient {
			role = "client"
		}
		f, err := os.Create(filepath.Join(dir, fmt.Sprintf("%s_%s.sqlog", id, role)))
		if err != nil {
			log.Printf("qlog: %v", err)
			return nil
		}
		fs := qlogwriter.NewConnectionFileSeq(f, isClient, id)
		go fs.Run()
		return fs
	}
}
