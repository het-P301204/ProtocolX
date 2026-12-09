// Package certs manages the dedicated ProtocolX laboratory certificate
// authority. The CA is only ever handed to lab clients explicitly (RootCAs /
// --ca); it is never installed into an operating-system trust store.
package certs

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"time"
)

// Lab hostnames covered by the leaf certificate.
var LabNames = []string{"lab.protocolx.test", "public.protocolx.test", "ech.protocolx.test", "localhost"}

// LabIPs covered by the leaf certificate.
var LabIPs = []net.IP{net.ParseIP("10.77.2.2"), net.ParseIP("127.0.0.1"), net.ParseIP("::1")}

// Paths of the lab PKI files.
type Paths struct {
	Dir, CA, CAKey, Cert, Key string
}

// PathsIn returns the standard file names inside dir.
func PathsIn(dir string) Paths {
	return Paths{Dir: dir, CA: filepath.Join(dir, "ca.pem"), CAKey: filepath.Join(dir, "ca-key.pem"),
		Cert: filepath.Join(dir, "cert.pem"), Key: filepath.Join(dir, "key.pem")}
}

// Ensure creates the lab CA and a leaf certificate in dir if they are missing
// or the leaf expires within 7 days. It returns the file paths.
func Ensure(dir string, now time.Time) (Paths, error) {
	p := PathsIn(dir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return p, err
	}
	caCert, caKey, err := loadCA(p)
	if err != nil || now.After(caCert.NotAfter.Add(-30*24*time.Hour)) {
		caCert, caKey, err = newCA(p, now)
		if err != nil {
			return p, err
		}
		_ = os.Remove(p.Cert) // force a new leaf under the new CA
	}
	if leafValid(p.Cert, caCert, now) {
		return p, nil
	}
	return p, newLeaf(p, caCert, caKey, now)
}

func serial() *big.Int {
	n, _ := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 120))
	return n
}

func writePEM(path, typ string, der []byte, mode os.FileMode) error {
	return os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: typ, Bytes: der}), mode)
}

func newCA(p Paths, now time.Time) (*x509.Certificate, *ecdsa.PrivateKey, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	tmpl := &x509.Certificate{
		SerialNumber:          serial(),
		Subject:               pkix.Name{CommonName: "ProtocolX Laboratory CA (local, untrusted outside the lab)", Organization: []string{"ProtocolX lab"}},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.Add(365 * 24 * time.Hour),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
		MaxPathLenZero:        true,
		PermittedDNSDomains:   []string{"protocolx.test", "localhost"},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return nil, nil, err
	}
	kder, _ := x509.MarshalECPrivateKey(key)
	if err := writePEM(p.CAKey, "EC PRIVATE KEY", kder, 0o600); err != nil {
		return nil, nil, err
	}
	if err := writePEM(p.CA, "CERTIFICATE", der, 0o644); err != nil {
		return nil, nil, err
	}
	cert, _ := x509.ParseCertificate(der)
	return cert, key, nil
}

func newLeaf(p Paths, ca *x509.Certificate, caKey *ecdsa.PrivateKey, now time.Time) error {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	tmpl := &x509.Certificate{
		SerialNumber: serial(),
		Subject:      pkix.Name{CommonName: LabNames[0]},
		DNSNames:     LabNames,
		IPAddresses:  LabIPs,
		NotBefore:    now.Add(-time.Hour),
		// Short-lived (≤14 days) so it is also usable for WebTransport
		// serverCertificateHashes.
		NotAfter:    now.Add(13 * 24 * time.Hour),
		KeyUsage:    x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, ca, &key.PublicKey, caKey)
	if err != nil {
		return err
	}
	kder, _ := x509.MarshalECPrivateKey(key)
	if err := writePEM(p.Key, "EC PRIVATE KEY", kder, 0o600); err != nil {
		return err
	}
	return writePEM(p.Cert, "CERTIFICATE", der, 0o644)
}

func readCert(path string) (*x509.Certificate, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	blk, _ := pem.Decode(b)
	if blk == nil {
		return nil, errors.New("no PEM block in " + path)
	}
	return x509.ParseCertificate(blk.Bytes)
}

func loadCA(p Paths) (*x509.Certificate, *ecdsa.PrivateKey, error) {
	cert, err := readCert(p.CA)
	if err != nil {
		return nil, nil, err
	}
	b, err := os.ReadFile(p.CAKey)
	if err != nil {
		return nil, nil, err
	}
	blk, _ := pem.Decode(b)
	if blk == nil {
		return nil, nil, fmt.Errorf("no PEM in %s", p.CAKey)
	}
	key, err := x509.ParseECPrivateKey(blk.Bytes)
	return cert, key, err
}

func leafValid(path string, ca *x509.Certificate, now time.Time) bool {
	leaf, err := readCert(path)
	if err != nil || now.After(leaf.NotAfter.Add(-7*24*time.Hour)) {
		return false
	}
	pool := x509.NewCertPool()
	pool.AddCert(ca)
	_, err = leaf.Verify(x509.VerifyOptions{DNSName: LabNames[0], Roots: pool, CurrentTime: now})
	return err == nil
}
