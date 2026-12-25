package xmpp

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"html"
	"io"
	"strconv"
	"strings"
)

// JingleCandidate represents a parsed ICE candidate from Jingle <transport>.
type JingleCandidate struct {
	Foundation string
	Component  int
	Protocol   string
	Priority   uint32
	IP         string
	Port       int
	Type       string // host, srflx, relay, prflx
	RelAddr    string
	RelPort    int
	Generation string
	Network    string
}

// PayloadType represents a Jingle <payload-type> entry.
type PayloadType struct {
	ID        int
	Name      string
	ClockRate int
	Channels  int
	Apt       int // for rtx
}

// SsrcGroup represents <ssrc-group semantics="FID|FEC|...">
type SsrcGroup struct {
	Semantics string
	SSRCs     []uint32
}

// JingleOffer holds all parsed parameters from Jicofo's Jingle session-initiate.
type JingleOffer struct {
	SID           string
	Initiator     string
	From          string
	IQID          string
	ColibriWsURL  string
	HasDataChannel bool
	IceUfrag      string
	IcePwd        string
	Fingerprint   string
	HashAlgo      string
	Setup         string
	Candidates    []JingleCandidate
	AudioPTs      []PayloadType
	VideoPTs      []PayloadType
	AudioSSRCs    []uint32
	VideoSSRCs    []uint32
	SsrcGroups    []SsrcGroup
}

// IceServer represents an XEP-0215 <service> STUN/TURN server.
type IceServer struct {
	Type     string // stun, stuns, turn, turns
	Host     string
	Port     int
	Username string
	Password string
	Transport string
}

// RawStanza represents a single top-level XML element from an XMPP WebSocket frame.
type RawStanza struct {
	Name  string
	Attrs map[string]string
	Raw   []byte
}

// ParseStanzas wraps an incoming RFC 7395 WebSocket frame in <stream>...</stream>
// and splits it into individual top-level stanzas.
func ParseStanzas(frame []byte) ([]RawStanza, error) {
	wrapped := make([]byte, 0, len(frame)+32)
	wrapped = append(wrapped, "<stream>"...)
	wrapped = append(wrapped, frame...)
	wrapped = append(wrapped, "</stream>"...)

	dec := xml.NewDecoder(bytes.NewReader(wrapped))
	var out []RawStanza
	depth := 0
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return out, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if depth == 0 && t.Name.Local == "stream" {
				depth++
				continue
			}
			if depth == 1 {
				attrs := make(map[string]string, len(t.Attr))
				for _, a := range t.Attr {
					attrs[a.Name.Local] = a.Value
				}
				raw, err := captureElement(dec, t)
				if err != nil {
					return out, err
				}
				out = append(out, RawStanza{
					Name:  t.Name.Local,
					Attrs: attrs,
					Raw:   raw,
				})
			} else {
				depth++
			}
		case xml.EndElement:
			if depth > 0 {
				depth--
			}
		}
	}
	return out, nil
}

func captureElement(dec *xml.Decoder, start xml.StartElement) ([]byte, error) {
	var buf bytes.Buffer
	enc := xml.NewEncoder(&buf)
	if err := enc.EncodeToken(start); err != nil {
		return nil, err
	}
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		switch tok.(type) {
		case xml.StartElement:
			depth++
		case xml.EndElement:
			depth--
		}
		if err := enc.EncodeToken(tok); err != nil {
			return nil, err
		}
	}
	if err := enc.Flush(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// ParseJingleOffer parses a Jingle session-initiate <iq> stanza.
func ParseJingleOffer(raw []byte) (*JingleOffer, error) {
	dec := xml.NewDecoder(bytes.NewReader(raw))
	offer := &JingleOffer{}
	var curContent string
	var curPT *PayloadType
	var curGroup *SsrcGroup

	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			attrs := attrMap(t.Attr)
			switch t.Name.Local {
			case "iq":
				offer.IQID = attrs["id"]
				offer.From = attrs["from"]
			case "jingle":
				offer.SID = attrs["sid"]
				offer.Initiator = attrs["initiator"]
			case "content":
				curContent = attrs["name"]
				if curContent == "data" {
					offer.HasDataChannel = true
				}
			case "sctpmap":
				offer.HasDataChannel = true
			case "description":
				if media := attrs["media"]; media != "" {
					curContent = media
				}
			case "payload-type":
				id, _ := strconv.Atoi(attrs["id"])
				clock, _ := strconv.Atoi(attrs["clockrate"])
				ch, _ := strconv.Atoi(attrs["channels"])
				curPT = &PayloadType{ID: id, Name: attrs["name"], ClockRate: clock, Channels: ch}
			case "parameter":
				if curPT != nil && attrs["name"] == "apt" {
					curPT.Apt, _ = strconv.Atoi(attrs["value"])
				}
			case "source":
				if ssrc, err := strconv.ParseUint(attrs["ssrc"], 10, 32); err == nil {
					if curContent == "audio" {
						offer.AudioSSRCs = append(offer.AudioSSRCs, uint32(ssrc))
					} else if curContent == "video" {
						offer.VideoSSRCs = append(offer.VideoSSRCs, uint32(ssrc))
					}
				}
			case "ssrc-group":
				curGroup = &SsrcGroup{Semantics: attrs["semantics"]}
			case "transport":
				if ufrag := attrs["ufrag"]; ufrag != "" {
					offer.IceUfrag = ufrag
				}
				if pwd := attrs["pwd"]; pwd != "" {
					offer.IcePwd = pwd
				}
			case "fingerprint":
				offer.HashAlgo = attrs["hash"]
				offer.Setup = attrs["setup"]
				var fp string
				if err := dec.DecodeElement(&fp, &t); err == nil {
					offer.Fingerprint = strings.TrimSpace(fp)
				}
			case "web-socket":
				if u := attrs["url"]; u != "" {
					offer.ColibriWsURL = u
				}
			case "candidate":
				comp, _ := strconv.Atoi(attrs["component"])
				prio, _ := strconv.ParseUint(attrs["priority"], 10, 32)
				port, _ := strconv.Atoi(attrs["port"])
				relPort, _ := strconv.Atoi(attrs["rel-port"])
				offer.Candidates = append(offer.Candidates, JingleCandidate{
					Foundation: attrs["foundation"],
					Component:  comp,
					Protocol:   strings.ToLower(attrs["protocol"]),
					Priority:   uint32(prio),
					IP:         attrs["ip"],
					Port:       port,
					Type:       attrs["type"],
					RelAddr:    attrs["rel-addr"],
					RelPort:    relPort,
					Generation: attrs["generation"],
					Network:    attrs["network"],
				})
			}
			// Handle <source> nested inside <ssrc-group>
			if t.Name.Local == "source" && curGroup != nil {
				if ssrc, err := strconv.ParseUint(attrs["ssrc"], 10, 32); err == nil {
					curGroup.SSRCs = append(curGroup.SSRCs, uint32(ssrc))
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "payload-type":
				if curPT != nil {
					if curContent == "audio" {
						offer.AudioPTs = append(offer.AudioPTs, *curPT)
					} else if curContent == "video" {
						offer.VideoPTs = append(offer.VideoPTs, *curPT)
					}
					curPT = nil
				}
			case "ssrc-group":
				if curGroup != nil {
					offer.SsrcGroups = append(offer.SsrcGroups, *curGroup)
					curGroup = nil
				}
			}
		}
	}
	return offer, nil
}

func attrMap(attrs []xml.Attr) map[string]string {
	m := make(map[string]string, len(attrs))
	for _, a := range attrs {
		m[a.Name.Local] = a.Value
	}
	return m
}

// --- RFC 7395 XMPP Stanza Builders (all top-level stanzas include xmlns="jabber:client") ---

func BuildStreamOpen(domain string) string {
	return fmt.Sprintf(`<open xmlns="urn:ietf:params:xml:ns:xmpp-framing" to="%s" version="1.0"/>`, html.EscapeString(domain))
}

func BuildStreamClose() string {
	return `<close xmlns="urn:ietf:params:xml:ns:xmpp-framing"/>`
}

func BuildSASLAnonymous() string {
	return `<auth xmlns="urn:ietf:params:xml:ns:xmpp-sasl" mechanism="ANONYMOUS"/>`
}

func BuildResourceBind(id, resource string) string {
	return fmt.Sprintf(
		`<iq xmlns="jabber:client" id="%s" type="set"><bind xmlns="urn:ietf:params:xml:ns:xmpp-bind"><resource>%s</resource></bind></iq>`,
		html.EscapeString(id), html.EscapeString(resource),
	)
}

func BuildEnableSM() string {
	return `<enable xmlns="urn:xmpp:sm:3" resume="true"/>`
}

func BuildSMAck(h uint32) string {
	return fmt.Sprintf(`<a xmlns="urn:xmpp:sm:3" h="%d"/>`, h)
}

func BuildSMResume(prevID string, h uint32) string {
	return fmt.Sprintf(`<resume xmlns="urn:xmpp:sm:3" previd="%s" h="%d"/>`, html.EscapeString(prevID), h)
}

func BuildExtDiscoQuery(id, domain string) string {
	return fmt.Sprintf(
		`<iq xmlns="jabber:client" id="%s" to="%s" type="get"><services xmlns="urn:xmpp:extdisco:2"/></iq>`,
		html.EscapeString(id), html.EscapeString(domain),
	)
}

func BuildFocusConferenceIQ(id, focusJID, roomJID string) string {
	return fmt.Sprintf(
		`<iq xmlns="jabber:client" id="%s" to="%s" type="set"><conference xmlns="http://jitsi.org/protocol/focus" room="%s"/></iq>`,
		html.EscapeString(id), html.EscapeString(focusJID), html.EscapeString(roomJID),
	)
}

func BuildMUCPresence(roomJID, endpointID, nick string) string {
	return fmt.Sprintf(
		`<presence xmlns="jabber:client" to="%s/%s"><x xmlns="http://jabber.org/protocol/muc"/><nick xmlns="http://jabber.org/protocol/nick">%s</nick><audiomuted>false</audiomuted><videomuted>false</videomuted><c xmlns="http://jabber.org/protocol/caps" node="http://jitsi.org/jitsimeet" ver="2.1-wrtctun"/></presence>`,
		html.EscapeString(roomJID), html.EscapeString(endpointID), html.EscapeString(nick),
	)
}

func BuildMUCUnavailable(roomJID, endpointID string) string {
	return fmt.Sprintf(
		`<presence xmlns="jabber:client" to="%s/%s" type="unavailable"/>`,
		html.EscapeString(roomJID), html.EscapeString(endpointID),
	)
}

func BuildIQResult(id, to string) string {
	if to != "" {
		return fmt.Sprintf(`<iq xmlns="jabber:client" id="%s" to="%s" type="result"/>`, html.EscapeString(id), html.EscapeString(to))
	}
	return fmt.Sprintf(`<iq xmlns="jabber:client" id="%s" type="result"/>`, html.EscapeString(id))
}

func BuildDiscoInfoResult(id, to, node string) string {
	nodeAttr := ""
	if node != "" {
		nodeAttr = fmt.Sprintf(` node="%s"`, html.EscapeString(node))
	}
	return fmt.Sprintf(
		`<iq xmlns="jabber:client" id="%s" to="%s" type="result"><query xmlns="http://jabber.org/protocol/disco#info"%s>`+
			`<identity category="client" type="web"/>`+
			`<feature var="urn:xmpp:jingle:1"/>`+
			`<feature var="urn:xmpp:jingle:apps:rtp:1"/>`+
			`<feature var="urn:xmpp:jingle:apps:rtp:audio"/>`+
			`<feature var="urn:xmpp:jingle:apps:rtp:video"/>`+
			`<feature var="urn:xmpp:jingle:transports:ice-udp:1"/>`+
			`<feature var="urn:xmpp:jingle:apps:dtls:0"/>`+
			`<feature var="urn:ietf:rfc:5761"/>`+
			`<feature var="urn:ietf:rfc:5888"/>`+
			`<feature var="urn:ietf:rfc:4588"/>`+
			`<feature var="http://jitsi.org/protocol/colibri"/>`+
			`<feature var="https://jitsi.org/meet/jvb/colibri-ws"/>`+
			`<feature var="urn:xmpp:jingle:transports:dtls-sctp:1"/>`+
			`<feature var="http://jitsi.org/protocol/focus"/>`+
			`</query></iq>`,
		html.EscapeString(id), html.EscapeString(to), nodeAttr,
	)
}

func BuildXmppPing(id, to string) string {
	return fmt.Sprintf(`<iq xmlns="jabber:client" id="%s" to="%s" type="get"><ping xmlns="urn:xmpp:ping"/></iq>`, html.EscapeString(id), html.EscapeString(to))
}

func BuildMUCJsonMessage(roomJID, jsonPayload string) string {
	return fmt.Sprintf(
		`<message xmlns="jabber:client" to="%s" type="groupchat"><json-message xmlns="http://jitsi.org/jitmeet">%s</json-message></message>`,
		html.EscapeString(roomJID), html.EscapeString(jsonPayload),
	)
}

// BuildJingleSessionAccept constructs a Jingle session-accept stanza matching Jicofo's offer.
func BuildJingleSessionAccept(
	iqID, to, sid, responder, endpointID, ufrag, pwd, fingerprint, hashAlgo string,
	audioPT int, videoPT int, audioSSRC uint32, videoSSRC uint32,
	twccEnabled bool, localCands []JingleCandidate,
) string {
	var b strings.Builder
	fmt.Fprintf(&b, `<iq xmlns="jabber:client" id="%s" to="%s" type="set">`, html.EscapeString(iqID), html.EscapeString(to))
	fmt.Fprintf(&b, `<jingle xmlns="urn:xmpp:jingle:1" action="session-accept" responder="%s" sid="%s">`, html.EscapeString(responder), html.EscapeString(sid))

	writeTransport := func() {
		fmt.Fprintf(&b, `<transport xmlns="urn:xmpp:jingle:transports:ice-udp:1" ufrag="%s" pwd="%s">`, html.EscapeString(ufrag), html.EscapeString(pwd))
		fmt.Fprintf(&b, `<fingerprint xmlns="urn:xmpp:jingle:apps:dtls:0" hash="%s" setup="active">%s</fingerprint>`, html.EscapeString(hashAlgo), html.EscapeString(fingerprint))
		for _, c := range localCands {
			fmt.Fprintf(&b, `<candidate component="%d" foundation="%s" generation="0" ip="%s" network="1" port="%d" priority="%d" protocol="%s" type="%s"/>`,
				c.Component, html.EscapeString(c.Foundation), html.EscapeString(c.IP), c.Port, c.Priority, html.EscapeString(c.Protocol), html.EscapeString(c.Type))
		}
		b.WriteString(`</transport>`)
	}

	// Audio content
	b.WriteString(`<content creator="responder" name="audio" senders="both">`)
	b.WriteString(`<description xmlns="urn:xmpp:jingle:apps:rtp:1" media="audio">`)
	fmt.Fprintf(&b, `<payload-type channels="2" clockrate="48000" id="%d" name="opus">`, audioPT)
	b.WriteString(`</payload-type>`)
	fmt.Fprintf(&b, `<source xmlns="urn:xmpp:jingle:apps:rtp:ssma:0" ssrc="%d"><parameter name="cname" value="wrtctun-%s"/><parameter name="msid" value="wrtctun-%s-a wrtctun-%s-at"/><ssrc-info xmlns="http://jitsi.org/jitmeet" owner="%s"/></source>`,
		audioSSRC, html.EscapeString(endpointID), html.EscapeString(endpointID), html.EscapeString(endpointID), html.EscapeString(endpointID))
	b.WriteString(`<rtcp-mux/></description>`)
	writeTransport()
	b.WriteString(`</content>`)

	// Video content
	b.WriteString(`<content creator="responder" name="video" senders="both">`)
	b.WriteString(`<description xmlns="urn:xmpp:jingle:apps:rtp:1" media="video">`)
	fmt.Fprintf(&b, `<payload-type clockrate="90000" id="%d" name="VP8">`, videoPT)
	if twccEnabled {
		b.WriteString(`<rtcp-fb xmlns="urn:xmpp:jingle:apps:rtp:rtcp-fb:0" type="goog-remb"/>`)
	}
	b.WriteString(`</payload-type>`)
	fmt.Fprintf(&b, `<source xmlns="urn:xmpp:jingle:apps:rtp:ssma:0" ssrc="%d"><parameter name="cname" value="wrtctun-%s"/><parameter name="msid" value="wrtctun-%s-v wrtctun-%s-vt"/><ssrc-info xmlns="http://jitsi.org/jitmeet" owner="%s"/></source>`,
		videoSSRC, html.EscapeString(endpointID), html.EscapeString(endpointID), html.EscapeString(endpointID), html.EscapeString(endpointID))
	b.WriteString(`<rtcp-mux/></description>`)
	writeTransport()
	b.WriteString(`</content>`)

	b.WriteString(`</jingle></iq>`)
	return b.String()
}

func BuildJingleSourceRemove(iqID, to, sid string, audioSSRC, videoSSRC uint32) string {
	return fmt.Sprintf(
		`<iq xmlns="jabber:client" id="%s" to="%s" type="set"><jingle xmlns="urn:xmpp:jingle:1" action="source-remove" sid="%s"><content name="audio"><description xmlns="urn:xmpp:jingle:apps:rtp:1" media="audio"><source xmlns="urn:xmpp:jingle:apps:rtp:ssma:0" ssrc="%d"/></description></content><content name="video"><description xmlns="urn:xmpp:jingle:apps:rtp:1" media="video"><source xmlns="urn:xmpp:jingle:apps:rtp:ssma:0" ssrc="%d"/></description></content></jingle></iq>`,
		html.EscapeString(iqID), html.EscapeString(to), html.EscapeString(sid), audioSSRC, videoSSRC,
	)
}

func BuildJingleSessionTerminate(iqID, to, sid string) string {
	return fmt.Sprintf(
		`<iq xmlns="jabber:client" id="%s" to="%s" type="set"><jingle xmlns="urn:xmpp:jingle:1" action="session-terminate" sid="%s"><reason><success/></reason></jingle></iq>`,
		html.EscapeString(iqID), html.EscapeString(to), html.EscapeString(sid),
	)
}
