package handshake

import (
	"context"
	"strings"
	"testing"

	"protocolx/internal/pki"
)

func TestCaptureAllModes(t *testing.T) {
	b, _ := pki.Generate()
	tgt, stop, err := Local(b)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	for _, m := range Modes {
		s, err := Capture(context.Background(), m, tgt)
		if err != nil {
			t.Fatalf("%s: %v", m, err)
		}
		if len(s.Events) < 4 {
			t.Fatalf("%s: only %d events", m, len(s.Events))
		}
		sum := s.Summary
		if sum.TLSVersion == nil {
			t.Fatalf("%s: no TLS version", m)
		}
		switch m {
		case "tcp-tls12":
			if *sum.TLSVersion != "TLS 1.2" {
				t.Fatalf("tls12 mode negotiated %s", *sum.TLSVersion)
			}
			if !hasType(s, "client_hello") || !hasType(s, "server_hello+certificate+server_key_exchange+server_hello_done") && !hasPrefix(s, "server_hello") {
				t.Fatalf("tls12 plaintext handshake messages missing: %v", types(s))
			}
		case "pq-hybrid":
			if sum.Group == nil || *sum.Group != "X25519MLKEM768" {
				t.Fatalf("pq mode group %v", sum.Group)
			}
		case "classical":
			if sum.Group == nil || *sum.Group != "X25519" {
				t.Fatalf("classical mode group %v", sum.Group)
			}
		case "tls13-resumed", "h3-resumed":
			if !sum.Resumed {
				t.Fatalf("%s: not resumed", m)
			}
		case "h3":
			if sum.Packets == nil || *sum.Packets == 0 || !hasType(s, "packet_sent") {
				t.Fatalf("h3: no qlog packets: %v", types(s))
			}
		}
		if m != "h3" && m != "h3-resumed" && !hasType(s, "syn") {
			t.Fatalf("%s: missing tcp events", m)
		}
	}
}

func hasType(s *Session, typ string) bool {
	for _, e := range s.Events {
		if e.Type == typ {
			return true
		}
	}
	return false
}

func hasPrefix(s *Session, p string) bool {
	for _, e := range s.Events {
		if strings.HasPrefix(e.Type, p) {
			return true
		}
	}
	return false
}

func types(s *Session) []string {
	var out []string
	for _, e := range s.Events {
		out = append(out, e.Protocol+":"+e.Type)
	}
	return out
}
