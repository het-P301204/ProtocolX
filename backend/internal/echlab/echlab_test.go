package echlab

import (
	"context"
	"testing"

	"protocolx/internal/pki"
)

func TestModes(t *testing.T) {
	b, _ := pki.Generate()
	l, err := New(b)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	conv, err := l.Run(context.Background(), "conventional", "")
	if err != nil {
		t.Fatal(err)
	}
	if conv.ECHAccepted || conv.ECHOffered || conv.OuterSNI == nil || *conv.OuterSNI != pki.LabSecretName || !conv.DNSQueryVisible {
		t.Fatalf("conventional: %+v", conv)
	}
	e, err := l.Run(context.Background(), "ech", "")
	if err != nil {
		t.Fatal(err)
	}
	if !e.ECHAccepted || !e.ECHOffered || e.OuterSNI == nil || *e.OuterSNI != pki.LabPublicName {
		t.Fatalf("ech: accepted=%v offered=%v outer=%v states=%v", e.ECHAccepted, e.ECHOffered, e.OuterSNI, e.States)
	}
	if e.ServerSawSNI == nil || *e.ServerSawSNI != pki.LabSecretName {
		t.Fatalf("server should see inner SNI, saw %v", e.ServerSawSNI)
	}
	both, err := l.Run(context.Background(), "ech-encrypted-dns", "dot")
	if err != nil {
		t.Fatal(err)
	}
	if !both.ECHAccepted || both.DNSQueryVisible || both.DNSTransport != "dot" {
		t.Fatalf("ech+dot: %+v", both)
	}
	edns, err := l.Run(context.Background(), "encrypted-dns", "")
	if err != nil {
		t.Fatal(err)
	}
	if edns.ECHAccepted || edns.DNSTransport != "doh" || *edns.OuterSNI != pki.LabSecretName {
		t.Fatalf("encrypted-dns: %+v", edns)
	}
}
