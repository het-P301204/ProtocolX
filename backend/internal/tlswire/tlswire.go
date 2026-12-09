// Package tlswire observes TLS at the record layer from the bytes an endpoint
// actually sends and receives. It reports only what a passive observer could
// also read (record headers, plaintext handshake messages before encryption,
// ClientHello/ServerHello fields); encrypted records are reported as opaque.
package tlswire

import (
	"encoding/binary"
	"fmt"
	"net"
	"sync"
	"time"

	"golang.org/x/crypto/cryptobyte"
)

// Chunk is one Read or Write on a connection.
type Chunk struct {
	At   time.Time
	Out  bool // written by this endpoint
	Data []byte
}

// Tap wraps a net.Conn and records every chunk (bounded).
type Tap struct {
	net.Conn
	mu       sync.Mutex
	Chunks   []Chunk
	Accepted time.Time
	limit    int
	size     int
}

func NewTap(c net.Conn) *Tap { return &Tap{Conn: c, Accepted: time.Now(), limit: 1 << 20} }

func (t *Tap) record(out bool, b []byte) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.size >= t.limit {
		return
	}
	n := min(len(b), t.limit-t.size)
	t.Chunks = append(t.Chunks, Chunk{At: time.Now(), Out: out, Data: append([]byte(nil), b[:n]...)})
	t.size += n
}

func (t *Tap) Read(b []byte) (int, error) {
	n, err := t.Conn.Read(b)
	if n > 0 {
		t.record(false, b[:n])
	}
	return n, err
}

func (t *Tap) Write(b []byte) (int, error) {
	n, err := t.Conn.Write(b)
	if n > 0 {
		t.record(true, b[:n])
	}
	return n, err
}

// Snapshot returns a copy of the chunks.
func (t *Tap) Snapshot() []Chunk {
	t.mu.Lock()
	defer t.mu.Unlock()
	return append([]Chunk(nil), t.Chunks...)
}

// Record is a reassembled TLS record.
type Record struct {
	At        time.Time
	Out       bool
	Type      uint8 // 20 ccs, 21 alert, 22 handshake, 23 application_data
	Version   uint16
	Length    int
	Encrypted bool
	Messages  []string // plaintext handshake message names, if readable
	Hello     *Hello
}

// Hello holds passive-visible ClientHello / ServerHello fields.
type Hello struct {
	Kind              string   `json:"kind"`
	SNI               string   `json:"sni,omitempty"`
	ALPN              []string `json:"alpn,omitempty"`
	SupportedVersions []string `json:"supportedVersions,omitempty"`
	Groups            []string `json:"groups,omitempty"`
	KeyShares         []string `json:"keyShares,omitempty"`
	CipherSuite       string   `json:"cipherSuite,omitempty"`
	HasECH            bool     `json:"hasECH"`
	ECHType           string   `json:"echType,omitempty"` // outer | inner
	SelectedVersion   string   `json:"selectedVersion,omitempty"`
	SelectedGroup     string   `json:"selectedGroup,omitempty"`
	HelloRetryRequest bool     `json:"helloRetryRequest,omitempty"`
}

// Records reassembles each direction's byte stream into TLS records. A
// direction is considered encrypted after it sends ChangeCipherSpec (TLS 1.2)
// or, for TLS 1.3, after the ServerHello (record type 23 is always opaque).
func Records(chunks []Chunk) []Record {
	var out []Record
	for _, dir := range []bool{true, false} {
		var buf []byte
		var times []time.Time // time each buffered byte offset's chunk arrived
		var offs []int
		for _, c := range chunks {
			if c.Out != dir {
				continue
			}
			offs = append(offs, len(buf))
			times = append(times, c.At)
			buf = append(buf, c.Data...)
		}
		at := func(off int) time.Time {
			t := times[0]
			for i, o := range offs {
				if o <= off {
					t = times[i]
				}
			}
			return t
		}
		encrypted := false
		for p := 0; p+5 <= len(buf); {
			typ := buf[p]
			if typ < 20 || typ > 24 {
				break // not TLS (or desynchronised)
			}
			ver := binary.BigEndian.Uint16(buf[p+1:])
			l := int(binary.BigEndian.Uint16(buf[p+3:]))
			if p+5+l > len(buf) {
				break
			}
			body := buf[p+5 : p+5+l]
			r := Record{At: at(p), Out: dir, Type: typ, Version: ver, Length: l}
			switch typ {
			case 20:
				encrypted = true
			case 23:
				r.Encrypted = true
			case 22:
				if encrypted {
					r.Encrypted = true
				} else {
					r.Messages, r.Hello = handshake(body)
				}
			}
			out = append(out, r)
			p += 5 + l
		}
	}
	// sort by time, stable
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j].At.Before(out[j-1].At); j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

var hrrRandom = [32]byte{0xCF, 0x21, 0xAD, 0x74, 0xE5, 0x9A, 0x61, 0x11, 0xBE, 0x1D, 0x8C, 0x02, 0x1E, 0x65, 0xB8, 0x91,
	0xC2, 0xA2, 0x11, 0x16, 0x7A, 0xBB, 0x8C, 0x5E, 0x07, 0x9E, 0x09, 0xE2, 0xC8, 0xA8, 0x33, 0x9C}

func handshake(body []byte) ([]string, *Hello) {
	var msgs []string
	var hello *Hello
	s := cryptobyte.String(body)
	for !s.Empty() {
		var typ uint8
		var msg cryptobyte.String
		if !s.ReadUint8(&typ) || !s.ReadUint24LengthPrefixed(&msg) {
			break
		}
		name := HandshakeName(typ)
		switch typ {
		case 1:
			hello = parseClientHello(msg)
		case 2:
			hello = parseServerHello(msg)
			if hello != nil && hello.HelloRetryRequest {
				name = "hello_retry_request"
			}
		}
		msgs = append(msgs, name)
	}
	return msgs, hello
}

// HandshakeName maps TLS handshake message types to names.
func HandshakeName(t uint8) string {
	switch t {
	case 1:
		return "client_hello"
	case 2:
		return "server_hello"
	case 4:
		return "new_session_ticket"
	case 8:
		return "encrypted_extensions"
	case 11:
		return "certificate"
	case 12:
		return "server_key_exchange"
	case 13:
		return "certificate_request"
	case 14:
		return "server_hello_done"
	case 15:
		return "certificate_verify"
	case 16:
		return "client_key_exchange"
	case 20:
		return "finished"
	}
	return fmt.Sprintf("handshake_%d", t)
}

func parseClientHello(m cryptobyte.String) *Hello {
	h := &Hello{Kind: "client_hello"}
	var ver uint16
	var random, sid, suites, comp, exts cryptobyte.String
	if !m.ReadUint16(&ver) || !m.ReadBytes((*[]byte)(&random), 32) || !m.ReadUint8LengthPrefixed(&sid) ||
		!m.ReadUint16LengthPrefixed(&suites) || !m.ReadUint8LengthPrefixed(&comp) {
		return h
	}
	if !m.ReadUint16LengthPrefixed(&exts) {
		return h
	}
	for !exts.Empty() {
		var et uint16
		var ed cryptobyte.String
		if !exts.ReadUint16(&et) || !exts.ReadUint16LengthPrefixed(&ed) {
			break
		}
		switch et {
		case 0: // server_name
			var list cryptobyte.String
			if ed.ReadUint16LengthPrefixed(&list) {
				var nt uint8
				var name cryptobyte.String
				if list.ReadUint8(&nt) && list.ReadUint16LengthPrefixed(&name) && nt == 0 {
					h.SNI = string(name)
				}
			}
		case 10: // supported_groups
			var list cryptobyte.String
			if ed.ReadUint16LengthPrefixed(&list) {
				for !list.Empty() {
					var g uint16
					if !list.ReadUint16(&g) {
						break
					}
					h.Groups = append(h.Groups, GroupName(g))
				}
			}
		case 16: // ALPN
			var list cryptobyte.String
			if ed.ReadUint16LengthPrefixed(&list) {
				for !list.Empty() {
					var p cryptobyte.String
					if !list.ReadUint8LengthPrefixed(&p) {
						break
					}
					h.ALPN = append(h.ALPN, string(p))
				}
			}
		case 43: // supported_versions
			var list cryptobyte.String
			if ed.ReadUint8LengthPrefixed(&list) {
				for !list.Empty() {
					var v uint16
					if !list.ReadUint16(&v) {
						break
					}
					h.SupportedVersions = append(h.SupportedVersions, VersionName(v))
				}
			}
		case 51: // key_share
			var list cryptobyte.String
			if ed.ReadUint16LengthPrefixed(&list) {
				for !list.Empty() {
					var g uint16
					var k cryptobyte.String
					if !list.ReadUint16(&g) || !list.ReadUint16LengthPrefixed(&k) {
						break
					}
					h.KeyShares = append(h.KeyShares, fmt.Sprintf("%s (%d bytes)", GroupName(g), len(k)))
				}
			}
		case 0xfe0d: // encrypted_client_hello
			h.HasECH = true
			if len(ed) > 0 {
				if ed[0] == 0 {
					h.ECHType = "outer"
				} else {
					h.ECHType = "inner"
				}
			}
		}
	}
	return h
}

func parseServerHello(m cryptobyte.String) *Hello {
	h := &Hello{Kind: "server_hello"}
	var ver, suite uint16
	var random []byte
	var sid, exts cryptobyte.String
	var comp uint8
	if !m.ReadUint16(&ver) || !m.ReadBytes(&random, 32) || !m.ReadUint8LengthPrefixed(&sid) ||
		!m.ReadUint16(&suite) || !m.ReadUint8(&comp) {
		return h
	}
	h.HelloRetryRequest = [32]byte(random) == hrrRandom
	h.CipherSuite = CipherName(suite)
	h.SelectedVersion = VersionName(ver)
	if !m.ReadUint16LengthPrefixed(&exts) {
		return h
	}
	for !exts.Empty() {
		var et uint16
		var ed cryptobyte.String
		if !exts.ReadUint16(&et) || !exts.ReadUint16LengthPrefixed(&ed) {
			break
		}
		switch et {
		case 43:
			var v uint16
			if ed.ReadUint16(&v) {
				h.SelectedVersion = VersionName(v)
			}
		case 51:
			var g uint16
			if ed.ReadUint16(&g) {
				h.SelectedGroup = GroupName(g)
			}
		}
	}
	return h
}

// GroupName maps TLS named groups (IANA registry) to names.
func GroupName(g uint16) string {
	switch g {
	case 23:
		return "secp256r1"
	case 24:
		return "secp384r1"
	case 25:
		return "secp521r1"
	case 29:
		return "x25519"
	case 30:
		return "x448"
	case 512:
		return "MLKEM512"
	case 513:
		return "MLKEM768"
	case 514:
		return "MLKEM1024"
	case 4587:
		return "SecP256r1MLKEM768"
	case 4588:
		return "X25519MLKEM768"
	case 4589:
		return "SecP384r1MLKEM1024"
	}
	if g&0x0f0f == 0x0a0a {
		return "GREASE"
	}
	return fmt.Sprintf("0x%04x", g)
}

// IsHybridPQ reports whether a group name is a hybrid post-quantum group.
func IsHybridPQ(name string) bool {
	return name == "X25519MLKEM768" || name == "SecP256r1MLKEM768" || name == "SecP384r1MLKEM1024"
}

// VersionName maps protocol versions.
func VersionName(v uint16) string {
	switch v {
	case 0x0301:
		return "TLS 1.0"
	case 0x0302:
		return "TLS 1.1"
	case 0x0303:
		return "TLS 1.2"
	case 0x0304:
		return "TLS 1.3"
	}
	if v&0x0f0f == 0x0a0a {
		return "GREASE"
	}
	return fmt.Sprintf("0x%04x", v)
}

// CipherName maps a few common suites; falls back to hex.
func CipherName(s uint16) string {
	switch s {
	case 0x1301:
		return "TLS_AES_128_GCM_SHA256"
	case 0x1302:
		return "TLS_AES_256_GCM_SHA384"
	case 0x1303:
		return "TLS_CHACHA20_POLY1305_SHA256"
	case 0xc02b:
		return "TLS_ECDHE_ECDSA_WITH_AES_128_GCM_SHA256"
	case 0xc02c:
		return "TLS_ECDHE_ECDSA_WITH_AES_256_GCM_SHA384"
	case 0xc02f:
		return "TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256"
	case 0xc030:
		return "TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384"
	case 0xcca8:
		return "TLS_ECDHE_RSA_WITH_CHACHA20_POLY1305_SHA256"
	case 0xcca9:
		return "TLS_ECDHE_ECDSA_WITH_CHACHA20_POLY1305_SHA256"
	}
	return fmt.Sprintf("0x%04x", s)
}

// ContentTypeName names a record content type.
func ContentTypeName(t uint8) string {
	switch t {
	case 20:
		return "change_cipher_spec"
	case 21:
		return "alert"
	case 22:
		return "handshake"
	case 23:
		return "application_data"
	}
	return fmt.Sprintf("type_%d", t)
}
