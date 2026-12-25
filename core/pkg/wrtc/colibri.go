package wrtc

import (
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"net"
	"net/http"
	"net/url"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
	"wrtctun/pkg/config"
	"wrtctun/pkg/proto"
	"wrtctun/pkg/providers"
	"wrtctun/pkg/xmpp"
)

// ColibriChannel manages the Colibri-WS control & fallback data plane,
// with automatic background reconnect and XMPP MUC <json-message> fallback.
type ColibriChannel struct {
	wsURL   string
	origin  string
	cfg     config.WrtcConfig
	profile *providers.BrowserProfile
	xmpp    *xmpp.Session

	mu       sync.Mutex
	conn     *websocket.Conn
	wsOpen   atomic.Bool
	lastRxMs atomic.Int64
	cachedIP string

	sendCh    chan []byte
	closeOnce sync.Once
	doneCh    chan struct{}

	onMsg func(from string, msg proto.WrtcMessage)
}

func NewColibriChannel(
	wsURL, origin string,
	cfg config.WrtcConfig,
	profile *providers.BrowserProfile,
	xmppSess *xmpp.Session,
	onMsg func(from string, msg proto.WrtcMessage),
) *ColibriChannel {
	c := &ColibriChannel{
		wsURL:   wsURL,
		origin:  origin,
		cfg:     cfg,
		profile: profile,
		xmpp:    xmppSess,
		sendCh:  make(chan []byte, 4096),
		doneCh:  make(chan struct{}),
		onMsg:   onMsg,
	}
	c.lastRxMs.Store(time.Now().UnixMilli())
	return c
}

func (c *ColibriChannel) IsOpen() bool { return c.wsOpen.Load() }

func (c *ColibriChannel) LastRxAge() time.Duration {
	return time.Duration(time.Now().UnixMilli()-c.lastRxMs.Load()) * time.Millisecond
}

// Start launches the Colibri-WS connection/reconnect loop and XMPP MUC json-message reader.
func (c *ColibriChannel) Start(ctx context.Context) {
	if c.wsURL != "" {
		go c.wsLoop(ctx)
	}
	if c.xmpp != nil {
		go c.xmppFallbackLoop(ctx)
	}
}

func (c *ColibriChannel) SendEndpointMsg(to string, msg proto.WrtcMessage) error {
	raw, err := proto.NewEndpointMessage(to, msg)
	if err != nil {
		return err
	}
	if c.wsOpen.Load() {
		select {
		case c.sendCh <- raw:
			return nil
		case <-c.doneCh:
			return net.ErrClosed
		case <-time.After(50 * time.Millisecond):
			return net.ErrClosed
		}
	}
	// Fallback to XMPP MUC <json-message> only when Colibri-WS is closed
	if c.xmpp != nil {
		return c.xmpp.SendJsonMessage(string(raw))
	}
	return nil
}

func (c *ColibriChannel) SendConstraints() {
	if !c.wsOpen.Load() {
		return
	}
	vc := proto.ReceiverVideoConstraintsJSON(1080, c.cfg.VideoAssumedBandwidthBps)
	vt := proto.SourceVideoTypeJSON()
	select {
	case c.sendCh <- vc:
	default:
	}
	select {
	case c.sendCh <- vt:
	default:
	}
}

func (c *ColibriChannel) Close() {
	c.closeOnce.Do(func() {
		close(c.doneCh)
		c.mu.Lock()
		if c.conn != nil {
			_ = c.conn.Close()
		}
		c.mu.Unlock()
	})
}

func (c *ColibriChannel) wsLoop(ctx context.Context) {
	retryDelay := 500 * time.Millisecond
	for {
		select {
		case <-ctx.Done():
			return
		case <-c.doneCh:
			return
		default:
		}

		conn, err := c.dial(ctx)
		if err != nil {
			c.cachedIP = ""
			select {
			case <-time.After(retryDelay):
				if retryDelay < 2*time.Second {
					retryDelay *= 2
				}
				continue
			case <-ctx.Done():
				return
			case <-c.doneCh:
				return
			}
		}
		retryDelay = 500 * time.Millisecond

		c.mu.Lock()
		c.conn = conn
		c.mu.Unlock()
		c.wsOpen.Store(true)
		c.lastRxMs.Store(time.Now().UnixMilli())
		c.SendConstraints()

		c.serveConn(ctx, conn)

		c.wsOpen.Store(false)
		c.mu.Lock()
		c.conn = nil
		c.mu.Unlock()
		_ = conn.Close()
	}
}

func (c *ColibriChannel) dial(ctx context.Context) (*websocket.Conn, error) {
	u, err := url.Parse(c.wsURL)
	if err != nil {
		return nil, err
	}
	host := u.Hostname()
	port := u.Port()
	if port == "" {
		port = "443"
	}
	targetHost := host
	if c.cachedIP != "" {
		targetHost = c.cachedIP
	}

	dialer := websocket.Dialer{
		HandshakeTimeout:       c.cfg.ColibriWsConnectTimout,
		EnableCompression:      false,
		ReadBufferSize:         64 * 1024,
		WriteBufferSize:        64 * 1024,
		NetDialTLSContext: func(dCtx context.Context, network, addr string) (net.Conn, error) {
			tcpConn, err := providers.DialTCPWithPortHop(dCtx, net.JoinHostPort(targetHost, port), c.cfg.TCPPortHopAttempts, c.cfg.TCPPortHopTimeout)
			if err != nil {
				return nil, err
			}
			if tc, ok := tcpConn.(*net.TCPConn); ok {
				_ = tc.SetNoDelay(true)
				_ = tc.SetKeepAlive(true)
				_ = tc.SetKeepAlivePeriod(15 * time.Second)
				_ = tc.SetReadBuffer(1024 * 1024)
				_ = tc.SetWriteBuffer(1024 * 1024)
			}
			if ra, ok := tcpConn.RemoteAddr().(*net.TCPAddr); ok {
				c.cachedIP = ra.IP.String()
			}
			tlsConn := tls.Client(tcpConn, &tls.Config{
				ServerName:         host,
				MinVersion:         tls.VersionTLS12,
				NextProtos:         []string{"http/1.1"},
				InsecureSkipVerify: c.cfg.InsecureTLS,
			})
			if err := tlsConn.HandshakeContext(dCtx); err != nil {
				tcpConn.Close()
				return nil, err
			}
			return tlsConn, nil
		},
	}
	hdr := http.Header{}
	if c.profile != nil {
		hdr.Set("User-Agent", c.profile.UserAgent)
		hdr.Set("Accept-Language", c.profile.AcceptLanguage)
	}
	if c.origin != "" {
		hdr.Set("Origin", "https://"+c.origin)
	}
	conn, _, err := dialer.DialContext(ctx, c.wsURL, hdr)
	return conn, err
}

func (c *ColibriChannel) serveConn(ctx context.Context, conn *websocket.Conn) {
	connDone := make(chan struct{})
	defer close(connDone)

	conn.SetPongHandler(func(string) error {
		c.lastRxMs.Store(time.Now().UnixMilli())
		_ = conn.SetReadDeadline(time.Now().Add(c.cfg.ColibriWsReadTimeout))
		return nil
	})

	// Writer + keepalive ping
	go func() {
		pingTicker := time.NewTicker(8 * time.Second)
		defer pingTicker.Stop()
		for {
			select {
			case <-connDone:
				return
			case <-c.doneCh:
				return
			case <-ctx.Done():
				return
			case payload := <-c.sendCh:
				_ = conn.SetWriteDeadline(time.Now().Add(c.cfg.WsWriteTimeout))
				if err := conn.WriteMessage(websocket.TextMessage, payload); err != nil {
					_ = conn.Close()
					return
				}
			case <-pingTicker.C:
				if c.LastRxAge() > c.cfg.ColibriWsReadTimeout {
					_ = conn.Close()
					return
				}
				_ = conn.SetWriteDeadline(time.Now().Add(c.cfg.WsWriteTimeout))
				if err := conn.WriteControl(websocket.PingMessage, []byte("wt"), time.Now().Add(c.cfg.WsWriteTimeout)); err != nil {
					_ = conn.Close()
					return
				}
			}
		}
	}()

	for {
		_ = conn.SetReadDeadline(time.Now().Add(c.cfg.ColibriWsReadTimeout))
		_, data, err := conn.ReadMessage()
		if err != nil {
			return
		}
		c.lastRxMs.Store(time.Now().UnixMilli())
		if from, _, msg, ok := proto.ParseEndpointMessage(data); ok && c.onMsg != nil {
			c.onMsg(from, msg)
		}
	}
}

func (c *ColibriChannel) xmppFallbackLoop(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-c.doneCh:
			return
		case <-c.xmpp.Done():
			return
		case raw, ok := <-c.xmpp.JsonMessages():
			if !ok {
				return
			}
			if from, _, msg, ok := proto.ParseEndpointMessage(raw); ok && c.onMsg != nil {
				c.lastRxMs.Store(time.Now().UnixMilli())
				c.onMsg(from, msg)
			}
		}
	}
}

// PacketBatcher coalesces small encrypted ASTP packets into AstpBatch frames over Colibri-WS.
type PacketBatcher struct {
	maxBytes int
	maxDelay time.Duration
	colibri  *ColibriChannel
	to       string
	cipher   *proto.ASTPCipher
	tag      uint16

	inCh   chan []byte
	doneCh chan struct{}
	once   sync.Once
}

func NewPacketBatcher(colibri *ColibriChannel, to string, cipher *proto.ASTPCipher, tag uint16, maxBytes int, maxDelay time.Duration) *PacketBatcher {
	if maxBytes <= 0 {
		maxBytes = 4096
	}
	if maxDelay <= 0 {
		maxDelay = 2 * time.Millisecond
	}
	pb := &PacketBatcher{
		maxBytes: maxBytes,
		maxDelay: maxDelay,
		colibri:  colibri,
		to:       to,
		cipher:   cipher,
		tag:      tag,
		inCh:     make(chan []byte, 2048),
		doneCh:   make(chan struct{}),
	}
	go pb.loop()
	return pb
}

func (pb *PacketBatcher) Enqueue(pkt []byte) {
	cp := make([]byte, len(pkt))
	copy(cp, pkt)
	select {
	case pb.inCh <- cp:
	case <-pb.doneCh:
	default:
		// Drop if queue is saturated to avoid head-of-line blocking across workers
	}
}

func (pb *PacketBatcher) Close() {
	pb.once.Do(func() { close(pb.doneCh) })
}

func (pb *PacketBatcher) loop() {
	var batch [][]byte
	batchBytes := 0
	timer := time.NewTimer(pb.maxDelay)
	timer.Stop()
	timerRunning := false

	flush := func() {
		if len(batch) == 0 {
			return
		}
		packed := proto.PackBatch(batch)
		sealed, err := pb.cipher.SealWithHeadroom(proto.ASTPClientTagSize, pb.tag, packed)
		if err == nil {
			_ = pb.colibri.SendEndpointMsg(pb.to, proto.WrtcMessage{
				Type: proto.MsgTypeAstpBatch,
				Data: base64.StdEncoding.EncodeToString(sealed),
			})
		}
		batch = batch[:0]
		batchBytes = 0
		if timerRunning {
			timer.Stop()
			timerRunning = false
		}
	}

	for {
		select {
		case <-pb.doneCh:
			flush()
			return
		case pkt := <-pb.inCh:
			batch = append(batch, pkt)
			batchBytes += 2 + len(pkt)
			// Flush immediately when queue is empty (0ms latency), batch up to maxBytes under load.
			if batchBytes >= pb.maxBytes || len(pb.inCh) == 0 {
				flush()
			} else if !timerRunning {
				timer.Reset(pb.maxDelay)
				timerRunning = true
			}
		case <-timer.C:
			timerRunning = false
			flush()
		}
	}
}

// DecodeAstpData decodes base64 ASTP/AstpBatch payload from Colibri-WS/XMPP.
func DecodeAstpData(b64 string) ([]byte, error) {
	return base64.StdEncoding.DecodeString(b64)
}

var _ = json.Marshal
