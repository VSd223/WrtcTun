package proto

import (
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"

	"golang.org/x/crypto/chacha20poly1305"
)

const (
	// ASTPNonceSize is 12 bytes for ChaCha20-Poly1305.
	ASTPNonceSize = chacha20poly1305.NonceSize
	// ASTPTagSize is 16 bytes for Poly1305 MAC.
	ASTPTagSize = chacha20poly1305.Overhead
	// ASTPClientTagSize is 2 bytes Big-Endian ((ip[2] << 8) | ip[3]).
	ASTPClientTagSize = 2
	// VideoBatchMarker distinguishes a micro-batch (0x00) from IPv4 (0x4x) / IPv6 (0x6x).
	VideoBatchMarker byte = 0x00
	// TagUntagged is used for control/discovery frames before IP assignment.
	TagUntagged uint16 = 0x0000
)

var (
	ErrPacketTooShort = errors.New("astp: packet too short")
	ErrTagMismatch    = errors.New("astp: client tag mismatch")
	ErrInvalidBatch   = errors.New("astp: invalid micro-batch")
)

// ClientTagFromIPv4 computes the deterministic 2-byte tag from the lower 2 octets of IPv4:
// client_tag = (ip[2] << 8) | ip[3]. For 172.112.224.5 -> 0xE005.
func ClientTagFromIPv4(ip4 [4]byte) uint16 {
	return (uint16(ip4[2]) << 8) | uint16(ip4[3])
}

// ASTPCipher wraps ChaCha20-Poly1305 AEAD for tunnel packets.
type ASTPCipher struct {
	aead cipher.AEAD
	key  [32]byte
}

// NewASTPCipher derives a 32-byte key from password/PSK using domain-separated SHA-256.
func NewASTPCipher(password string) (*ASTPCipher, error) {
	h := sha256.New()
	h.Write([]byte("wrtctun:astp:v1:"))
	h.Write([]byte(password))
	var key [32]byte
	copy(key[:], h.Sum(nil))
	aead, err := chacha20poly1305.New(key[:])
	if err != nil {
		return nil, err
	}
	return &ASTPCipher{aead: aead, key: key}, nil
}

// NewASTPCipherFromKey creates a cipher directly from a 32-byte key.
func NewASTPCipherFromKey(key [32]byte) (*ASTPCipher, error) {
	aead, err := chacha20poly1305.New(key[:])
	if err != nil {
		return nil, err
	}
	return &ASTPCipher{aead: aead, key: key}, nil
}

// SealWithHeadroom allocates a single buffer with headroom bytes reserved at the front
// (e.g. VP8ASTPPrefixLen = 26, or 0 for Colibri-WS), writes clientTag (if headroom >= 2)
// into the last 2 bytes of headroom, and encrypts plaintext in-place:
// [headroom (VP8 desc 4B + VP8 hdr 20B + client_tag 2B)][nonce 12B][ciphertext][tag 16B].
func (c *ASTPCipher) SealWithHeadroom(headroom int, clientTag uint16, plaintext []byte) ([]byte, error) {
	total := headroom + ASTPNonceSize + len(plaintext) + ASTPTagSize
	buf := make([]byte, headroom+ASTPNonceSize, total)
	if headroom >= ASTPClientTagSize {
		binary.BigEndian.PutUint16(buf[headroom-ASTPClientTagSize:headroom], clientTag)
	}
	nonce := buf[headroom : headroom+ASTPNonceSize]
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	var aad [2]byte
	binary.BigEndian.PutUint16(aad[:], clientTag)
	out := c.aead.Seal(buf, nonce, plaintext, aad[:])
	return out, nil
}

// OpenTagged decrypts an ASTP envelope that starts with [client_tag (2B)][nonce (12B)][ciphertext+tag].
func (c *ASTPCipher) OpenTagged(tagged []byte, expectedTag uint16, allowUntagged bool) (uint16, []byte, error) {
	if len(tagged) < ASTPClientTagSize+ASTPNonceSize+ASTPTagSize {
		return 0, nil, ErrPacketTooShort
	}
	tag := binary.BigEndian.Uint16(tagged[:2])
	if tag != expectedTag && !(allowUntagged && tag == TagUntagged) {
		return tag, nil, ErrTagMismatch
	}
	nonce := tagged[2 : 2+ASTPNonceSize]
	ct := tagged[2+ASTPNonceSize:]
	var aad [2]byte
	binary.BigEndian.PutUint16(aad[:], tag)
	pt, err := c.aead.Open(nil, nonce, ct, aad[:])
	if err != nil {
		return tag, nil, err
	}
	return tag, pt, nil
}

// OpenAnyTag reads the 2-byte tag and decrypts with that tag as AAD (used on server side).
func (c *ASTPCipher) OpenAnyTag(tagged []byte) (uint16, []byte, error) {
	if len(tagged) < ASTPClientTagSize+ASTPNonceSize+ASTPTagSize {
		return 0, nil, ErrPacketTooShort
	}
	tag := binary.BigEndian.Uint16(tagged[:2])
	nonce := tagged[2 : 2+ASTPNonceSize]
	ct := tagged[2+ASTPNonceSize:]
	var aad [2]byte
	binary.BigEndian.PutUint16(aad[:], tag)
	pt, err := c.aead.Open(nil, nonce, ct, aad[:])
	if err != nil {
		return tag, nil, err
	}
	return tag, pt, nil
}

// PackBatch packs 1 or more IP packets.
// If len(packets) == 1, returns packets[0] directly (starts with 0x4x or 0x6x).
// If len(packets) > 1, returns [0x00][len1:u16 BE][pkt1][len2:u16 BE][pkt2]...
func PackBatch(packets [][]byte) []byte {
	if len(packets) == 0 {
		return nil
	}
	if len(packets) == 1 {
		return packets[0]
	}
	total := 1
	for _, p := range packets {
		total += 2 + len(p)
	}
	out := make([]byte, 1, total)
	out[0] = VideoBatchMarker
	var lenBuf [2]byte
	for _, p := range packets {
		binary.BigEndian.PutUint16(lenBuf[:], uint16(len(p)))
		out = append(out, lenBuf[:]...)
		out = append(out, p...)
	}
	return out
}

// UnpackBatch decodes either a single IP packet (0x4x / 0x6x) or a micro-batch (0x00...).
func UnpackBatch(payload []byte) ([][]byte, error) {
	if len(payload) == 0 {
		return nil, ErrInvalidBatch
	}
	if payload[0] != VideoBatchMarker {
		return [][]byte{payload}, nil
	}
	pos := 1
	var pkts [][]byte
	for pos < len(payload) {
		if pos+2 > len(payload) {
			return nil, fmt.Errorf("%w: truncated length at %d", ErrInvalidBatch, pos)
		}
		n := int(binary.BigEndian.Uint16(payload[pos : pos+2]))
		pos += 2
		if n == 0 || pos+n > len(payload) {
			return nil, fmt.Errorf("%w: invalid item length %d at %d", ErrInvalidBatch, n, pos)
		}
		pkts = append(pkts, payload[pos:pos+n])
		pos += n
	}
	if len(pkts) == 0 {
		return nil, ErrInvalidBatch
	}
	return pkts, nil
}
