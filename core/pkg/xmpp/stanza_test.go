package xmpp

import (
	"strings"
	"testing"
)

func TestRFC7395StanzasHaveJabberClientXmlns(t *testing.T) {
	cases := []string{
		BuildResourceBind("id1", "ep1"),
		BuildMUCPresence("r@muc.meet.jitsi", "ep1", "Гость 123"),
		BuildMUCUnavailable("r@muc.meet.jitsi", "ep1"),
		BuildFocusConferenceIQ("id2", "focus.meet.jitsi", "r@muc.meet.jitsi"),
		BuildMUCJsonMessage("r@muc.meet.jitsi", `{"type":"keepalive"}`),
	}
	for i, s := range cases {
		if !strings.Contains(s, `xmlns="jabber:client"`) {
			t.Fatalf("stanza %d missing xmlns=\"jabber:client\": %s", i, s)
		}
	}
}

func TestParseMultiStanzaAndJingleOffer(t *testing.T) {
	frame := `<iq from="focus.meet.jitsi/focus" id="j1" to="user@meet.jitsi/ep1" type="set">` +
		`<jingle xmlns="urn:xmpp:jingle:1" action="session-initiate" initiator="focus.meet.jitsi/focus" sid="sid123">` +
		`<content name="audio"><description xmlns="urn:xmpp:jingle:apps:rtp:1" media="audio">` +
		`<payload-type id="111" name="opus" clockrate="48000" channels="2"/>` +
		`<source ssrc="1001"/>` +
		`</description>` +
		`<transport xmlns="urn:xmpp:jingle:transports:ice-udp:1" ufrag="u1" pwd="p1">` +
		`<fingerprint hash="sha-256" setup="actpass">AA:BB:CC</fingerprint>` +
		`<web-socket xmlns="http://jitsi.org/protocol/colibri" url="wss://jvb.example/colibri-ws/abc"/>` +
		`<candidate component="1" foundation="f1" ip="89.169.16.6" port="10002" priority="2130706431" protocol="udp" type="host"/>` +
		`</transport></content>` +
		`<content name="video"><description xmlns="urn:xmpp:jingle:apps:rtp:1" media="video">` +
		`<payload-type id="100" name="VP8" clockrate="90000"/>` +
		`<ssrc-group semantics="FID"><source ssrc="2001"/><source ssrc="2002"/></ssrc-group>` +
		`</description></content>` +
		`</jingle></iq><r xmlns="urn:xmpp:sm:3"/>`

	stanzas, err := ParseStanzas([]byte(frame))
	if err != nil {
		t.Fatalf("ParseStanzas: %v", err)
	}
	if len(stanzas) != 2 || stanzas[0].Name != "iq" || stanzas[1].Name != "r" {
		t.Fatalf("unexpected stanzas: %+v", stanzas)
	}
	offer, err := ParseJingleOffer(stanzas[0].Raw)
	if err != nil {
		t.Fatalf("ParseJingleOffer: %v", err)
	}
	if offer.SID != "sid123" || offer.ColibriWsURL != "wss://jvb.example/colibri-ws/abc" {
		t.Fatalf("unexpected offer: %+v", offer)
	}
	if offer.IceUfrag != "u1" || offer.IcePwd != "p1" || len(offer.Candidates) != 1 || offer.Candidates[0].Port != 10002 {
		t.Fatalf("unexpected ICE fields: %+v", offer)
	}
	if len(offer.SsrcGroups) != 1 || offer.SsrcGroups[0].Semantics != "FID" || len(offer.SsrcGroups[0].SSRCs) != 2 {
		t.Fatalf("unexpected SSRC groups: %+v", offer.SsrcGroups)
	}

	acc := BuildJingleSessionAccept("a1", offer.From, offer.SID, "r/ep1", "ep1", "lu", "lp", "DD:EE", "sha-256", 111, 100, 3001, 4001, true, nil)
	if !strings.Contains(acc, `<ssrc-info xmlns="http://jitsi.org/jitmeet" owner="ep1"/>`) {
		t.Fatalf("session-accept missing ssrc-info: %s", acc)
	}
}
