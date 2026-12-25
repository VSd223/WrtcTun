package proto

import (
	"bytes"
	"testing"
)

func TestClientTagFromIPv4(t *testing.T) {
	if got := ClientTagFromIPv4([4]byte{172, 112, 224, 5}); got != 0xE005 {
		t.Fatalf("expected 0xE005, got 0x%04X", got)
	}
	if got := ClientTagFromIPv4([4]byte{172, 112, 224, 7}); got != 0xE007 {
		t.Fatalf("expected 0xE007, got 0x%04X", got)
	}
}

func TestASTPSealOpenWithVP8Headroom(t *testing.T) {
	cipher, err := NewASTPCipher("secret-pass-2026")
	if err != nil {
		t.Fatal(err)
	}
	tag := ClientTagFromIPv4([4]byte{172, 112, 224, 5})
	ipPkt := []byte{0x45, 0x00, 0x00, 0x28, 0x12, 0x34, 0x40, 0x00, 0x40, 0x06, 0, 0, 172, 112, 224, 5, 1, 1, 1, 1}

	buf, err := cipher.SealWithHeadroom(VP8ASTPPrefixLen, tag, ipPkt)
	if err != nil {
		t.Fatal(err)
	}
	WriteVP8Prefix(buf, 0x1234)

	// Receiver strips VP8 descriptor and validates 20-byte VP8 frame header
	frame, ok := StripVP8PayloadDescriptor(buf)
	if !ok {
		t.Fatal("StripVP8PayloadDescriptor failed")
	}
	if !IsValidVP8FrameHeader(frame) {
		t.Fatal("IsValidVP8FrameHeader returned false")
	}
	tagged := frame[VP8FrameHeaderLen:]

	// Foreign client tag must be rejected in O(1) without decrypting
	if _, _, err := cipher.OpenTagged(tagged, 0xE007, false); err != ErrTagMismatch {
		t.Fatalf("expected ErrTagMismatch, got %v", err)
	}

	gotTag, pt, err := cipher.OpenTagged(tagged, tag, false)
	if err != nil {
		t.Fatal(err)
	}
	if gotTag != tag || !bytes.Equal(pt, ipPkt) {
		t.Fatalf("decrypted mismatch: tag=0x%04X", gotTag)
	}
}

func TestMicroBatchPackUnpack(t *testing.T) {
	p1 := []byte{0x45, 0x00, 0x00, 0x14, 1, 2, 3, 4}
	p2 := []byte{0x60, 0x00, 0x00, 0x00, 5, 6, 7, 8, 9}

	single := PackBatch([][]byte{p1})
	if single[0] == VideoBatchMarker {
		t.Fatal("single packet should not have batch marker")
	}
	out1, err := UnpackBatch(single)
	if err != nil || len(out1) != 1 || !bytes.Equal(out1[0], p1) {
		t.Fatalf("single unpack failed: %v", err)
	}

	multi := PackBatch([][]byte{p1, p2})
	if multi[0] != VideoBatchMarker {
		t.Fatal("multi packet batch must start with 0x00")
	}
	out2, err := UnpackBatch(multi)
	if err != nil || len(out2) != 2 || !bytes.Equal(out2[0], p1) || !bytes.Equal(out2[1], p2) {
		t.Fatalf("multi unpack failed: %v", err)
	}
}

func TestUnicastDiscoveryEd25519(t *testing.T) {
	pub, priv := DeriveServerSigningKey("my-secret")
	suf := ComputeServerSuffix(pub, "room_abc123")
	if len(suf) != 4 {
		t.Fatalf("expected 4 hex chars suffix, got %q", suf)
	}
	sig := SignBeacon(priv, "nonce-999", "ab12"+suf)
	if !VerifyBeacon(pub, "nonce-999", "ab12"+suf, sig) {
		t.Fatal("expected valid beacon signature")
	}
	if VerifyBeacon(pub, "nonce-wrong", "ab12"+suf, sig) {
		t.Fatal("expected invalid signature for wrong nonce")
	}
}
