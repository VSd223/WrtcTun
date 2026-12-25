package proto

import "bytes"

const (
	// VP8DescriptorLen is 4 bytes: [0x90, 0x80, 0x80|(picID>>8), picID&0xFF].
	VP8DescriptorLen = 4
	// VP8FrameHeaderLen is 20 bytes (10B VP8 keyframe 1080p header + 10B tail magic).
	VP8FrameHeaderLen = 20
	// VP8ASTPPrefixLen is 4 + 20 + 2 = 26 bytes.
	VP8ASTPPrefixLen = VP8DescriptorLen + VP8FrameHeaderLen + ASTPClientTagSize

	// OpusSilencePayload is the 3-byte Opus DTX silence frame sent every 20ms.
	OpusSilenceLen = 3
)

// OpusSilenceFrame is the standard Opus silence frame (0xf8, 0xff, 0xfe).
var OpusSilenceFrame = []byte{0xf8, 0xff, 0xfe}

// VP8HeaderTailMagic is the 10-byte tail signature inside the 20-byte VP8 frame header.
var VP8HeaderTailMagic = [10]byte{0x57, 0x52, 0x54, 0x43, 0x54, 0x55, 0x4e, 0x31, 0x00, 0x01}

// VP8Keyframe1080pHeader is the 20-byte self-contained VP8 keyframe header (1920x1080).
// Every packet is marked as a keyframe (P=0, 0x30) so JVB's Vp8AdaptiveTrackProjectionContext
// never stalls waiting for a keyframe on single UDP packet loss, and 1920x1080 prevents
// JVB BitrateController from throttling bitrate.
var VP8Keyframe1080pHeader = [VP8FrameHeaderLen]byte{
	0x30, 0x01, 0x00, // 3-byte frame tag: keyframe (P=0), version=0, show_frame=1
	0x9d, 0x01, 0x2a, // VP8 keyframe start code
	0x80, 0x07, // width: 1920 (0x0780 LE)
	0x38, 0x04, // height: 1080 (0x0438 LE)
	0x57, 0x52, 0x54, 0x43, 0x54, 0x55, 0x4e, 0x31, 0x00, 0x01, // VP8HeaderTailMagic
}

// VideoWarmupPayload is sent by client to probe bidirectional VP8 RTP readiness.
var VideoWarmupPayload = [16]byte{
	0x00, 0xFF, 0xFF, 0x00, 0x57, 0x52, 0x54, 0x43,
	0x57, 0x41, 0x52, 0x4D, 0x55, 0x50, 0x00, 0x00,
}

// VideoWarmupAckPayload is returned by server upon decrypting the first client video frame.
var VideoWarmupAckPayload = [16]byte{
	0x00, 0xFF, 0xFF, 0x01, 0x57, 0x52, 0x54, 0x43,
	0x57, 0x41, 0x52, 0x4D, 0x41, 0x43, 0x4B, 0x01,
}

// IsVideoWarmupProbe checks if decrypted payload is a warmup probe or ack.
func IsVideoWarmupProbe(pt []byte) (isWarmup bool, isAck bool) {
	if len(pt) == 16 && pt[0] == 0x00 && pt[1] == 0xFF && pt[2] == 0xFF {
		if pt[3] == 0x01 && bytes.Equal(pt, VideoWarmupAckPayload[:]) {
			return true, true
		}
		if pt[3] == 0x00 && bytes.Equal(pt, VideoWarmupPayload[:]) {
			return true, false
		}
	}
	return false, false
}

// WriteVP8Prefix writes the 4-byte RFC 7741 VP8 descriptor and 20-byte VP8 1080p keyframe header
// into the first 24 bytes of a preallocated VP8ASTPPrefixLen (26-byte) headroom buffer.
// Bytes [24:26] already hold client_tag written by SealWithHeadroom.
func WriteVP8Prefix(buf []byte, picID uint16) {
	pic := picID & 0x7FFF
	buf[0] = 0x90 // X=1, S=1
	buf[1] = 0x80 // I=1 (PictureID present)
	buf[2] = 0x80 | byte(pic>>8)
	buf[3] = byte(pic & 0xFF)
	copy(buf[4:24], VP8Keyframe1080pHeader[:])
}

// BuildVP8KeepalivePacket creates a valid 24-byte empty VP8 keepalive RTP payload.
func BuildVP8KeepalivePacket(picID uint16) []byte {
	buf := make([]byte, VP8DescriptorLen+VP8FrameHeaderLen)
	WriteVP8Prefix(buf, picID)
	return buf
}

// StripVP8PayloadDescriptor parses and strips an RFC 7741 VP8 Payload Descriptor of arbitrary length.
func StripVP8PayloadDescriptor(payload []byte) ([]byte, bool) {
	if len(payload) < 1 {
		return nil, false
	}
	b0 := payload[0]
	idx := 1
	if b0&0x80 != 0 { // X=1: extension byte present
		if idx >= len(payload) {
			return nil, false
		}
		ext := payload[idx]
		idx++
		if ext&0x80 != 0 { // I=1: PictureID present
			if idx >= len(payload) {
				return nil, false
			}
			if payload[idx]&0x80 != 0 { // M=1: 15-bit PictureID (2 bytes)
				idx += 2
			} else {
				idx += 1
			}
		}
		if ext&0x40 != 0 { // L=1: TL0PICIDX (1 byte)
			idx++
		}
		if ext&0x20 != 0 || ext&0x10 != 0 { // T=1 or K=1: TID/Y/KEYIDX (1 byte)
			idx++
		}
	}
	if idx > len(payload) {
		return nil, false
	}
	return payload[idx:], true
}

// IsValidVP8FrameHeader checks the 20-byte VP8 frame header and tail magic.
// Accepts both 0x30 (keyframe) and 0x31 (interframe) for compatibility.
func IsValidVP8FrameHeader(frame []byte) bool {
	if len(frame) < VP8FrameHeaderLen {
		return false
	}
	if frame[0] != 0x30 && frame[0] != 0x31 {
		return false
	}
	return bytes.Equal(frame[10:20], VP8HeaderTailMagic[:])
}
