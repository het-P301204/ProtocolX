// Package pki manages the dedicated ProtocolX laboratory certificate authority.
// The CA is only ever trusted explicitly by ProtocolX clients via RootCAs; it is
// never installed into an operating system trust store.
package pki

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"time"
)

// LabHost is the reserved laboratory hostname (.test is reserved by RFC 2606).
const (
	LabHost       = "lab.protocolx.test"
	LabPublicName = "public.protocolx.test" // ECH client-facing (outer) name
	LabSecretName = "secret.protocolx.test" // ECH inner name protected by ECH
)

// Bundle is a CA plus a leaf certificate valid for the lab names.
type Bundle struct {
	CACert  *x509.Certificate
	CAPEM   []byte
	Leaf    tls.Certificate
	LeafPEM []byte
	KeyPEM  []byte
	Pool    *x509.CertPool
}

// LoadOrCreate loads ca.pem/leaf.pem/leaf-key.pem from dir or creates them.
func LoadOrCreate(dir string) (*Bundle, error) {
	if dir == "" {
		return Generate()
	}
	ca, leaf, key := filepath.Join(dir, "ca.pem"), filepath.Join(dir, "leaf.pem"), filepath.Join(dir, "leaf-key.pem")
	if b, err := load(ca, leaf, key); err == nil {
		return b, nil
	}
	b, err := Generate()
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	for p, data := range map[string][]byte{ca: b.CAPEM, leaf: b.LeafPEM, key: b.KeyPEM} {
		if err := os.WriteFile(p, data, 0o600); err != nil {
			return nil, err
		}
	}
	return b, nil
}

func load(caPath, leafPath, keyPath string) (*Bundle, error) {
	caPEM, err := os.ReadFile(caPath)
	if err != nil {
		return nil, err
	}
	leafPEM, err := os.ReadFile(leafPath)
	if err != nil {
		return nil, err
	}
	keyPEM, err := os.ReadFile(keyPath)
	if err != nil {
		return nil, err
	}
	pair, err := tls.X509KeyPair(leafPEM, keyPEM)
	if err != nil {
		return nil, err
	}
	blk, _ := pem.Decode(caPEM)
	if blk == nil {
		return nil, errors.New("bad ca pem")
	}
	caCert, err := x509.ParseCertificate(blk.Bytes)
	if err != nil {
		return nil, err
	}
	if time.Now().After(pair.Leaf.NotAfter.Add(-24 * time.Hour)) {
		return nil, errors.New("leaf expiring")
	}
	pool := x509.NewCertPool()
	pool.AddCert(caCert)
	return &Bundle{CACert: caCert, CAPEM: caPEM, Leaf: pair, LeafPEM: leafPEM, KeyPEM: keyPEM, Pool: pool}, nil
}

// Generate creates an in-memory CA and leaf. The leaf uses ECDSA P-256 and a
// 13-day validity so it is also usable for browser WebTransport
// serverCertificateHashes (which requires <= 14 days).
func Generate() (*Bundle, error) {
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	now := time.Now().Add(-time.Hour)
	caTmpl := &x509.Certificate{
		SerialNumber:          serial(),
		Subject:               pkix.Name{CommonName: "ProtocolX Laboratory CA (local, untrusted outside lab)", Organization: []string{"ProtocolX lab"}},
		NotBefore:             now,
		NotAfter:              now.Add(365 * 24 * time.Hour),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
		MaxPathLen:            0,
		MaxPathLenZero:        true,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, caTmpl, caTmpl, &caKey.PublicKey, caKey)
	if err != nil {
		return nil, err
	}
	caCert, _ := x509.ParseCertificate(caDER)
	leafKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	leafTmpl := &x509.Certificate{
		SerialNumber: serial(),
		Subject:      pkix.Name{CommonName: LabHost},
		DNSNames:     []string{LabHost, LabPublicName, LabSecretName, "localhost"},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("::1"), net.ParseIP("10.77.2.2")},
		NotBefore:    now,
		NotAfter:     now.Add(13 * 24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	leafDER, err := x509.CreateCertificate(rand.Reader, leafTmpl, caCert, &leafKey.PublicKey, caKey)
	if err != nil {
		return nil, err
	}
	keyDER, err := x509.MarshalECPrivateKey(leafKey)
	if err != nil {
		return nil, err
	}
	caPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: caDER})
	leafPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: leafDER})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
	pair, err := tls.X509KeyPair(leafPEM, keyPEM)
	if err != nil {
		return nil, err
	}
	pool := x509.NewCertPool()
	pool.AddCert(caCert)
	return &Bundle{CACert: caCert, CAPEM: caPEM, Leaf: pair, LeafPEM: leafPEM, KeyPEM: keyPEM, Pool: pool}, nil
}

func serial() *big.Int {
	n, _ := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 120))
	return n
}

// LoadPool reads a PEM CA file into a pool.
func LoadPool(path string) (*x509.CertPool, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	p := x509.NewCertPool()
	if !p.AppendCertsFromPEM(data) {
		return nil, errors.New("no certificates in " + path)
	}
	return p, nil
}
