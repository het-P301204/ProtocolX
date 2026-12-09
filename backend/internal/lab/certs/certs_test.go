package certs

import (
	"crypto/tls"
	"crypto/x509"
	"os"
	"testing"
	"time"
)

func TestEnsureCreatesVerifiableChain(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	p, err := Ensure(dir, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tls.LoadX509KeyPair(p.Cert, p.Key); err != nil {
		t.Fatal(err)
	}
	ca, _ := readCert(p.CA)
	leaf, _ := readCert(p.Cert)
	pool := x509.NewCertPool()
	pool.AddCert(ca)
	for _, n := range LabNames {
		if _, err := leaf.Verify(x509.VerifyOptions{DNSName: n, Roots: pool}); err != nil {
			t.Errorf("%s: %v", n, err)
		}
	}
	if _, err := leaf.Verify(x509.VerifyOptions{DNSName: "example.com", Roots: pool}); err == nil {
		t.Fatal("leaf must not verify for other names")
	}
	st, _ := os.Stat(p.Key)
	if st.Mode().Perm() != 0o600 {
		t.Fatalf("key mode %v", st.Mode())
	}
	// Second call keeps the same leaf.
	before, _ := os.ReadFile(p.Cert)
	if _, err := Ensure(dir, now); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(p.Cert)
	if string(before) != string(after) {
		t.Fatal("leaf regenerated unnecessarily")
	}
	// Near expiry the leaf is renewed.
	if _, err := Ensure(dir, now.Add(10*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	renewed, _ := os.ReadFile(p.Cert)
	if string(renewed) == string(after) {
		t.Fatal("leaf not renewed near expiry")
	}
}
