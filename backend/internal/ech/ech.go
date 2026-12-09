// Package ech builds and parses Encrypted Client Hello configuration structures
// (RFC 9849 §4). All HPKE cryptography is performed by Go's crypto/tls; this
// package only serialises the public ECHConfig and generates an X25519 key pair
// with crypto/ecdh.
package ech

import (
	"crypto/ecdh"
	"crypto/rand"
	"crypto/tls"
	"encoding/binary"
	"errors"
	"fmt"

	"golang.org/x/crypto/cryptobyte"
)

const (
	VersionDraft13 = 0xfe0d // the ECHConfig version used by RFC 9849

	KEMX25519HKDFSHA256 = 0x0020
	KDFHKDFSHA256       = 0x0001
	AEADAES128GCM       = 0x0001
	AEADChaCha20Poly    = 0x0003
)

// KeySet is an ECH server key with its serialised ECHConfig.
type KeySet struct {
	ConfigID   uint8
	PublicName string
	Config     []byte // one serialised ECHConfig
	ConfigList []byte // ECHConfigList containing Config (what clients and DNS use)
	PrivateKey []byte // X25519 private key bytes
}

// Generate creates an X25519 HPKE key and an ECHConfig for publicName.
func Generate(configID uint8, publicName string) (*KeySet, error) {
	if publicName == "" || len(publicName) > 255 {
		return nil, errors.New("invalid public name")
	}
	priv, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	var b cryptobyte.Builder
	b.AddUint16(VersionDraft13)
	b.AddUint16LengthPrefixed(func(b *cryptobyte.Builder) {
		b.AddUint8(configID)
		b.AddUint16(KEMX25519HKDFSHA256)
		b.AddUint16LengthPrefixed(func(b *cryptobyte.Builder) { b.AddBytes(priv.PublicKey().Bytes()) })
		b.AddUint16LengthPrefixed(func(b *cryptobyte.Builder) {
			b.AddUint16(KDFHKDFSHA256)
			b.AddUint16(AEADAES128GCM)
			b.AddUint16(KDFHKDFSHA256)
			b.AddUint16(AEADChaCha20Poly)
		})
		b.AddUint8(0) // maximum_name_length: 0 lets the client apply its default padding
		b.AddUint8LengthPrefixed(func(b *cryptobyte.Builder) { b.AddBytes([]byte(publicName)) })
		b.AddUint16(0) // no extensions
	})
	cfg, err := b.Bytes()
	if err != nil {
		return nil, err
	}
	list := make([]byte, 2+len(cfg))
	binary.BigEndian.PutUint16(list, uint16(len(cfg)))
	copy(list[2:], cfg)
	return &KeySet{ConfigID: configID, PublicName: publicName, Config: cfg, ConfigList: list, PrivateKey: priv.Bytes()}, nil
}

// ServerKeys returns the crypto/tls representation.
func (k *KeySet) ServerKeys() []tls.EncryptedClientHelloKey {
	return []tls.EncryptedClientHelloKey{{Config: k.Config, PrivateKey: k.PrivateKey, SendAsRetry: true}}
}

// Config is a parsed ECHConfig (public parts only).
type Config struct {
	Version      string   `json:"version"`
	ConfigID     uint8    `json:"configId"`
	PublicName   string   `json:"publicName"`
	KEM          string   `json:"kem"`
	CipherSuites []string `json:"cipherSuites"`
	MaxNameLen   uint8    `json:"maximumNameLength"`
	Supported    bool     `json:"supported"` // version recognised by this parser
}

// ParseList parses an ECHConfigList. Unknown versions are skipped but reported.
func ParseList(data []byte) ([]Config, error) {
	s := cryptobyte.String(data)
	var list cryptobyte.String
	if !s.ReadUint16LengthPrefixed(&list) || !s.Empty() {
		return nil, errors.New("malformed ECHConfigList")
	}
	var out []Config
	for !list.Empty() {
		var version uint16
		var body cryptobyte.String
		if !list.ReadUint16(&version) || !list.ReadUint16LengthPrefixed(&body) {
			return nil, errors.New("malformed ECHConfig")
		}
		c := Config{Version: fmt.Sprintf("0x%04x", version)}
		if version != VersionDraft13 {
			out = append(out, c)
			continue
		}
		var kem uint16
		var pub, suites, name, exts cryptobyte.String
		if !body.ReadUint8(&c.ConfigID) || !body.ReadUint16(&kem) || !body.ReadUint16LengthPrefixed(&pub) ||
			!body.ReadUint16LengthPrefixed(&suites) || !body.ReadUint8(&c.MaxNameLen) ||
			!body.ReadUint8LengthPrefixed(&name) || !body.ReadUint16LengthPrefixed(&exts) {
			return nil, errors.New("malformed ECHConfigContents")
		}
		c.Supported = true
		c.KEM = kemName(kem)
		c.PublicName = string(name)
		for !suites.Empty() {
			var kdf, aead uint16
			if !suites.ReadUint16(&kdf) || !suites.ReadUint16(&aead) {
				return nil, errors.New("malformed cipher suites")
			}
			c.CipherSuites = append(c.CipherSuites, kdfName(kdf)+"/"+aeadName(aead))
		}
		out = append(out, c)
	}
	return out, nil
}

func kemName(id uint16) string {
	switch id {
	case 0x0010:
		return "DHKEM(P-256, HKDF-SHA256)"
	case 0x0011:
		return "DHKEM(P-384, HKDF-SHA384)"
	case 0x0012:
		return "DHKEM(P-521, HKDF-SHA512)"
	case 0x0020:
		return "DHKEM(X25519, HKDF-SHA256)"
	case 0x0021:
		return "DHKEM(X448, HKDF-SHA512)"
	}
	return fmt.Sprintf("KEM 0x%04x", id)
}

func kdfName(id uint16) string {
	switch id {
	case 1:
		return "HKDF-SHA256"
	case 2:
		return "HKDF-SHA384"
	case 3:
		return "HKDF-SHA512"
	}
	return fmt.Sprintf("KDF 0x%04x", id)
}

func aeadName(id uint16) string {
	switch id {
	case 1:
		return "AES-128-GCM"
	case 2:
		return "AES-256-GCM"
	case 3:
		return "ChaCha20Poly1305"
	}
	return fmt.Sprintf("AEAD 0x%04x", id)
}
