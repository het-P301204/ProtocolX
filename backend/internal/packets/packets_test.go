package packets

import (
	"bytes"
	"context"
	"net"
	"testing"
	"time"

	"github.com/google/gopacket"
	"github.com/google/gopacket/layers"
	"github.com/google/gopacket/pcapgo"
)

func buildPcap(t *testing.T) []byte {
	var buf bytes.Buffer
	w := pcapgo.NewWriter(&buf)
	if err := w.WriteFileHeader(65535, layers.LinkTypeEthernet); err != nil {
		t.Fatal(err)
	}
	mk := func(l ...gopacket.SerializableLayer) []byte {
		sb := gopacket.NewSerializeBuffer()
		if err := gopacket.SerializeLayers(sb, gopacket.SerializeOptions{FixLengths: true, ComputeChecksums: true}, l...); err != nil {
			t.Fatal(err)
		}
		return sb.Bytes()
	}
	eth := &layers.Ethernet{SrcMAC: net.HardwareAddr{0, 1, 2, 3, 4, 5}, DstMAC: net.HardwareAddr{0, 1, 2, 3, 4, 6}, EthernetType: layers.EthernetTypeIPv4}
	ip := &layers.IPv4{Version: 4, TTL: 64, SrcIP: net.IP{10, 0, 0, 1}, DstIP: net.IP{10, 0, 0, 2}, Protocol: layers.IPProtocolUDP}
	udp := &layers.UDP{SrcPort: 50000, DstPort: 443}
	_ = udp.SetNetworkLayerForChecksum(ip)
	initial := append([]byte{0xc0, 0, 0, 0, 1, 8, 1, 2, 3, 4, 5, 6, 7, 8, 0}, make([]byte, 1200)...)
	p1 := mk(eth, ip, udp, gopacket.Payload(initial))
	ip2 := *ip
	ip2.Protocol = layers.IPProtocolTCP
	tcp := &layers.TCP{SrcPort: 50001, DstPort: 443, SYN: true, Seq: 1}
	_ = tcp.SetNetworkLayerForChecksum(&ip2)
	p2 := mk(eth, &ip2, tcp)
	now := time.Now()
	for i, p := range [][]byte{p1, p2} {
		_ = w.WritePacket(gopacket.CaptureInfo{Timestamp: now.Add(time.Duration(i) * time.Millisecond), CaptureLength: len(p), Length: len(p)}, p)
	}
	return buf.Bytes()
}

func TestParsePcap(t *testing.T) {
	c, err := Parse(context.Background(), "../../etc/passwd.pcap", buildPcap(t))
	if err != nil {
		t.Fatal(err)
	}
	if c.Format != "pcap" || c.Packets != 2 || c.Protocols["QUIC"] != 1 || c.Protocols["TCP"] != 1 {
		t.Fatalf("%+v", c)
	}
	if c.Rows[0].QUIC == nil || *c.Rows[0].QUIC.Type != "initial" || *c.Rows[0].QUIC.DCID != "0102030405060708" {
		t.Fatalf("quic header: %+v", c.Rows[0].QUIC)
	}
	if c.Filename != ".._.._etc_passwd.pcap" {
		t.Fatalf("filename not sanitised: %s", c.Filename)
	}
	total, rows := c.Query(Filter{Proto: "tcp"})
	if total != 1 || len(rows) != 1 || rows[0].Info == "" {
		t.Fatalf("filter: %d %+v", total, rows)
	}
}

func TestRejectGarbage(t *testing.T) {
	if _, err := Parse(context.Background(), "x", []byte("MZ\x90\x00 not a capture")); err == nil {
		t.Fatal("garbage accepted")
	}
	if _, err := Parse(context.Background(), "x", make([]byte, MaxUpload+1)); err == nil {
		t.Fatal("oversize accepted")
	}
	// truncated pcap header
	if _, err := Parse(context.Background(), "x", []byte{0xd4, 0xc3, 0xb2, 0xa1, 1, 2}); err == nil {
		t.Fatal("truncated header accepted")
	}
}
