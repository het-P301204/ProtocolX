package ech

import (
	"crypto/tls"
	"errors"
	"net"
	"testing"

	"protocolx/internal/pki"
)

func TestGenerateParseRoundTrip(t *testing.T) {
	k, err := Generate(7, pki.LabPublicName)
	if err != nil {
		t.Fatal(err)
	}
	cfgs, err := ParseList(k.ConfigList)
	if err != nil || len(cfgs) != 1 {
		t.Fatalf("parse: %v %v", cfgs, err)
	}
	c := cfgs[0]
	if c.PublicName != pki.LabPublicName || c.ConfigID != 7 || !c.Supported || len(c.CipherSuites) != 2 {
		t.Fatalf("unexpected %+v", c)
	}
}

// TestRealECHHandshake proves real ECH negotiation through crypto/tls and that
// the client verifies ECH acceptance via ConnectionState.ECHAccepted.
func TestRealECHHandshake(t *testing.T) {
	b, err := pki.Generate()
	if err != nil {
		t.Fatal(err)
	}
	k, err := Generate(1, pki.LabPublicName)
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	sniSeen := make(chan string, 1)
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		srv := tls.Server(c, &tls.Config{
			Certificates:             []tls.Certificate{b.Leaf},
			EncryptedClientHelloKeys: k.ServerKeys(),
			MinVersion:               tls.VersionTLS13,
		})
		if err := srv.Handshake(); err == nil {
			sniSeen <- srv.ConnectionState().ServerName
		}
		srv.Close()
	}()
	c, err := tls.Dial("tcp", ln.Addr().String(), &tls.Config{
		ServerName: pki.LabSecretName, RootCAs: b.Pool, MinVersion: tls.VersionTLS13,
		EncryptedClientHelloConfigList: k.ConfigList,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if !c.ConnectionState().ECHAccepted {
		t.Fatal("ECH was not accepted")
	}
	if got := <-sniSeen; got != pki.LabSecretName {
		t.Fatalf("server saw inner SNI %q", got)
	}
}

func TestECHRejectionIsReported(t *testing.T) {
	b, _ := pki.Generate()
	served, _ := Generate(1, pki.LabPublicName)
	stale, _ := Generate(2, pki.LabPublicName) // client holds a config the server does not have
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	defer ln.Close()
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		srv := tls.Server(c, &tls.Config{Certificates: []tls.Certificate{b.Leaf}, EncryptedClientHelloKeys: served.ServerKeys()})
		_ = srv.Handshake()
		srv.Close()
	}()
	_, err := tls.Dial("tcp", ln.Addr().String(), &tls.Config{
		ServerName: pki.LabSecretName, RootCAs: b.Pool, EncryptedClientHelloConfigList: stale.ConfigList,
	})
	var rej *tls.ECHRejectionError
	if !errors.As(err, &rej) {
		t.Fatalf("expected ECHRejectionError, got %v", err)
	}
	if len(rej.RetryConfigList) == 0 {
		t.Fatal("server should send retry configs")
	}
}
