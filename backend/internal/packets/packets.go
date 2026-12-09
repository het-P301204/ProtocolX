// Package packets parses untrusted user-uploaded PCAP, PCAPNG and qlog files
// into bounded packet tables. Parsing is pure Go (no external tools), capped
// by size, packet count and time, and never executes anything in the file.
package packets

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"

	"github.com/google/gopacket"
	"github.com/google/gopacket/layers"
	"github.com/google/gopacket/pcapgo"

	"protocolx/internal/lab/capture"
	"protocolx/internal/qlogx"
)

const (
	MaxUpload  = 25 << 20
	MaxPackets = 50000
	ParseLimit = 10 * time.Second
)

// QUIC holds passive QUIC header fields.
type QUIC struct {
	Header  string  `json:"header"`
	Type    *string `json:"type"`
	Version *string `json:"version"`
	DCID    *string `json:"dcid"`
	SCID    *string `json:"scid"`
}

// Row mirrors PacketRow.
type Row struct {
	N      int     `json:"n"`
	T      float64 `json:"t"`
	Src    string  `json:"src"`
	Dst    string  `json:"dst"`
	Proto  string  `json:"proto"`
	Length int     `json:"length"`
	Info   string  `json:"info"`
	QUIC   *QUIC   `json:"quic,omitempty"`
	Hex    string  `json:"hex,omitempty"`
	Conn   string  `json:"conn"`
}

// Group is a connection grouping.
type Group struct {
	ID      string  `json:"id"`
	Proto   string  `json:"proto"`
	A       string  `json:"a"`
	B       string  `json:"b"`
	Packets int     `json:"packets"`
	Bytes   int     `json:"bytes"`
	FirstT  float64 `json:"firstT"`
	LastT   float64 `json:"lastT"`
}

// Capture is a parsed upload.
type Capture struct {
	ID          string         `json:"id"`
	Filename    string         `json:"filename"`
	Format      string         `json:"format"`
	Packets     int            `json:"packets"`
	DurationMs  *float64       `json:"durationMs"`
	Protocols   map[string]int `json:"protocols"`
	Truncated   bool           `json:"truncated"`
	Warning     string         `json:"warning"`
	Rows        []Row          `json:"-"`
	Connections []Group        `json:"-"`
}

const warning = "Packet captures can contain sensitive information (addresses, hostnames, credentials in plaintext protocols). This file stays on this ProtocolX instance and is never sent elsewhere."

// Parse detects the format and parses data.
func Parse(ctx context.Context, filename string, data []byte) (*Capture, error) {
	if len(data) > MaxUpload {
		return nil, fmt.Errorf("file larger than %d MiB", MaxUpload>>20)
	}
	if len(data) < 4 {
		return nil, errors.New("file too short")
	}
	ctx, cancel := context.WithTimeout(ctx, ParseLimit)
	defer cancel()
	c := &Capture{Filename: sanitize(filename), Protocols: map[string]int{}, Warning: warning}
	magic := binary.LittleEndian.Uint32(data)
	switch {
	case magic == 0x0A0D0D0A:
		c.Format = "pcapng"
		ng, err := pcapgo.NewNgReader(bytes.NewReader(data), pcapgo.DefaultNgReaderOptions)
		if err != nil {
			return nil, fmt.Errorf("invalid pcapng: %w", err)
		}
		return c, readPackets(ctx, c, ng, ng.LinkType())
	case magic == 0xa1b2c3d4 || magic == 0xd4c3b2a1 || magic == 0xa1b23c4d || magic == 0x4d3cb2a1:
		c.Format = "pcap"
		r, err := pcapgo.NewReader(bufio.NewReader(bytes.NewReader(data)))
		if err != nil {
			return nil, fmt.Errorf("invalid pcap: %w", err)
		}
		return c, readPackets(ctx, c, r, r.LinkType())
	case data[0] == 0x1e || data[0] == '{':
		c.Format = "qlog"
		return c, readQlog(c, data)
	}
	return nil, errors.New("unrecognised format: expected pcap, pcapng or qlog")
}

func sanitize(n string) string {
	n = strings.Map(func(r rune) rune {
		if r < 32 || r == '/' || r == '\\' {
			return '_'
		}
		return r
	}, n)
	if len(n) > 120 {
		n = n[:120]
	}
	return n
}

type source interface {
	ReadPacketData() ([]byte, gopacket.CaptureInfo, error)
}

func readPackets(ctx context.Context, c *Capture, src source, lt layers.LinkType) error {
	var first, last time.Time
	groups := map[string]*Group{}
	for i := 0; ; i++ {
		if i%256 == 0 && ctx.Err() != nil {
			c.Truncated = true
			break
		}
		data, ci, err := src.ReadPacketData()
		if err == io.EOF {
			break
		}
		if err != nil {
			if c.Packets == 0 {
				return fmt.Errorf("read: %w", err)
			}
			c.Truncated = true
			break
		}
		if c.Packets >= MaxPackets {
			c.Truncated = true
			break
		}
		if first.IsZero() {
			first = ci.Timestamp
		}
		last = ci.Timestamp
		c.Packets++
		row := decode(data, lt)
		row.N = c.Packets
		row.T = float64(ci.Timestamp.Sub(first).Microseconds()) / 1000
		row.Length = ci.Length
		if len(data) > 0 {
			row.Hex = hex.EncodeToString(data[:min(len(data), 256)])
		}
		c.Protocols[row.Proto]++
		if row.Conn != "" {
			g, ok := groups[row.Conn]
			if !ok {
				g = &Group{ID: row.Conn, Proto: row.Proto, A: row.Src, B: row.Dst, FirstT: row.T}
				groups[row.Conn] = g
			}
			g.Packets++
			g.Bytes += row.Length
			g.LastT = row.T
		}
		c.Rows = append(c.Rows, row)
	}
	if c.Packets > 0 {
		d := float64(last.Sub(first).Microseconds()) / 1000
		c.DurationMs = &d
	}
	for _, g := range groups {
		c.Connections = append(c.Connections, *g)
	}
	sort.Slice(c.Connections, func(i, j int) bool { return c.Connections[i].Packets > c.Connections[j].Packets })
	return nil
}

func decode(data []byte, lt layers.LinkType) Row {
	pkt := gopacket.NewPacket(data, lt, gopacket.DecodeOptions{Lazy: true, NoCopy: true})
	r := Row{Proto: "other", Info: ""}
	var srcIP, dstIP string
	if nl := pkt.NetworkLayer(); nl != nil {
		f := nl.NetworkFlow()
		srcIP, dstIP = f.Src().String(), f.Dst().String()
		r.Proto = nl.LayerType().String()
	}
	switch tl := pkt.TransportLayer().(type) {
	case *layers.TCP:
		r.Src, r.Dst = fmt.Sprintf("%s:%d", srcIP, tl.SrcPort), fmt.Sprintf("%s:%d", dstIP, tl.DstPort)
		r.Proto = "TCP"
		var flags []string
		for n, set := range map[string]bool{"SYN": tl.SYN, "ACK": tl.ACK, "FIN": tl.FIN, "RST": tl.RST, "PSH": tl.PSH} {
			if set {
				flags = append(flags, n)
			}
		}
		sort.Strings(flags)
		r.Info = fmt.Sprintf("[%s] seq=%d ack=%d win=%d len=%d", strings.Join(flags, ","), tl.Seq, tl.Ack, tl.Window, len(tl.Payload))
		if len(tl.Payload) >= 5 && tl.Payload[0] >= 20 && tl.Payload[0] <= 23 && tl.Payload[1] == 3 {
			r.Proto = "TLS"
			r.Info += " " + tlsInfo(tl.Payload)
		} else if tl.SrcPort == 53 || tl.DstPort == 53 {
			r.Proto = "DNS"
		}
		r.Conn = connKey("tcp", r.Src, r.Dst)
	case *layers.UDP:
		r.Src, r.Dst = fmt.Sprintf("%s:%d", srcIP, tl.SrcPort), fmt.Sprintf("%s:%d", dstIP, tl.DstPort)
		r.Proto = "UDP"
		r.Info = fmt.Sprintf("len=%d", len(tl.Payload))
		switch {
		case tl.SrcPort == 53 || tl.DstPort == 53:
			r.Proto = "DNS"
			if d, ok := pkt.Layer(layers.LayerTypeDNS).(*layers.DNS); ok && len(d.Questions) > 0 {
				r.Info = fmt.Sprintf("%s %s %s", map[bool]string{true: "response", false: "query"}[d.QR], d.Questions[0].Type, string(d.Questions[0].Name))
			}
		default:
			if h, ok := capture.ParseQUICHeader(tl.Payload); ok {
				r.Proto = "QUIC"
				q := &QUIC{Header: h.Form, Type: strp(h.Type), Version: strp(h.Version), DCID: strp(h.DCID), SCID: strp(h.SCID)}
				r.QUIC = q
				r.Info = fmt.Sprintf("%s %s", h.Form, h.Type)
				if h.Version != "" {
					r.Info += " v=" + h.Version
				}
				if h.Form == "short" {
					r.Info += " (protected payload)"
				}
			}
		}
		r.Conn = connKey("udp", r.Src, r.Dst)
	default:
		r.Src, r.Dst = srcIP, dstIP
		if pkt.Layer(layers.LayerTypeICMPv4) != nil || pkt.Layer(layers.LayerTypeICMPv6) != nil {
			r.Proto = "ICMP"
		} else if pkt.Layer(layers.LayerTypeARP) != nil {
			r.Proto = "ARP"
		}
	}
	return r
}

func strp(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func connKey(proto, a, b string) string {
	if a > b {
		a, b = b, a
	}
	return proto + " " + a + " ⇄ " + b
}

func tlsInfo(p []byte) string {
	typ := map[byte]string{20: "ChangeCipherSpec", 21: "Alert", 22: "Handshake", 23: "ApplicationData"}[p[0]]
	if p[0] == 22 && len(p) > 5 {
		if name, ok := map[byte]string{1: "ClientHello", 2: "ServerHello", 11: "Certificate", 4: "NewSessionTicket"}[p[5]]; ok {
			return typ + " " + name
		}
		return typ + " (encrypted or fragmented)"
	}
	return typ
}

func readQlog(c *Capture, data []byte) error {
	evs, _, err := qlogx.Parse(data, "client")
	if err != nil {
		return err
	}
	for i, e := range evs {
		if i >= MaxPackets {
			c.Truncated = true
			break
		}
		if e.Type != "packet_sent" && e.Type != "packet_received" {
			continue
		}
		r := Row{N: len(c.Rows) + 1, T: e.T, Src: e.Src, Dst: e.Dst, Proto: "QUIC", Info: strings.Join(e.Frames, ",")}
		if e.Size != nil {
			r.Length = int(*e.Size)
		}
		r.QUIC = &QUIC{Header: "long", Type: e.PacketType, DCID: e.ConnectionID}
		if e.PacketType != nil && *e.PacketType == "1RTT" {
			r.QUIC.Header = "short"
		}
		r.Conn = "qlog trace"
		c.Rows = append(c.Rows, r)
		c.Protocols["QUIC"]++
	}
	c.Packets = len(c.Rows)
	if c.Packets > 0 {
		d := c.Rows[len(c.Rows)-1].T
		c.DurationMs = &d
		c.Connections = []Group{{ID: "qlog trace", Proto: "QUIC", A: "client", B: "server", Packets: c.Packets, LastT: d}}
	}
	return nil
}

// Filter selects rows.
type Filter struct {
	Proto, Src, Dst  string
	MinSize, MaxSize int
	Offset, Limit    int
}

// Query returns a page of rows matching f.
func (c *Capture) Query(f Filter) (int, []Row) {
	if f.Limit <= 0 || f.Limit > 1000 {
		f.Limit = 200
	}
	var out []Row
	total := 0
	for _, r := range c.Rows {
		if f.Proto != "" && !strings.EqualFold(r.Proto, f.Proto) {
			continue
		}
		if f.Src != "" && !strings.Contains(r.Src, f.Src) {
			continue
		}
		if f.Dst != "" && !strings.Contains(r.Dst, f.Dst) {
			continue
		}
		if f.MinSize > 0 && r.Length < f.MinSize || f.MaxSize > 0 && r.Length > f.MaxSize {
			continue
		}
		if total >= f.Offset && len(out) < f.Limit {
			out = append(out, r)
		}
		total++
	}
	return total, out
}
