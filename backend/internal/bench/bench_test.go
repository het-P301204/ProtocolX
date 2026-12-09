package bench

import (
	"context"
	"sync/atomic"
	"testing"

	"protocolx/internal/pki"
	"protocolx/internal/probe"
	"protocolx/internal/testserver"
)

func TestNormalizeRejectsUnsafe(t *testing.T) {
	for _, r := range []Request{
		{Protocols: []string{"h4"}},
		{Iterations: 5000},
		{Concurrency: 1000, Scenario: "warm"},
		{PayloadBytes: 1 << 30},
		{Scenario: "nope"},
		{Protocols: []string{"h1", "h1"}},
	} {
		if _, err := r.Normalize(); err == nil {
			t.Errorf("expected rejection for %+v", r)
		}
	}
}

func TestRunLoopback(t *testing.T) {
	b, _ := pki.Generate()
	srv, err := testserver.Start(testserver.Options{Cert: b.Leaf})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	var n atomic.Int32
	res, err := Run(context.Background(), Request{Scenario: "concurrent", Iterations: 12, Concurrency: 4, PayloadBytes: 2048},
		Target{BaseURL: srv.URL(pki.LabHost), ServerName: pki.LabHost, DialAddr: srv.TCPAddr, Base: probe.Options{RootCAs: b.Pool}},
		Env("core", "loopback", nil), func(probe.Sample) { n.Add(1) })
	if err != nil {
		t.Fatal(err)
	}
	if int(n.Load()) != 36 {
		t.Fatalf("emitted %d samples", n.Load())
	}
	for _, p := range res.Protocols {
		if p.Samples != 12 || p.Success != 12 || p.FallbackCount != 0 || p.Total.N != 12 || p.Negotiated == nil {
			t.Fatalf("%s: %+v", p.Protocol, p)
		}
		if p.Total.P95 != nil {
			t.Fatal("p95 must be withheld for n<20")
		}
	}
	fresh, err := Run(context.Background(), Request{Protocols: []string{"h3"}, Scenario: "fresh", Iterations: 3, PayloadBytes: 10},
		Target{BaseURL: srv.URL(pki.LabHost), ServerName: pki.LabHost, DialAddr: srv.TCPAddr, Base: probe.Options{RootCAs: b.Pool}},
		Env("core", "loopback", nil), nil)
	if err != nil {
		t.Fatal(err)
	}
	if fresh.Protocols[0].ReusedConnections != 0 || fresh.Protocols[0].Connect.N != 3 {
		t.Fatalf("fresh scenario must not reuse: %+v", fresh.Protocols[0])
	}
}
