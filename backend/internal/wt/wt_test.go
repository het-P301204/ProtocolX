package wt

import (
	"context"
	"crypto/tls"
	"io"
	"testing"
	"time"

	"github.com/quic-go/quic-go"
	"github.com/quic-go/webtransport-go"

	"protocolx/internal/pki"
)

func TestEchoStreamsAndDatagrams(t *testing.T) {
	b, _ := pki.Generate()
	s, err := Start("127.0.0.1:0", "localhost", b.Leaf, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	d := &webtransport.Transport{TLSClientConfig: &tls.Config{RootCAs: b.Pool, ServerName: "localhost"},
		QUICConfig: &quic.Config{EnableDatagrams: true, EnableStreamResetPartialDelivery: true}}
	defer d.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, sess, err := d.Dial(ctx, s.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	st, err := sess.OpenStreamSync(ctx)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = st.Write([]byte("hello"))
	st.Close()
	got, err := io.ReadAll(st)
	if err != nil || string(got) != "hello" {
		t.Fatalf("bidi echo: %q %v", got, err)
	}
	if err := sess.SendDatagram([]byte("dgram")); err != nil {
		t.Fatal(err)
	}
	dg, err := sess.ReceiveDatagram(ctx)
	if err != nil || string(dg) != "dgram" {
		t.Fatalf("datagram echo: %q %v", dg, err)
	}
}
