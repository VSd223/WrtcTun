package wrtc

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/binary"
	"fmt"
	"io"
	"log"
	"math/big"
	"net"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pion/dtls/v3"
	"github.com/pion/ice/v4"
	"github.com/pion/rtcp"
	"github.com/pion/rtp"
	"github.com/pion/srtp/v3"
	"github.com/pion/stun/v4"

	"wrtctun/pkg/config"
	"wrtctun/pkg/proto"
	"wrtctun/pkg/xmpp"
)

// PeerStats holds live telemetry for the WebRTC media & control plane.
type PeerStats struct {
	Connected       atomic.Bool
	VideoWarmedUp   atomic.Bool
	DlVideoStalled  atomic.Bool
	FallbackActive  atomic.Bool
	TxVideoPackets  atomic.Uint64
	RxVideoPackets  atomic.Uint64
	TxBytes         atomic.Uint64
	RxBytes         atomic.Uint64
	LastVideoRxMs   atomic.Int64
	LastAudioTxMs   atomic.Int64
	RttMs           atomic.Int64
}

// WrtcPeer manages the ICE + DTLS-SRTP + VP8/Opus media plane and Colibri-WS control plane.
type WrtcPeer struct {
	cfg        config.WrtcConfig
	endpointID string
	videoPT    uint8
	audioPT    uint8
	videoSSRC  uint32
	audioSSRC  uint32

	cert        tls.Certificate
	fingerprint string

	iceAgent   *ice.Agent
	mux        *rfc5764Mux
	dtlsConn   *dtls.Conn
	srtpSess   *srtp.SessionSRTP
	srtcpSess  *srtp.SessionSRTCP
	videoWrite *srtp.WriteStreamSRTP
	audioWrite *srtp.WriteStreamSRTP
	rtcpWrite  *srtp.WriteStreamSRTCP

	rxVideoSSRC atomic.Uint32
	rxVideoSeq  atomic.Uint32

	Colibri               *ColibriChannel
	Pacer                 *AdaptiveVideoPacer
	Stats                 PeerStats
	DisableMediaKeepalive bool

	videoWriteMu sync.Mutex
	videoSeq     uint32
	videoPicID   uint32
	lastVideoTS  uint32
	audioSeq     uint16
	audioTS      uint32
	startTime    time.Time

	onVideoFrame func(taggedPayload []byte)
	closeOnce    sync.Once
	doneCh       chan struct{}
}

// GenerateSelfSignedCert creates an ephemeral ECDSA P-256 DTLS certificate and its SHA-256 fingerprint.
func GenerateSelfSignedCert() (tls.Certificate, string, error) {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, "", err
	}
	serial, _ := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 62))
	tmpl := x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: "WebRTC"},
		NotBefore:    time.Now().Add(-24 * time.Hour),
		NotAfter:     time.Now().Add(30 * 24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, &tmpl, &tmpl, &priv.PublicKey, priv)
	if err != nil {
		return tls.Certificate{}, "", err
	}
	sum := sha256.Sum256(der)
	parts := make([]string, len(sum))
	for i, b := range sum {
		parts[i] = fmt.Sprintf("%02X", b)
	}
	cert := tls.Certificate{
		Certificate: [][]byte{der},
		PrivateKey:  priv,
	}
	return cert, strings.Join(parts, ":"), nil
}

func randomUint32() uint32 {
	var b [4]byte
	_, _ = rand.Read(b[:])
	v := binary.BigEndian.Uint32(b[:])
	if v == 0 {
		return 1
	}
	return v
}

func randomAlnum(n int) string {
	const chars = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	b := make([]byte, n)
	_, _ = rand.Read(b)
	for i := range b {
		b[i] = chars[int(b[i])%len(chars)]
	}
	return string(b)
}

// NewWrtcPeer initializes peer credentials, SSRCs, pacer, and Colibri channel.
func NewWrtcPeer(
	cfg config.WrtcConfig,
	endpointID string,
	pacingNsPerByte uint64,
	onVideoFrame func(taggedPayload []byte),
) (*WrtcPeer, error) {
	cert, fp, err := GenerateSelfSignedCert()
	if err != nil {
		return nil, err
	}
	return &WrtcPeer{
		cfg:          cfg,
		endpointID:   endpointID,
		videoPT:      100,
		audioPT:      111,
		videoSSRC:    randomUint32(),
		audioSSRC:    randomUint32(),
		cert:         cert,
		fingerprint:  fp,
		Pacer:        NewAdaptiveVideoPacer(pacingNsPerByte, cfg.PacingHorizonNs),
		startTime:    time.Now(),
		onVideoFrame: onVideoFrame,
		doneCh:       make(chan struct{}),
	}, nil
}

func (p *WrtcPeer) VideoSSRC() uint32  { return p.videoSSRC }
func (p *WrtcPeer) AudioSSRC() uint32  { return p.audioSSRC }
func (p *WrtcPeer) Done() <-chan struct{} { return p.doneCh }

func (p *WrtcPeer) VideoRxAge() time.Duration {
	last := p.Stats.LastVideoRxMs.Load()
	if last == 0 {
		return time.Since(p.startTime)
	}
	return time.Duration(time.Now().UnixMilli()-last) * time.Millisecond
}

// ConnectFromJingle negotiates ICE, sends Jingle session-accept, runs DTLS+SRTP, and starts media loops.
func (p *WrtcPeer) ConnectFromJingle(
	ctx context.Context,
	offer *xmpp.JingleOffer,
	sess *xmpp.Session,
	colibri *ColibriChannel,
) error {
	p.Colibri = colibri

	// Select VP8 and Opus payload types from Jingle offer
	for _, pt := range offer.VideoPTs {
		if strings.EqualFold(pt.Name, "VP8") {
			p.videoPT = uint8(pt.ID)
			break
		}
	}
	for _, pt := range offer.AudioPTs {
		if strings.EqualFold(pt.Name, "opus") {
			p.audioPT = uint8(pt.ID)
			break
		}
	}

	ufrag := randomAlnum(8)
	pwd := randomAlnum(24)

	var stunURLs []*stun.URI
	for _, srv := range sess.IceServers() {
		if srv.Type == "stun" || srv.Type == "stuns" {
			if u, err := stun.ParseURI(fmt.Sprintf("stun:%s:%d", srv.Host, srv.Port)); err == nil {
				stunURLs = append(stunURLs, u)
			}
		} else if p.cfg.JvbUseTurn && (srv.Type == "turn" || srv.Type == "turns") {
			tr := strings.ToLower(srv.Transport)
			if tr == "" {
				tr = "udp"
			}
			tp := strings.ToLower(strings.TrimSpace(p.cfg.TurnProto))
			if tp == "udp" && (srv.Type == "turns" || tr != "udp") {
				continue
			}
			if tp == "tcp" && srv.Type != "turns" && tr != "tcp" {
				continue
			}
			raw := fmt.Sprintf("%s:%s:%d?transport=%s", srv.Type, srv.Host, srv.Port, tr)
			if u, err := stun.ParseURI(raw); err == nil {
				u.Username = srv.Username
				u.Password = srv.Password
				stunURLs = append(stunURLs, u)
			}
		}
	}

	discTO := p.cfg.IceDisconnectedTimout
	failTO := p.cfg.IceFailedTimeout
	keepInt := p.cfg.IceKeepaliveInterval

	netTypes := []ice.NetworkType{ice.NetworkTypeUDP4}
	if p.cfg.JvbUseTurn {
		netTypes = append(netTypes, ice.NetworkTypeTCP4)
	}
	var candTypes []ice.CandidateType
	if p.cfg.TurnsProxyPriority {
		candTypes = []ice.CandidateType{ice.CandidateTypeRelay}
	}

	agent, err := ice.NewAgent(&ice.AgentConfig{
		Urls:                stunURLs,
		LocalUfrag:          ufrag,
		LocalPwd:            pwd,
		NetworkTypes:        netTypes,
		CandidateTypes:      candTypes,
		DisconnectedTimeout: &discTO,
		FailedTimeout:       &failTO,
		KeepaliveInterval:   &keepInt,
		Net:                 NewAndroidSafeNet(),
	})
	if err != nil {
		return fmt.Errorf("ice NewAgent: %w", err)
	}
	p.iceAgent = agent

	// Add remote candidates from Jingle offer
	for _, c := range offer.Candidates {
		if c.Protocol != "udp" {
			continue
		}
		candStr := fmt.Sprintf("candidate:%s %d %s %d %s %d typ %s",
			c.Foundation, c.Component, c.Protocol, c.Priority, c.IP, c.Port, c.Type)
		if rc, err := ice.UnmarshalCandidate(candStr); err == nil {
			_ = agent.AddRemoteCandidate(rc)
		}
	}

	// Gather local candidates
	gatherDone := make(chan struct{})
	var localCands []xmpp.JingleCandidate
	var candMu sync.Mutex
	_ = agent.OnCandidate(func(c ice.Candidate) {
		if c == nil {
			select {
			case <-gatherDone:
			default:
				close(gatherDone)
			}
			return
		}
		candMu.Lock()
		localCands = append(localCands, xmpp.JingleCandidate{
			Foundation: c.Foundation(),
			Component:  int(c.Component()),
			Protocol:   strings.ToLower(c.NetworkType().NetworkShort()),
			Priority:   c.Priority(),
			IP:         c.Address(),
			Port:       c.Port(),
			Type:       c.Type().String(),
		})
		candMu.Unlock()
	})

	if err := agent.GatherCandidates(); err != nil {
		return fmt.Errorf("ice GatherCandidates: %w", err)
	}
	select {
	case <-gatherDone:
	case <-time.After(3 * time.Second):
	case <-ctx.Done():
		return ctx.Err()
	}

	isDTLSClient := !strings.EqualFold(offer.Setup, "active")
	log.Printf("[WRTC] Jingle offer setup=%q hash=%q isDTLSClient=%v cands=%d", offer.Setup, offer.HashAlgo, isDTLSClient, len(offer.Candidates))
	// Send Jingle session-accept
	acceptXML := xmpp.BuildJingleSessionAccept(
		"acc_"+p.endpointID, offer.From, offer.SID,
		sess.RoomJID()+"/"+p.endpointID, p.endpointID,
		ufrag, pwd, p.fingerprint, "sha-256",
		int(p.audioPT), int(p.videoPT), p.audioSSRC, p.videoSSRC,
		p.cfg.BweMode != config.BweOff, localCands,
	)
	if !isDTLSClient {
		acceptXML = strings.ReplaceAll(acceptXML, `setup="active"`, `setup="passive"`)
	}
	if err := sess.Send(acceptXML); err != nil {
		return err
	}

	// Dial ICE (Jicofo is controlling, client/participant is controlled)
	iceConn, err := agent.Accept(ctx, offer.IceUfrag, offer.IcePwd)
	if err != nil {
		return fmt.Errorf("ice Accept: %w", err)
	}
	// Give Jicofo a short window to push our session-accept fingerprint to JVB via Colibri
	select {
	case <-time.After(250 * time.Millisecond):
	case <-ctx.Done():
		return ctx.Err()
	}
	return p.attachMediaConn(ctx, iceConn, isDTLSClient)
}

// AttachDirectConn attaches DTLS+SRTP+VP8 directly over any net.Conn (used both by ICE and E2E tests).
func (p *WrtcPeer) AttachDirectConn(ctx context.Context, rawConn net.Conn, isDTLSClient bool) error {
	return p.attachMediaConn(ctx, rawConn, isDTLSClient)
}

func (p *WrtcPeer) attachMediaConn(ctx context.Context, rawConn net.Conn, isDTLSClient bool) error {
	mux := newRFC5764Mux(rawConn)
	p.mux = mux
	go mux.readLoop()

	dtlsCfg := &dtls.Config{
		Certificates:       []tls.Certificate{p.cert},
		InsecureSkipVerify: true,
		SRTPProtectionProfiles: []dtls.SRTPProtectionProfile{
			dtls.SRTP_AES128_CM_HMAC_SHA1_80,
		},
		ExtendedMasterSecret: dtls.RequireExtendedMasterSecret,
	}

	var dtlsConn *dtls.Conn
	var err error
	rAddr := &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 9}
	if isDTLSClient {
		dtlsConn, err = dtls.Client(mux.dtlsPkt, rAddr, dtlsCfg)
	} else {
		dtlsConn, err = dtls.Server(mux.dtlsPkt, rAddr, dtlsCfg)
	}
	if err != nil {
		mux.Close()
		return fmt.Errorf("dtls create: %w", err)
	}
	if err := dtlsConn.HandshakeContext(ctx); err != nil {
		dtlsConn.Close()
		mux.Close()
		return fmt.Errorf("dtls handshake: %w", err)
	}
	p.dtlsConn = dtlsConn

	state, ok := dtlsConn.ConnectionState()
	if !ok {
		return fmt.Errorf("dtls connection state unavailable")
	}

	srtpCfg := &srtp.Config{
		Profile: srtp.ProtectionProfileAes128CmHmacSha1_80,
	}
	if err := srtpCfg.ExtractSessionKeysFromDTLS(&state, isDTLSClient); err != nil {
		return fmt.Errorf("srtp extract keys: %w", err)
	}

	srtpSess, err := srtp.NewSessionSRTP(mux.rtpConn, srtpCfg)
	if err != nil {
		return fmt.Errorf("srtp session: %w", err)
	}
	p.srtpSess = srtpSess

	srtcpSess, err := srtp.NewSessionSRTCP(mux.rtcpConn, srtpCfg)
	if err != nil {
		return fmt.Errorf("srtcp session: %w", err)
	}
	p.srtcpSess = srtcpSess

	vw, err := srtpSess.OpenWriteStream()
	if err != nil {
		return err
	}
	p.videoWrite = vw

	aw, err := srtpSess.OpenWriteStream()
	if err != nil {
		return err
	}
	p.audioWrite = aw

	rw, err := srtcpSess.OpenWriteStream()
	if err != nil {
		return err
	}
	p.rtcpWrite = rw

	p.Stats.Connected.Store(true)
	p.Stats.LastVideoRxMs.Store(time.Now().UnixMilli())

	go p.acceptSRTPLoop()
	go p.acceptSRTCPLoop()
	if !p.DisableMediaKeepalive {
		go p.keepaliveLoop()
	}
	if p.cfg.BweMode != config.BweOff {
		go p.rtcpFeedbackLoop()
	}
	return nil
}

// SendVideoFramePreallocated writes the 24-byte VP8 prefix into the reserved headroom of `buf`,
// atomically assigns (seq, pic_id, 90kHz timestamp), encrypts via SRTP, and paces via EDT pacer.
// Note: buf[24:26] already contains the 2-byte client_tag.
func (p *WrtcPeer) SendVideoFramePreallocated(buf []byte) error {
	if !p.Stats.Connected.Load() || p.videoWrite == nil {
		return io.ErrClosedPipe
	}
	if len(buf) < proto.VP8ASTPPrefixLen {
		return fmt.Errorf("buffer smaller than VP8ASTPPrefixLen")
	}

	p.Pacer.Pace(len(buf) + 44) // approximate L3/SRTP overhead

	p.videoWriteMu.Lock()
	p.videoSeq++
	seq := uint16(p.videoSeq & 0xFFFF)
	p.videoPicID++
	picID := uint16(p.videoPicID & 0x7FFF)
	ts := uint32((time.Since(p.startTime).Microseconds() * 90) / 1000)
	if ts <= p.lastVideoTS {
		ts = p.lastVideoTS + 1
	}
	p.lastVideoTS = ts
	proto.WriteVP8Prefix(buf, picID)

	hdr := &rtp.Header{
		Version:        2,
		Marker:         true,
		PayloadType:    p.videoPT,
		SequenceNumber: seq,
		Timestamp:      ts,
		SSRC:           p.videoSSRC,
	}
	_, err := p.videoWrite.WriteRTP(hdr, buf)
	p.videoWriteMu.Unlock()

	if err == nil {
		p.Stats.TxVideoPackets.Add(1)
		p.Stats.TxBytes.Add(uint64(len(buf)))
	}
	return err
}

// SendVideoKeepalive sends an empty 24-byte VP8 keyframe keepalive.
func (p *WrtcPeer) SendVideoKeepalive() error {
	if !p.Stats.Connected.Load() || p.videoWrite == nil {
		return nil
	}
	p.videoWriteMu.Lock()
	p.videoSeq++
	seq := uint16(p.videoSeq & 0xFFFF)
	p.videoPicID++
	picID := uint16(p.videoPicID & 0x7FFF)
	ts := uint32((time.Since(p.startTime).Microseconds() * 90) / 1000)
	if ts <= p.lastVideoTS {
		ts = p.lastVideoTS + 1
	}
	p.lastVideoTS = ts
	pkt := proto.BuildVP8KeepalivePacket(picID)
	hdr := &rtp.Header{
		Version:        2,
		Marker:         true,
		PayloadType:    p.videoPT,
		SequenceNumber: seq,
		Timestamp:      ts,
		SSRC:           p.videoSSRC,
	}
	_, err := p.videoWrite.WriteRTP(hdr, pkt)
	p.videoWriteMu.Unlock()
	return err
}

// SendOpusSilence sends a 3-byte Opus silence frame (0xf8, 0xff, 0xfe).
func (p *WrtcPeer) SendOpusSilence() error {
	if !p.Stats.Connected.Load() || p.audioWrite == nil {
		return nil
	}
	p.audioSeq++
	p.audioTS += 960 // 20ms at 48kHz
	hdr := &rtp.Header{
		Version:        2,
		Marker:         false,
		PayloadType:    p.audioPT,
		SequenceNumber: p.audioSeq,
		Timestamp:      p.audioTS,
		SSRC:           p.audioSSRC,
	}
	_, err := p.audioWrite.WriteRTP(hdr, proto.OpusSilenceFrame)
	if err == nil {
		p.Stats.LastAudioTxMs.Store(time.Now().UnixMilli())
	}
	return err
}

func (p *WrtcPeer) keepaliveLoop() {
	audioInt := time.Duration(p.cfg.MediaKeepaliveIntervalMs) * time.Millisecond
	if audioInt <= 0 {
		audioInt = 20 * time.Millisecond
	}
	videoInt := p.cfg.VideoKeepaliveInterval
	if videoInt <= 0 {
		videoInt = 500 * time.Millisecond
	}

	audioTicker := time.NewTicker(audioInt)
	videoTicker := time.NewTicker(videoInt)
	defer audioTicker.Stop()
	defer videoTicker.Stop()

	for {
		select {
		case <-p.doneCh:
			return
		case <-audioTicker.C:
			_ = p.SendOpusSilence()
		case <-videoTicker.C:
			_ = p.SendVideoKeepalive()
		}
	}
}

func (p *WrtcPeer) acceptSRTCPLoop() {
	if p.srtcpSess == nil {
		return
	}
	for {
		rs, _, err := p.srtcpSess.AcceptStream()
		if err != nil {
			return
		}
		go func() {
			buf := make([]byte, 1500)
			for {
				if _, _, err := rs.ReadRTCP(buf); err != nil {
					return
				}
			}
		}()
	}
}

func (p *WrtcPeer) rtcpFeedbackLoop() {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-p.doneCh:
			return
		case <-ticker.C:
			if !p.Stats.Connected.Load() || p.rtcpWrite == nil {
				continue
			}
			remoteSSRC := p.rxVideoSSRC.Load()
			if remoteSSRC == 0 {
				continue
			}
			lastSeq := p.rxVideoSeq.Load()
			bps := float32(p.cfg.VideoAssumedBandwidthBps)
			if bps <= 0 {
				bps = 200_000_000
			}
			pkts := []rtcp.Packet{
				&rtcp.ReceiverReport{
					SSRC: p.videoSSRC,
					Reports: []rtcp.ReceptionReport{
						{
							SSRC:               remoteSSRC,
							FractionLost:       0,
							TotalLost:          0,
							LastSequenceNumber: lastSeq,
						},
					},
				},
				&rtcp.ReceiverEstimatedMaximumBitrate{
					SenderSSRC: p.videoSSRC,
					Bitrate:    bps,
					SSRCs:      []uint32{remoteSSRC},
				},
			}
			raw, err := rtcp.Marshal(pkts)
			if err == nil {
				_, _ = p.rtcpWrite.Write(raw)
			}
		}
	}
}

func (p *WrtcPeer) acceptSRTPLoop() {
	for {
		rs, _, err := p.srtpSess.AcceptStream()
		if err != nil {
			return
		}
		go p.readStreamLoop(rs)
	}
}

func (p *WrtcPeer) readStreamLoop(rs *srtp.ReadStreamSRTP) {
	buf := make([]byte, 2048)
	var pkt rtp.Packet
	for {
		n, _, err := rs.ReadRTP(buf)
		if err != nil {
			return
		}
		if err := pkt.Unmarshal(buf[:n]); err != nil {
			continue
		}
		if pkt.PayloadType != p.videoPT {
			continue
		}
		frame, ok := proto.StripVP8PayloadDescriptor(pkt.Payload)
		if !ok || !proto.IsValidVP8FrameHeader(frame) {
			continue
		}
		p.rxVideoSSRC.Store(pkt.SSRC)
		p.rxVideoSeq.Store(uint32(pkt.SequenceNumber))
		p.Stats.LastVideoRxMs.Store(time.Now().UnixMilli())
		p.Stats.RxVideoPackets.Add(1)
		p.Stats.RxBytes.Add(uint64(len(frame)))

		// Empty keepalive frame (20 bytes) updates LastVideoRxMs and stops here
		if len(frame) == proto.VP8FrameHeaderLen {
			continue
		}
		tagged := frame[proto.VP8FrameHeaderLen:]
		if p.onVideoFrame != nil {
			cp := make([]byte, len(tagged))
			copy(cp, tagged)
			p.onVideoFrame(cp)
		}
	}
}

func (p *WrtcPeer) Close() {
	p.closeOnce.Do(func() {
		p.Stats.Connected.Store(false)
		close(p.doneCh)
		if p.Colibri != nil {
			p.Colibri.Close()
		}
		if p.mux != nil {
			p.mux.Close()
		}
		if p.srtpSess != nil {
			_ = p.srtpSess.Close()
		}
		if p.srtcpSess != nil {
			_ = p.srtcpSess.Close()
		}
		if p.dtlsConn != nil {
			_ = p.dtlsConn.Close()
		}
		if p.iceAgent != nil {
			_ = p.iceAgent.Close()
		}
	})
}

// --- RFC 5764 DTLS / SRTP / SRTCP Demultiplexer ---

type rfc5764Mux struct {
	base     net.Conn
	dtlsPkt  *chanPacketConn
	rtpConn  *chanNetConn
	rtcpConn *chanNetConn
	doneCh   chan struct{}
	once     sync.Once
}

func newRFC5764Mux(base net.Conn) *rfc5764Mux {
	done := make(chan struct{})
	return &rfc5764Mux{
		base:     base,
		dtlsPkt:  newChanPacketConn(base, done),
		rtpConn:  newChanNetConn(base, done),
		rtcpConn: newChanNetConn(base, done),
		doneCh:   done,
	}
}

func (m *rfc5764Mux) Close() {
	m.once.Do(func() {
		close(m.doneCh)
		_ = m.base.Close()
	})
}

func (m *rfc5764Mux) readLoop() {
	defer m.Close()
	buf := make([]byte, 4096)
	for {
		n, err := m.base.Read(buf)
		if err != nil {
			return
		}
		if n == 0 {
			continue
		}
		b0 := buf[0]
		pkt := make([]byte, n)
		copy(pkt, buf[:n])

		switch {
		case b0 >= 20 && b0 <= 63:
			select {
			case m.dtlsPkt.in <- pkt:
			case <-m.doneCh:
				return
			}
		case b0 >= 128 && b0 <= 191:
			if n >= 2 {
				pt := buf[1] & 0x7F
				if pt >= 64 && pt <= 95 {
					select {
					case m.rtcpConn.in <- pkt:
					default:
					}
					continue
				}
			}
			select {
			case m.rtpConn.in <- pkt:
			default:
			}
		}
	}
}

type chanPacketConn struct {
	base net.Conn
	in   chan []byte
	done chan struct{}
}

func newChanPacketConn(base net.Conn, done chan struct{}) *chanPacketConn {
	return &chanPacketConn{base: base, in: make(chan []byte, 128), done: done}
}

func (c *chanPacketConn) ReadFrom(p []byte) (int, net.Addr, error) {
	select {
	case b := <-c.in:
		n := copy(p, b)
		return n, c.base.RemoteAddr(), nil
	case <-c.done:
		return 0, nil, io.EOF
	}
}

func (c *chanPacketConn) WriteTo(p []byte, _ net.Addr) (int, error) {
	return c.base.Write(p)
}
func (c *chanPacketConn) Close() error                       { return nil }
func (c *chanPacketConn) LocalAddr() net.Addr                { return c.base.LocalAddr() }
func (c *chanPacketConn) SetDeadline(t time.Time) error      { return c.base.SetDeadline(t) }
func (c *chanPacketConn) SetReadDeadline(t time.Time) error  { return c.base.SetReadDeadline(t) }
func (c *chanPacketConn) SetWriteDeadline(t time.Time) error { return c.base.SetWriteDeadline(t) }

type chanNetConn struct {
	base net.Conn
	in   chan []byte
	done chan struct{}
}

func newChanNetConn(base net.Conn, done chan struct{}) *chanNetConn {
	return &chanNetConn{base: base, in: make(chan []byte, 512), done: done}
}

func (c *chanNetConn) Read(p []byte) (int, error) {
	select {
	case b := <-c.in:
		return copy(p, b), nil
	case <-c.done:
		return 0, io.EOF
	}
}
func (c *chanNetConn) Write(p []byte) (int, error)         { return c.base.Write(p) }
func (c *chanNetConn) Close() error                        { return nil }
func (c *chanNetConn) LocalAddr() net.Addr                 { return c.base.LocalAddr() }
func (c *chanNetConn) RemoteAddr() net.Addr                { return c.base.RemoteAddr() }
func (c *chanNetConn) SetDeadline(t time.Time) error       { return c.base.SetDeadline(t) }
func (c *chanNetConn) SetReadDeadline(t time.Time) error   { return c.base.SetReadDeadline(t) }
func (c *chanNetConn) SetWriteDeadline(t time.Time) error  { return c.base.SetWriteDeadline(t) }

var _ = strconv.Itoa
