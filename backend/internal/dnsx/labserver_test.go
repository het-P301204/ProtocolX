package dnsx

import (
	"bytes"
	"context"
	"net"
	"testing"

	"protocolx/internal/ech"
	"protocolx/internal/pki"
)

func TestLabServerAllTransports(t *testing.T) {
	b, _ := pki.Generate()
	k, _ := ech.Generate(1, pki.LabPublicName)
	s, err := StartLabServer(map[string]net.IP{pki.LabSecretName: net.ParseIP("127.0.0.1")}, k.ConfigList, b.Leaf)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	r := s.Resolver(b.Pool)
	for _, tr := range []string{"udp", "dot", "doh"} {
		res, err := Query(context.Background(), r, pki.LabSecretName, "HTTPS", tr, false)
		if err != nil {
			t.Fatalf("%s: %v", tr, err)
		}
		recs := ParseSVCB(res.Msg)
		if len(recs) != 1 || !recs[0].HasECH || !bytes.Equal(recs[0].ECHConfigList, k.ConfigList) {
			t.Fatalf("%s: HTTPS record wrong: %+v", tr, recs)
		}
		if recs[0].ECHConfigs[0].PublicName != pki.LabPublicName {
			t.Fatal("ech config not parsed")
		}
	}
	if len(s.Observed) != 3 {
		t.Fatalf("observed %d", len(s.Observed))
	}
	if _, err := Query(context.Background(), r, pki.LabSecretName, "HTTPS", "doq", false); err == nil {
		t.Fatal("lab resolver offers no DoQ; expected error")
	}
}

func TestQueryValidation(t *testing.T) {
	if _, err := Query(context.Background(), Public[0], "bad name!", "A", "udp", false); err == nil {
		t.Fatal("invalid name accepted")
	}
	if _, err := Query(context.Background(), Public[0], "example.com", "AXFR", "udp", false); err == nil {
		t.Fatal("AXFR must not be allowed")
	}
}
