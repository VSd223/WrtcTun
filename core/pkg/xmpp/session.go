package xmpp

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"log"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
	"wrtctun/pkg/config"
	"wrtctun/pkg/providers"
)

var (
	ErrNoServerInRoom = errors.New("xmpp: target server not found in MUC room")
	ErrSessionClosed  = errors.New("xmpp: session closed")
)

// Session handles XMPP-over-WebSocket (RFC 7395 + XEP-0198) signaling.
type Session struct {
	info       *providers.RoomBootstrapInfo
	cfg        config.WrtcConfig
	endpointID string
	domain     string
	mucDomain  string
	roomJID    string
	fullJID    string

	conn      *websocket.Conn
	remoteIP  string
	sendCh    chan string
	closeOnce sync.Once
	doneCh    chan struct{}

	// XEP-0198 Stream Management
	smEnabled bool
	smID      string
	inboundH  atomic.Uint32

	// State channels
	openCh       chan struct{}
	saslOKCh     chan struct{}
	saslErrCh    chan error
	bindOKCh     chan struct{}
	confPreCh    chan struct{}
	selfPresCh   chan struct{}
	jingleCh     chan *JingleOffer
	iceServersCh chan []IceServer
	jsonMsgCh    chan []byte

	mu        sync.RWMutex
	occupants map[string]struct{}
	iceSvrs   []IceServer
}

// NewEndpointID generates an 8-hex-char endpoint ID. If suffix4 is non-empty (4 hex chars),
// it sets the lower 2 bytes to suffix4 (used by the server for Unicast Discovery).
func NewEndpointID(suffix4 string) string {
	var b [4]byte
	_, _ = rand.Read(b[:])
	prefix := strings.ToLower(hex.EncodeToString(b[:2]))
	if len(suffix4) == 4 {
		return prefix + strings.ToLower(suffix4)
	}
	return strings.ToLower(hex.EncodeToString(b[:]))
}

// Connect establishes the XMPP WebSocket, authenticates via SASL ANONYMOUS,
// binds resource, enables XEP-0198 SM, and joins the MUC room.
func Connect(ctx context.Context, info *providers.RoomBootstrapInfo, cfg config.WrtcConfig, endpointID string) (*Session, error) {
	if endpointID == "" {
		endpointID = NewEndpointID("")
	}
	domain := info.Domain
	mucDomain := "conference." + domain
	if info.Kind == providers.ProviderKonturTalk {
		mucDomain = "muc.meet.jitsi"
		domain = "meet.jitsi"
	}

	s := &Session{
		info:         info,
		cfg:          cfg,
		endpointID:   endpointID,
		domain:       domain,
		mucDomain:    mucDomain,
		roomJID:      fmt.Sprintf("%s@%s", strings.ToLower(info.ConferenceID), mucDomain),
		sendCh:       make(chan string, 1024),
		doneCh:       make(chan struct{}),
		openCh:       make(chan struct{}, 8),
		saslOKCh:     make(chan struct{}, 2),
		saslErrCh:    make(chan error, 2),
		bindOKCh:     make(chan struct{}, 2),
		confPreCh:    make(chan struct{}, 2),
		selfPresCh:   make(chan struct{}, 2),
		jingleCh:     make(chan *JingleOffer, 4),
		iceServersCh: make(chan []IceServer, 2),
		jsonMsgCh:    make(chan []byte, 1024),
		occupants:    make(map[string]struct{}),
	}

	if err := s.dialWebSocket(ctx, info.PrimaryWssURL); err != nil {
		if info.FallbackWssURL != "" && info.FallbackWssURL != info.PrimaryWssURL {
			if err2 := s.dialWebSocket(ctx, info.FallbackWssURL); err2 != nil {
				return nil, fmt.Errorf("primary (%v) & fallback (%w)", err, err2)
			}
		} else {
			return nil, err
		}
	}

	go s.ioLoop()

	hsCtx, cancel := context.WithTimeout(ctx, cfg.XmppHandshakeTimeout)
	defer cancel()

	if err := s.handshake(hsCtx); err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}

func (s *Session) EndpointID() string { return s.endpointID }
func (s *Session) RoomJID() string    { return s.roomJID }
func (s *Session) RemoteIP() string   { return s.remoteIP }
func (s *Session) Done() <-chan struct{} { return s.doneCh }
func (s *Session) JsonMessages() <-chan []byte { return s.jsonMsgCh }

func (s *Session) Occupants() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]string, 0, len(s.occupants))
	for ep := range s.occupants {
		out = append(out, ep)
	}
	return out
}

func (s *Session) HasServerWithSuffix(suffix4 string) (string, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	suf := strings.ToLower(suffix4)
	for ep := range s.occupants {
		if ep == s.endpointID {
			continue
		}
		if strings.HasSuffix(strings.ToLower(ep), suf) {
			return ep, true
		}
	}
	return "", false
}

func (s *Session) IceServers() []IceServer {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]IceServer, len(s.iceSvrs))
	copy(out, s.iceSvrs)
	return out
}

func (s *Session) dialWebSocket(ctx context.Context, rawURL string) error {
	u, err := url.Parse(rawURL)
	if err != nil {
		return err
	}
	host := u.Hostname()
	port := u.Port()
	if port == "" {
		port = "443"
	}

	dialer := websocket.Dialer{
		Subprotocols:     []string{"xmpp"},
		ReadBufferSize:   65536,
		WriteBufferSize:  65536,
		HandshakeTimeout: s.cfg.HTTPConnectTimeout,
		Jar:              s.info.Profile.CookieJar,
		NetDialTLSContext: func(dCtx context.Context, network, addr string) (net.Conn, error) {
			tcpConn, err := providers.DialTCPWithPortHop(dCtx, net.JoinHostPort(host, port), s.cfg.TCPPortHopAttempts, s.cfg.TCPPortHopTimeout)
			if err != nil {
				return nil, err
			}
			if ra, ok := tcpConn.RemoteAddr().(*net.TCPAddr); ok {
				s.remoteIP = ra.IP.String()
			}
			tlsConn := tls.Client(tcpConn, &tls.Config{
				ServerName:         host,
				MinVersion:         tls.VersionTLS12,
				NextProtos:         []string{"http/1.1"},
				InsecureSkipVerify: s.cfg.InsecureTLS,
			})
			if err := tlsConn.HandshakeContext(dCtx); err != nil {
				tcpConn.Close()
				return nil, err
			}
			return tlsConn, nil
		},
	}

	hdr := http.Header{}
	hdr.Set("User-Agent", s.info.Profile.UserAgent)
	hdr.Set("Origin", "https://"+s.info.Domain)
	hdr.Set("Accept-Language", s.info.Profile.AcceptLanguage)

	conn, _, err := dialer.DialContext(ctx, rawURL, hdr)
	if err != nil {
		return err
	}
	s.conn = conn
	return nil
}

func (s *Session) Send(stanza string) error {
	select {
	case <-s.doneCh:
		return ErrSessionClosed
	case s.sendCh <- stanza:
		return nil
	}
}

func (s *Session) SendJsonMessage(jsonPayload string) error {
	return s.Send(BuildMUCJsonMessage(s.roomJID, jsonPayload))
}

func (s *Session) handshake(ctx context.Context) error {
	// 1. Open stream
	if err := s.Send(BuildStreamOpen(s.domain)); err != nil {
		return err
	}
	select {
	case <-s.openCh:
	case <-ctx.Done():
		return fmt.Errorf("xmpp open timeout: %w", ctx.Err())
	}

	// 2. SASL ANONYMOUS
	if err := s.Send(BuildSASLAnonymous()); err != nil {
		return err
	}
	select {
	case <-s.saslOKCh:
	case err := <-s.saslErrCh:
		return err
	case <-ctx.Done():
		return fmt.Errorf("xmpp sasl timeout: %w", ctx.Err())
	}

	// 3. Restart stream after SASL
	if err := s.Send(BuildStreamOpen(s.domain)); err != nil {
		return err
	}
	select {
	case <-s.openCh:
	case <-ctx.Done():
		return fmt.Errorf("xmpp post-sasl open timeout: %w", ctx.Err())
	}

	// 4. Resource Bind
	if err := s.Send(BuildResourceBind("_bind_auth_2", s.endpointID)); err != nil {
		return err
	}
	select {
	case <-s.bindOKCh:
	case <-ctx.Done():
		return fmt.Errorf("xmpp bind timeout: %w", ctx.Err())
	}

	// 5. XEP-0198 Stream Management + XEP-0215 extdisco
	_ = s.Send(BuildEnableSM())
	_ = s.Send(BuildExtDiscoQuery("extdisco_1", s.domain))

	// 6. StandardJitsi pre-allocates conference before MUC and waits for focus result; KonturTalk joins MUC first
	if s.info.PreAllocateBeforeMC {
		_ = s.Send(BuildFocusConferenceIQ("conf_pre_"+s.endpointID, "focus."+s.domain, s.roomJID))
		select {
		case <-s.confPreCh:
		case <-time.After(5 * time.Second):
		case <-ctx.Done():
			return fmt.Errorf("xmpp focus pre-allocate timeout: %w", ctx.Err())
		}
	}

	if err := s.Send(BuildMUCPresence(s.roomJID, s.endpointID, s.info.Profile.DisplayName)); err != nil {
		return err
	}
	select {
	case <-s.selfPresCh:
	case <-ctx.Done():
		return fmt.Errorf("xmpp MUC join timeout: %w", ctx.Err())
	}

	return nil
}

// WaitJingleOffer waits for Jicofo's session-initiate.
// If expectedServerSuffix != "" and no server with that suffix appears within 4s, returns ErrNoServerInRoom.
// For KonturTalk (PreAllocateBeforeMC == false), sends a fallback focus IQ after 4s if offer hasn't arrived.
func (s *Session) WaitJingleOffer(ctx context.Context, expectedServerSuffix string) (*JingleOffer, error) {
	fourSec := time.NewTimer(4 * time.Second)
	defer fourSec.Stop()
	sentFocusFallback := false

	for {
		select {
		case offer := <-s.jingleCh:
			return offer, nil
		case <-fourSec.C:
			if expectedServerSuffix != "" {
				if _, ok := s.HasServerWithSuffix(expectedServerSuffix); !ok {
					return nil, ErrNoServerInRoom
				}
			}
			if !s.info.PreAllocateBeforeMC && !sentFocusFallback {
				sentFocusFallback = true
				_ = s.Send(BuildFocusConferenceIQ("conf_fb_"+s.endpointID, "focus."+s.domain, s.roomJID))
			}
		case <-s.doneCh:
			return nil, ErrSessionClosed
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

// LeaveRoom gracefully removes sources, terminates Jingle, leaves MUC, and waits 120ms before closing.
func (s *Session) LeaveRoom(sid, initiator string, audioSSRC, videoSSRC uint32) {
	if sid != "" && initiator != "" {
		_ = s.Send(BuildJingleSourceRemove("sr_"+s.endpointID, initiator, sid, audioSSRC, videoSSRC))
		_ = s.Send(BuildJingleSessionTerminate("term_"+s.endpointID, initiator, sid))
	}
	_ = s.Send(BuildMUCUnavailable(s.roomJID, s.endpointID))
	time.Sleep(120 * time.Millisecond)
	_ = s.Send(BuildStreamClose())
	time.Sleep(30 * time.Millisecond)
	s.Close()
}

func (s *Session) Close() {
	s.closeOnce.Do(func() {
		close(s.doneCh)
		if s.conn != nil {
			_ = s.conn.Close()
		}
	})
}

func (s *Session) ioLoop() {
	defer s.Close()
	errCh := make(chan error, 1)

	// Writer goroutine (sole writer to gorilla/websocket.Conn)
	go func() {
		pingTicker := time.NewTicker(25 * time.Second)
		defer pingTicker.Stop()
		for {
			select {
			case <-s.doneCh:
				return
			case msg := <-s.sendCh:
				_ = s.conn.SetWriteDeadline(time.Now().Add(s.cfg.WsWriteTimeout))
				if err := s.conn.WriteMessage(websocket.TextMessage, []byte(msg)); err != nil {
					log.Printf("[XMPP] write err: %v", err)
					errCh <- err
					return
				}
			case <-pingTicker.C:
				_ = s.Send(BuildXmppPing("ping_"+s.endpointID, s.domain))
			}
		}
	}()

	for {
		select {
		case <-s.doneCh:
			return
		case <-errCh:
			return
		default:
		}
		_, data, err := s.conn.ReadMessage()
		if err != nil {
			log.Printf("[XMPP] read err: %v", err)
			return
		}
		stanzas, err := ParseStanzas(data)
		if err != nil {
			continue
		}
		for _, st := range stanzas {
			s.handleStanza(st)
		}
	}
}

func (s *Session) handleStanza(st RawStanza) {
	switch st.Name {
	case "open":
		select {
		case s.openCh <- struct{}{}:
		default:
		}
	case "success":
		select {
		case s.saslOKCh <- struct{}{}:
		default:
		}
	case "failure":
		select {
		case s.saslErrCh <- fmt.Errorf("xmpp sasl failure: %s", string(st.Raw)):
		default:
		}
	case "enabled":
		s.inboundH.Store(0)
		s.smEnabled = true
		s.smID = st.Attrs["id"]
	case "r":
		if s.smEnabled {
			_ = s.Send(BuildSMAck(s.inboundH.Load()))
		}
	case "iq":
		if s.smEnabled {
			s.inboundH.Add(1)
		}
		s.handleIQ(st)
	case "close":
		log.Printf("[XMPP] stream close: %s", string(st.Raw))
		s.Close()
	default:
		if st.Name == "error" {
			log.Printf("[XMPP] stanza %s: %s", st.Name, string(st.Raw))
		}
	case "presence":
		if s.smEnabled {
			s.inboundH.Add(1)
		}
		s.handlePresence(st)
	case "message":
		if s.smEnabled {
			s.inboundH.Add(1)
		}
		s.handleMessage(st)
	}
}

func (s *Session) handleIQ(st RawStanza) {
	iqType := st.Attrs["type"]
	id := st.Attrs["id"]
	from := st.Attrs["from"]
	rawStr := string(st.Raw)

	if iqType == "error" {
		log.Printf("[XMPP] IQ error (%s): %s", id, rawStr)
		return
	}

	if iqType == "result" {
		if strings.HasPrefix(id, "conf_pre_") {
			select {
			case s.confPreCh <- struct{}{}:
			default:
			}
		}
		if id == "_bind_auth_2" || strings.Contains(rawStr, "<jid>") {
			select {
			case s.bindOKCh <- struct{}{}:
			default:
			}
		}
		if strings.HasPrefix(id, "extdisco_") || strings.Contains(rawStr, "urn:xmpp:extdisco:2") {
			svrs := parseExtDisco(st.Raw)
			if len(svrs) > 0 {
				s.mu.Lock()
				s.iceSvrs = svrs
				s.mu.Unlock()
				select {
				case s.iceServersCh <- svrs:
				default:
				}
			}
		}
		return
	}

	if iqType == "get" && strings.Contains(rawStr, "urn:xmpp:ping") {
		_ = s.Send(BuildIQResult(id, from))
		return
	}
	if iqType == "get" && strings.Contains(rawStr, "http://jabber.org/protocol/disco#info") {
		node := ""
		if idx := strings.Index(rawStr, `node="`); idx >= 0 {
			rest := rawStr[idx+6:]
			if end := strings.IndexByte(rest, '"'); end >= 0 {
				node = rest[:end]
			}
		} else if idx := strings.Index(rawStr, `node='`); idx >= 0 {
			rest := rawStr[idx+6:]
			if end := strings.IndexByte(rest, '\''); end >= 0 {
				node = rest[:end]
			}
		}
		_ = s.Send(BuildDiscoInfoResult(id, from, node))
		return
	}

	if iqType == "set" && strings.Contains(rawStr, "session-initiate") {
		offer, err := ParseJingleOffer(st.Raw)
		if err == nil && offer.SID != "" {
			// Acknowledge IQ receipt
			_ = s.Send(BuildIQResult(id, from))
			select {
			case s.jingleCh <- offer:
			default:
			}
		}
	}
}

func (s *Session) handlePresence(st RawStanza) {
	from := st.Attrs["from"]
	pType := st.Attrs["type"]
	rawStr := string(st.Raw)
	if pType == "error" {
		log.Printf("[XMPP] Presence error: %s", rawStr)
		return
	}
	ep := from
	if slash := strings.LastIndexByte(from, '/'); slash >= 0 {
		ep = from[slash+1:]
	}
	if ep != "" {
		s.mu.Lock()
		if pType == "unavailable" {
			delete(s.occupants, ep)
		} else {
			s.occupants[ep] = struct{}{}
		}
		s.mu.Unlock()
	}
	if strings.Contains(rawStr, `code="110"`) || strings.Contains(rawStr, `code='110'`) || ep == s.endpointID {
		select {
		case s.selfPresCh <- struct{}{}:
		default:
		}
	}
}

func (s *Session) handleMessage(st RawStanza) {
	rawStr := string(st.Raw)
	if !strings.Contains(rawStr, "json-message") {
		return
	}
	type jsonMsg struct {
		Body string `xml:"json-message"`
	}
	var jm jsonMsg
	if err := xml.Unmarshal(st.Raw, &jm); err == nil && jm.Body != "" {
		unescaped := html.UnescapeString(jm.Body)
		select {
		case s.jsonMsgCh <- []byte(unescaped):
		default:
		}
	}
}

func parseExtDisco(raw []byte) []IceServer {
	dec := xml.NewDecoder(bytes.NewReader(raw))
	var out []IceServer
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		if se, ok := tok.(xml.StartElement); ok && se.Name.Local == "service" {
			a := attrMap(se.Attr)
			port, _ := strconv.Atoi(a["port"])
			out = append(out, IceServer{
				Type:      strings.ToLower(a["type"]),
				Host:      a["host"],
				Port:      port,
				Username:  a["username"],
				Password:  a["password"],
				Transport: strings.ToLower(a["transport"]),
			})
		}
	}
	return out
}
