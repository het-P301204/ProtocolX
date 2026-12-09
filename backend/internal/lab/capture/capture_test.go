package capture

import (
	"bytes"
	"net"
	"testing"
	"time"

	"github.com/google/gopacket"
	"github.com/google/gopacket/layers"
)

func TestArgs(t *testing.T) {
	a, err := Args("px-rtr", "px-r-s", "/data/captures/run-1.pcap", 0)
	if err != nil {
		t.Fatal(err)
	}
	want := "netns exec px-rtr @tcpdump -i px-r-s -w /data/captures/run-1.pcap -U -n -s 256 -c 20000 udp port 8443 or tcp port 8443"
	got := ""
	for i, s := range a {
		if i > 0 {
			got += " "
		}
		got += s
	}
	if got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
	bad := [][3]string{{"default", "px-r-s", "/x.pcap"}, {"px-rtr", "eth0", "/x.pcap"}, {"px-rtr", "px-r-s", "rel.pcap"},
		{"px-rtr", "px-r-s", "/x;rm.pcap"}, {"px-rtr", "px-r-s", "/x.sh"}}
	for _, b := range bad {
		if _, err := Args(b[0], b[1], b[2], 10); err == nil {
			t.Errorf("accepted %v", b)
		}
	}
}

func udpPacket(t *testing.T, src, dst string, payload []byte) []byte {
	eth := &layers.Ethernet{SrcMAC: net.HardwareAddr{0, 1, 2, 3, 4, 5}, DstMAC: net.HardwareAddr{0, 1, 2, 3, 4, 6}, EthernetType: layers.EthernetTypeIPv4}
	ip := &layers.IPv4{Version: 4, TTL: 64, Protocol: layers.IPProtocolUDP, SrcIP: net.ParseIP(src), DstIP: net.ParseIP(dst)}
	udp := &layers.UDP{SrcPort: 50000, DstPort: 8443}
	_ = udp.SetNetworkLayerForChecksum(ip)
	buf := gopacket.NewSerializeBuffer()
	if err := gopacket.SerializeLayers(buf, gopacket.SerializeOptions{FixLengths: true, ComputeChecksums: true}, eth, ip, udp, gopacket.Payload(payload)); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func tcpPacket(t *testing.T, src, dst string, syn, ack bool, seq uint32, payload []byte) []byte {
	eth := &layers.Ethernet{SrcMAC: net.HardwareAddr{0, 1, 2, 3, 4, 5}, DstMAC: net.HardwareAddr{0, 1, 2, 3, 4, 6}, EthernetType: layers.EthernetTypeIPv4}
	ip := &layers.IPv4{Version: 4, TTL: 64, Protocol: layers.IPProtocolTCP, SrcIP: net.ParseIP(src), DstIP: net.ParseIP(dst)}
	tcp := &layers.TCP{SrcPort: 40000, DstPort: 8443, SYN: syn, ACK: ack, Seq: seq, Window: 1000}
	_ = tcp.SetNetworkLayerForChecksum(ip)
	buf := gopacket.NewSerializeBuffer()
	if err := gopacket.SerializeLayers(buf, gopacket.SerializeOptions{FixLengths: true, ComputeChecksums: true}, eth, ip, tcp, gopacket.Payload(payload)); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestSummarize(t *testing.T) {
	initial := append([]byte{0xc0, 0, 0, 0, 1, 8, 1, 2, 3, 4, 5, 6, 7, 8, 0}, make([]byte, 1200)...)
	handshake := append([]byte{0xe0, 0, 0, 0, 1, 0, 4, 9, 9, 9, 9}, make([]byte, 50)...)
	short := append([]byte{0x40}, make([]byte, 40)...)
	ch := []byte{22, 3, 1, 0, 100, 1, 0, 0, 96}
	pkts := [][]byte{
		tcpPacket(t, "10.77.1.2", "10.77.2.2", true, false, 1, nil),
		tcpPacket(t, "10.77.2.2", "10.77.1.2", true, true, 1, nil),
		tcpPacket(t, "10.77.1.2", "10.77.2.2", false, true, 2, ch),
		tcpPacket(t, "10.77.1.2", "10.77.2.2", false, true, 2, ch), // retransmission
		udpPacket(t, "10.77.1.2", "10.77.2.2", initial),
		udpPacket(t, "10.77.2.2", "10.77.1.2", handshake),
		udpPacket(t, "10.77.1.2", "10.77.2.2", short),
	}
	data := writeTestPcap(pkts, time.Unix(1000, 0), 5*time.Millisecond)
	s, err := Summarize(bytes.NewReader(data), "10.77.2.2")
	if err != nil {
		t.Fatal(err)
	}
	if s.Packets != 7 || s.Protocols["tcp"] != 4 || s.Protocols["quic"] != 3 || s.TCPRetrans != 1 {
		t.Fatalf("%+v", s)
	}
	if *s.DurationMs != 30 {
		t.Fatalf("duration %v", *s.DurationMs)
	}
	types := []string{}
	for _, e := range s.Events {
		types = append(types, e.Type)
	}
	if s.Events[0].Type != "syn" || s.Events[1].Type != "syn_ack" || s.Events[1].Direction != "server_to_client" || s.Events[2].Type != "client_hello" {
		t.Fatalf("types %v", types)
	}
	if *s.Events[4].PacketType != "initial" || *s.Events[4].ConnectionID != "0102030405060708" {
		t.Fatalf("quic initial: %+v", s.Events[4])
	}
	if *s.Events[5].PacketType != "handshake" || *s.Events[6].PacketType != "1RTT" {
		t.Fatalf("quic types wrong: %v %v", *s.Events[5].PacketType, *s.Events[6].PacketType)
	}
	for _, e := range s.Events {
		if e.Visibility != "passive" || e.Evidence != "pcap" {
			t.Fatal("events must be passive pcap evidence")
		}
	}
}

func TestParseQUICHeaderVariants(t *testing.T) {
	vn := []byte{0x80, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1}
	if h, ok := ParseQUICHeader(vn); !ok || h.Type != "version_negotiation" {
		t.Fatalf("%+v %v", h, ok)
	}
	v2init := []byte{0x90, 0x6b, 0x33, 0x43, 0xcf, 0, 0}
	if h, ok := ParseQUICHeader(v2init); !ok || h.Type != "initial" {
		t.Fatalf("v2 %+v", h)
	}
	if _, ok := ParseQUICHeader([]byte{0xc0, 0, 0, 0, 1, 30}); ok {
		t.Fatal("oversized cid accepted")
	}
	if _, ok := ParseQUICHeader([]byte{0x00, 1, 2}); ok {
		t.Fatal("random bytes accepted")
	}
	if _, err := Summarize(bytes.NewReader([]byte{1, 2}), ""); err == nil {
		t.Fatal("garbage accepted")
	}
}
