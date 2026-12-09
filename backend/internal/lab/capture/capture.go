// Package capture records packets on a ProtocolX lab veth with tcpdump (fixed
// arguments, inside a lab namespace only) and summarises the resulting file
// with gopacket's pure-Go pcap/pcapng readers.
package capture

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"time"

	"github.com/google/gopacket"
	"github.com/google/gopacket/layers"
	"github.com/google/gopacket/pcapgo"

	"protocolx/internal/model"
)

// Limits.
const (
	MaxPackets  = 20000
	MaxDuration = 60 * time.Second
	SnapLen     = 256
	MaxFileSize = 32 << 20
)

// Filter is the only BPF expression ever passed to tcpdump: lab server traffic.
const Filter = "udp port 8443 or tcp port 8443"

var (
	nsRe  = regexp.MustCompile(`^px-[a-z0-9]{1,10}$`)
	ifRe  = regexp.MustCompile(`^px-[a-z0-9-]{1,11}$`)
	outRe = regexp.MustCompile(`^/[A-Za-z0-9_./-]+\.pcap$`)
)

// Args returns the argv run after `ip netns exec <ns>`; the first element is
// the "@tcpdump" placeholder resolved by netns.Resolve to a fixed path.
func Args(ns, dev, outFile string, maxPackets int) ([]string, error) {
	if !nsRe.MatchString(ns) || !ifRe.MatchString(dev) {
		return nil, fmt.Errorf("capture: refusing non-lab target %s/%s", ns, dev)
	}
	if !outRe.MatchString(outFile) {
		return nil, fmt.Errorf("capture: invalid output path %q", outFile)
	}
	if maxPackets <= 0 || maxPackets > MaxPackets {
		maxPackets = MaxPackets
	}
	return []string{"netns", "exec", ns, "@tcpdump", "-i", dev, "-w", outFile, "-U", "-n",
		"-s", strconv.Itoa(SnapLen), "-c", strconv.Itoa(maxPackets), Filter}, nil
}

// Summary describes a capture file.
type Summary struct {
	Packets    int                   `json:"packets"`
	Bytes      int64                 `json:"bytes"`
	DurationMs *float64              `json:"durationMs"`
	Protocols  map[string]int        `json:"protocols"`
	TCPRetrans int                   `json:"tcpRetransmissionsHeuristic"`
	Truncated  bool                  `json:"truncated"`
	Events     []model.ProtocolEvent `json:"events"`
}

// MaxEvents bounds the number of per-packet events returned.
const MaxEvents = 2000

type packetSource interface {
	ReadPacketData() ([]byte, gopacket.CaptureInfo, error)
	LinkType() layers.LinkType
}

type ngSource struct{ *pcapgo.NgReader }

func open(r io.Reader) (packetSource, error) {
	br := bufio.NewReader(r)
	magic, err := br.Peek(4)
	if err != nil {
		return nil, fmt.Errorf("capture: short file: %w", err)
	}
	if binary.LittleEndian.Uint32(magic) == 0x0A0D0D0A {
		ng, err := pcapgo.NewNgReader(br, pcapgo.DefaultNgReaderOptions)
		if err != nil {
			return nil, err
		}
		return ngSource{ng}, nil
	}
	return pcapgo.NewReader(br)
}

// SummarizeFile reads at most MaxFileSize bytes of a capture.
func SummarizeFile(path, serverAddr string) (Summary, error) {
	f, err := os.Open(path)
	if err != nil {
		return Summary{}, err
	}
	defer f.Close()
	return Summarize(io.LimitReader(f, MaxFileSize), serverAddr)
}

// Summarize parses a pcap/pcapng stream. serverAddr ("10.77.2.2") decides the
// event direction. All events are passive-observer evidence.
func Summarize(r io.Reader, serverAddr string) (Summary, error) {
	src, err := open(r)
	if err != nil {
		return Summary{}, err
	}
	s := Summary{Protocols: map[string]int{}}
	var first, last time.Time
	seenSeq := map[string]bool{}
	for {
		data, ci, err := src.ReadPacketData()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			s.Truncated = true
			break
		}
		if s.Packets >= MaxPackets {
			s.Truncated = true
			break
		}
		s.Packets++
		s.Bytes += int64(ci.Length)
		if first.IsZero() {
			first = ci.Timestamp
		}
		last = ci.Timestamp
		pkt := gopacket.NewPacket(data, src.LinkType(), gopacket.DecodeOptions{Lazy: true, NoCopy: true})
		ev := model.ProtocolEvent{
			ID: "p" + strconv.Itoa(s.Packets), T: float64(ci.Timestamp.Sub(first).Microseconds()) / 1000,
			Size: model.I64(int64(ci.Length)), Evidence: model.EvidencePcap, Confidence: model.ConfidenceHigh,
			Visibility: "passive",
		}
		at := ci.Timestamp
		ev.At = &at
		var srcIP string
		if l := pkt.Layer(layers.LayerTypeIPv4); l != nil {
			ip := l.(*layers.IPv4)
			srcIP = ip.SrcIP.String()
			ev.Src, ev.Dst = ip.SrcIP.String(), ip.DstIP.String()
		} else if l := pkt.Layer(layers.LayerTypeIPv6); l != nil {
			ip := l.(*layers.IPv6)
			srcIP = ip.SrcIP.String()
			ev.Src, ev.Dst = ip.SrcIP.String(), ip.DstIP.String()
		}
		ev.Direction = model.DirC2S
		if srcIP == serverAddr {
			ev.Direction = model.DirS2C
		}
		switch {
		case pkt.Layer(layers.LayerTypeTCP) != nil:
			tcp := pkt.Layer(layers.LayerTypeTCP).(*layers.TCP)
			s.Protocols["tcp"]++
			ev.Protocol = "tcp"
			ev.Type = tcpType(tcp)
			ev.Src += ":" + strconv.Itoa(int(tcp.SrcPort))
			ev.Dst += ":" + strconv.Itoa(int(tcp.DstPort))
			if len(tcp.Payload) > 0 {
				key := fmt.Sprintf("%s>%s/%d/%d", ev.Src, ev.Dst, tcp.Seq, len(tcp.Payload))
				if seenSeq[key] {
					s.TCPRetrans++
					ev.Detail = map[string]any{"retransmissionHeuristic": true}
				}
				seenSeq[key] = true
				if t := tlsRecordType(tcp.Payload); t != "" {
					ev.Protocol = "tls"
					ev.Type = t
				}
			}
		case pkt.Layer(layers.LayerTypeUDP) != nil:
			udp := pkt.Layer(layers.LayerTypeUDP).(*layers.UDP)
			s.Protocols["udp"]++
			ev.Src += ":" + strconv.Itoa(int(udp.SrcPort))
			ev.Dst += ":" + strconv.Itoa(int(udp.DstPort))
			if h, ok := ParseQUICHeader(udp.Payload); ok {
				s.Protocols["quic"]++
				ev.Protocol = "quic"
				ev.Type = "packet"
				pt := h.Type
				ev.PacketType = &pt
				if h.DCID != "" {
					ev.ConnectionID = model.S(h.DCID)
				}
				ev.Detail = map[string]any{"header": h.Form, "version": h.Version, "scid": h.SCID,
					"note": "header protection hides packet numbers; payload is encrypted"}
			} else {
				ev.Protocol = "udp"
				ev.Type = "datagram"
			}
		default:
			s.Protocols["other"]++
			ev.Protocol = "app"
			ev.Type = "other"
		}
		if len(s.Events) < MaxEvents {
			s.Events = append(s.Events, ev)
		} else {
			s.Truncated = true
		}
	}
	if s.Packets > 0 {
		d := float64(last.Sub(first).Microseconds()) / 1000
		s.DurationMs = &d
	}
	return s, nil
}

func tcpType(t *layers.TCP) string {
	switch {
	case t.SYN && t.ACK:
		return "syn_ack"
	case t.SYN:
		return "syn"
	case t.RST:
		return "rst"
	case t.FIN:
		return "fin"
	case len(t.Payload) > 0:
		return "data"
	default:
		return "ack"
	}
}

// tlsRecordType identifies the unencrypted TLS record framing a passive
// observer can see. Handshake messages after ServerHello are encrypted in
// TLS 1.3, so they appear only as application_data records.
func tlsRecordType(p []byte) string {
	if len(p) < 6 || p[1] != 3 {
		return ""
	}
	switch p[0] {
	case 22:
		switch p[5] {
		case 1:
			return "client_hello"
		case 2:
			return "server_hello"
		case 11:
			return "certificate"
		default:
			return "handshake_record"
		}
	case 20:
		return "change_cipher_spec"
	case 21:
		return "alert"
	case 23:
		return "application_data"
	}
	return ""
}

// QUICHeader holds the fields visible to a passive observer.
type QUICHeader struct {
	Form    string `json:"form"` // long | short
	Type    string `json:"type"` // initial|0RTT|handshake|retry|version_negotiation|1RTT
	Version string `json:"version,omitempty"`
	DCID    string `json:"dcid,omitempty"`
	SCID    string `json:"scid,omitempty"`
}

const (
	quicV1 = 0x00000001
	quicV2 = 0x6b3343cf
)

// ParseQUICHeader parses the invariant QUIC header (RFC 8999) and the v1/v2
// long-header packet type. Short-header packets expose only that they are
// 1-RTT; their DCID length is unknown to an observer without state.
func ParseQUICHeader(b []byte) (QUICHeader, bool) {
	if len(b) < 1 {
		return QUICHeader{}, false
	}
	if b[0]&0x80 == 0 {
		if b[0]&0x40 == 0 || len(b) < 21 { // fixed bit must be set; require plausible size
			return QUICHeader{}, false
		}
		return QUICHeader{Form: "short", Type: "1RTT"}, true
	}
	if len(b) < 7 {
		return QUICHeader{}, false
	}
	ver := binary.BigEndian.Uint32(b[1:5])
	h := QUICHeader{Form: "long", Version: fmt.Sprintf("0x%08x", ver)}
	i := 5
	dl := int(b[i])
	i++
	if dl > 20 || len(b) < i+dl+1 {
		return QUICHeader{}, false
	}
	h.DCID = hex.EncodeToString(b[i : i+dl])
	i += dl
	sl := int(b[i])
	i++
	if sl > 20 || len(b) < i+sl {
		return QUICHeader{}, false
	}
	h.SCID = hex.EncodeToString(b[i : i+sl])
	bits := (b[0] >> 4) & 0x3
	switch ver {
	case 0:
		h.Type = "version_negotiation"
	case quicV1:
		h.Type = [...]string{"initial", "0RTT", "handshake", "retry"}[bits]
	case quicV2:
		h.Type = [...]string{"retry", "initial", "0RTT", "handshake"}[bits]
	default:
		h.Type = "unknown_version"
	}
	return h, true
}

// writeTestPcap is used by tests to build captures in memory.
func writeTestPcap(pkts [][]byte, start time.Time, step time.Duration) []byte {
	var buf bytes.Buffer
	w := pcapgo.NewWriter(&buf)
	_ = w.WriteFileHeader(65535, layers.LinkTypeEthernet)
	for i, p := range pkts {
		_ = w.WritePacket(gopacket.CaptureInfo{Timestamp: start.Add(time.Duration(i) * step), CaptureLength: len(p), Length: len(p)}, p)
	}
	return buf.Bytes()
}
