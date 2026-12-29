package tunnel

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"wrtctun/pkg/proto"
)

func TestClientStoreSinglePassAuth(t *testing.T) {
	s := &ClientStore{
		path:        filepath.Join(t.TempDir(), "clients.json"),
		clients:     make(map[string]*ManagedClient),
		lastSnap:    make(map[string]uint64),
		passCiphers: make(map[string]*proto.ASTPCipher),
	}

	c := s.Create("phone-1", "wrtc://jitsi.postgrespro.ru/test1", "turn_postgres", 4, 0, 0, 0, 0, "never", "secret123")
	if c.Pass != "secret123" {
		t.Fatalf("expected Pass=secret123, got %q", c.Pass)
	}

	reqBytes, _ := json.Marshal(proto.AuthRequest{ClientID: "android-hw-1"})
	goodCipher, err := proto.NewASTPCipher("secret123")
	if err != nil {
		t.Fatal(err)
	}
	goodPkt, err := sealRTPDirect(goodCipher, proto.TagUntagged, reqBytes, 1, 0x11223344)
	if err != nil {
		t.Fatal(err)
	}

	// Valid password -> matched & allowed
	_, mID, req, matched, allowed, reason := s.AuthenticateDirectPacket(goodPkt)
	if !matched || !allowed || mID != c.ID || req.ClientID != "android-hw-1" || reason != "" {
		t.Fatalf("expected auth ok, got matched=%v allowed=%v mID=%q req=%+v reason=%q", matched, allowed, mID, req, reason)
	}

	// Wrong password -> not matched
	badCipher, _ := proto.NewASTPCipher("wrongpass")
	badPkt, _ := sealRTPDirect(badCipher, proto.TagUntagged, reqBytes, 1, 0x11223344)
	_, _, _, matched, allowed, _ = s.AuthenticateDirectPacket(badPkt)
	if matched || allowed {
		t.Fatalf("expected wrong password to fail, got matched=%v allowed=%v", matched, allowed)
	}

	// Edit password -> old fails, new succeeds
	updated, ok := s.Update(c.ID, "phone-1", c.RoomURL, c.Mode, c.Workers, c.LimitGB, c.ExpiresAt, c.MaxDevices, c.ResetPeriod, "newpass999")
	if !ok || updated.Pass != "newpass999" {
		t.Fatalf("expected updated pass, got ok=%v pass=%q", ok, updated.Pass)
	}
	_, _, _, matched, allowed, _ = s.AuthenticateDirectPacket(goodPkt)
	if matched || allowed {
		t.Fatalf("expected old password to fail after edit")
	}
	newCipher, _ := proto.NewASTPCipher("newpass999")
	newPkt, _ := sealRTPDirect(newCipher, proto.TagUntagged, reqBytes, 1, 0x11223344)
	_, _, _, matched, allowed, _ = s.AuthenticateDirectPacket(newPkt)
	if !matched || !allowed {
		t.Fatalf("expected new password to succeed after edit")
	}

	// Disable client -> matched, but not allowed
	s.Toggle(c.ID)
	_, _, _, matched, allowed, reason = s.AuthenticateDirectPacket(newPkt)
	if !matched || allowed || reason == "" {
		t.Fatalf("expected disabled client rejection, got matched=%v allowed=%v reason=%q", matched, allowed, reason)
	}
}
