package migrate

import (
	"context"
	"crypto/tls"
	"testing"
	"time"

	"protocolx/internal/pki"
	"protocolx/internal/testserver"
)

func TestQUICMigrationLoopback(t *testing.T) {
	b, _ := pki.Generate()
	srv, err := StartServer("127.0.0.1:0", b.Leaf)
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	res, err := RunQUIC(context.Background(), Options{ServerAddr: srv.Addr, ServerName: pki.LabHost, RootCAs: b.Pool,
		LocalA: "127.0.0.1:0", LocalB: "127.0.0.1:0", SwitchAfter: 500 * time.Millisecond, TotalTime: 1500 * time.Millisecond, ServerSeen: srv.Seen})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Migrated || res.NewConnection || res.BytesAfter == 0 || res.PathValidated == nil || !*res.PathValidated {
		t.Fatalf("migration failed: %+v notes=%v", res, res.Notes)
	}
	if len(res.ServerSawAddrs) < 2 {
		t.Fatalf("server should observe the address change: %v", res.ServerSawAddrs)
	}
	found := false
	for _, e := range res.Events {
		if e.Detail["path"] == "path_challenge" {
			found = true
		}
	}
	if !found {
		t.Fatal("no PATH_CHALLENGE in qlog evidence")
	}
	ts, _ := testserver.Start(testserver.Options{Cert: b.Leaf})
	defer ts.Close()
	tc, err := RunTCP(context.Background(), ts.TCPAddr, &tls.Config{ServerName: pki.LabHost, RootCAs: b.Pool})
	if err != nil || tc.Survived || tc.ReconnectMs == nil {
		t.Fatalf("tcp comparison: %+v %v", tc, err)
	}
}
