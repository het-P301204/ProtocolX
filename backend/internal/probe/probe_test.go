package probe

import (
	"context"
	"testing"

	"protocolx/internal/pki"
	"protocolx/internal/testserver"
)

func TestAllProtocolsAgainstLabServer(t *testing.T) {
	b, err := pki.Generate()
	if err != nil {
		t.Fatal(err)
	}
	srv, err := testserver.Start(testserver.Options{Cert: b.Leaf})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	want := map[string]string{"h1": "HTTP/1.1", "h2": "HTTP/2.0", "h3": "HTTP/3.0"}
	for proto, neg := range want {
		c, err := New(Options{Protocol: proto, RootCAs: b.Pool, ServerName: pki.LabHost, DialAddr: srv.TCPAddr, Reuse: true})
		if err != nil {
			t.Fatal(err)
		}
		url := srv.URL(pki.LabHost) + "/payload?bytes=4096"
		s1 := c.Do(context.Background(), "GET", url, 1<<20)
		s2 := c.Do(context.Background(), "GET", url, 1<<20)
		c.Close()
		if !s1.OK || s1.Negotiated != neg || s1.Bytes != 4096 {
			t.Fatalf("%s: %+v", proto, s1)
		}
		if s1.ConnectMs == nil || s1.TTFBMs == nil || *s1.TotalMs < *s1.TTFBMs {
			t.Fatalf("%s: timings missing %+v", proto, s1)
		}
		if proto != "h3" && s1.TLSMs == nil {
			t.Fatalf("%s: tls timing missing", proto)
		}
		if proto == "h3" && s1.TLSMs != nil {
			t.Fatal("h3 must not report a separate TLS time")
		}
		if !s2.Reused || s2.ConnectMs != nil {
			t.Fatalf("%s: second request should reuse the connection: %+v", proto, s2)
		}
		if s1.Header.Get("Alt-Svc") == "" && proto != "h3" {
			t.Fatalf("%s: Alt-Svc missing", proto)
		}
	}
}
