package proto

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
)

// ColibriEnvelope wraps control and fallback data messages on Colibri-WS and XMPP MUC <json-message>.
type ColibriEnvelope struct {
	ColibriClass string          `json:"colibriClass"`
	To           string          `json:"to,omitempty"`
	From         string          `json:"from,omitempty"`
	MsgPayload   json.RawMessage `json:"msgPayload"`
}

// WrtcMessage represents all typed signaling/control/fallback messages inside EndpointMessage.
type WrtcMessage struct {
	Type        string   `json:"type"`
	ClientNonce string   `json:"client_nonce,omitempty"`
	VideoSSRC   *uint32  `json:"video_ssrc,omitempty"`
	Mode        string   `json:"mode,omitempty"`
	ServerID    string   `json:"server_id,omitempty"`
	Signature   string   `json:"signature,omitempty"`
	Data        string   `json:"data,omitempty"`
	Stalled     *bool    `json:"stalled,omitempty"`
	SDP         string   `json:"sdp,omitempty"`
	Candidates  []string `json:"candidates,omitempty"`
	Candidate   string   `json:"candidate,omitempty"`
	RelayAddr   string   `json:"relay_addr,omitempty"`
}

const (
	MsgTypeDiscover     = "e2ee-ping"
	MsgTypeBeacon       = "e2ee-ack"
	MsgTypeAstp         = "ReceiverAudioSubscription"
	MsgTypeAstpBatch    = "dominant-speaker-stats"
	MsgTypeVideoRxStall = "video-rx-stall"
	MsgTypePing         = "keepalive"
	MsgTypePong         = "keepalive-ack"
)

// AuthRequest is sent inside an ASTP-encrypted control envelope (with TagUntagged)
// once the client discovers the server and establishes DTLS-SRTP or Colibri-WS.
type AuthRequest struct {
	ClientID        string `json:"client_id"`
	WorkerID        int    `json:"worker_id,omitempty"`
	ResumeSessionID string `json:"resume_session_id,omitempty"`
	PreferWS        bool   `json:"prefer_ws,omitempty"`
	TxOnly          bool   `json:"tx_only,omitempty"`
	RelayAddr       string `json:"relay_addr,omitempty"`
	DevicePass      string `json:"device_pass,omitempty"`
}

// AuthResponse is returned by the server with assigned tunnel IP, DNS, and WRTC_TUN_MTU.
type AuthResponse struct {
	OK        bool   `json:"ok"`
	Error     string `json:"error,omitempty"`
	SessionID string `json:"session_id"`
	TunIP     string `json:"tun_ip"`
	Gateway   string `json:"gateway"`
	Mask      string `json:"mask"`
	DNS       string `json:"dns"`
	MTU       int    `json:"mtu"`
	ClientTag uint16 `json:"client_tag"`
}

// ComputeServerSuffix computes the deterministic 4-hex-char suffix:
// hex(SHA256(server_pub_key_bytes || conference_id)[0..2]).
func ComputeServerSuffix(pubKey ed25519.PublicKey, conferenceID string) string {
	h := sha256.New()
	h.Write(pubKey)
	h.Write([]byte(conferenceID))
	sum := h.Sum(nil)
	return strings.ToLower(hex.EncodeToString(sum[:2]))
}

// SignBeacon signs (clientNonce + serverID) with the server's Ed25519 private key.
func SignBeacon(privKey ed25519.PrivateKey, clientNonce, serverID string) string {
	msg := clientNonce + serverID
	sig := ed25519.Sign(privKey, []byte(msg))
	return base64.StdEncoding.EncodeToString(sig)
}

// VerifyBeacon verifies the server's Ed25519 signature in a Beacon message.
func VerifyBeacon(pubKey ed25519.PublicKey, clientNonce, serverID, sigB64 string) bool {
	sig, err := base64.StdEncoding.DecodeString(sigB64)
	if err != nil || len(sig) != ed25519.SignatureSize {
		return false
	}
	msg := clientNonce + serverID
	return ed25519.Verify(pubKey, []byte(msg), sig)
}

// DeriveServerSigningKey derives a deterministic Ed25519 keypair from the shared tunnel password
// so both client and server know the server's public key without external PKI.
func DeriveServerSigningKey(password string) (ed25519.PublicKey, ed25519.PrivateKey) {
	h := sha256.New()
	h.Write([]byte("wrtctun:ed25519:v1:"))
	h.Write([]byte(password))
	seed := h.Sum(nil)
	priv := ed25519.NewKeyFromSeed(seed)
	pub := priv.Public().(ed25519.PublicKey)
	return pub, priv
}

// NewEndpointMessage builds a ColibriEndpointMessage JSON payload addressed to `to`.
func NewEndpointMessage(to string, msg WrtcMessage) ([]byte, error) {
	payload, err := json.Marshal(msg)
	if err != nil {
		return nil, err
	}
	env := ColibriEnvelope{
		ColibriClass: "EndpointMessage",
		To:           to,
		MsgPayload:   payload,
	}
	return json.Marshal(env)
}

// ParseEndpointMessage decodes a ColibriEndpointMessage JSON payload.
func ParseEndpointMessage(raw []byte) (from string, to string, msg WrtcMessage, ok bool) {
	var env ColibriEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return "", "", WrtcMessage{}, false
	}
	if env.ColibriClass != "EndpointMessage" || len(env.MsgPayload) == 0 {
		return "", "", WrtcMessage{}, false
	}
	if err := json.Unmarshal(env.MsgPayload, &msg); err != nil {
		return "", "", WrtcMessage{}, false
	}
	return env.From, env.To, msg, true
}

// ReceiverVideoConstraintsJSON builds JVB's ReceiverVideoConstraints message (maxHeight=1080).
func ReceiverVideoConstraintsJSON(maxHeight int, assumedBps uint64) []byte {
	return []byte(fmt.Sprintf(
		`{"colibriClass":"ReceiverVideoConstraints","defaultConstraints":{"maxHeight":%d},"assumedBandwidthBps":%d}`,
		maxHeight, assumedBps,
	))
}

// SourceVideoTypeJSON announces "videoType": "desktop" to JVB.
func SourceVideoTypeJSON() []byte {
	return []byte(`{"colibriClass":"SourceVideoTypeMessage","videoType":"desktop"}`)
}
