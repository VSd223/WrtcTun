package tunnel

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pion/turn/v5"
	"wrtctun/pkg/config"
	"wrtctun/pkg/proto"
	"wrtctun/pkg/providers"
	"wrtctun/pkg/wrtc"
	"wrtctun/pkg/xmpp"
)

// TunIO abstracts a TUN device (os.File from SCM_RIGHTS, Linux /dev/net/tun, or test pipe).
type TunIO interface {
	ReadPacket(buf []byte) (int, error)
	WritePacket(pkt []byte) error
	Close() error
}

// FileTunIO wraps an *os.File (Android VpnService fd or Linux tun fd).
type FileTunIO struct {
	f io.ReadWriteCloser
}

func NewFileTunIO(f io.ReadWriteCloser) *FileTunIO { return &FileTunIO{f: f} }
func (t *FileTunIO) ReadPacket(buf []byte) (int, error) { return t.f.Read(buf) }
func (t *FileTunIO) WritePacket(pkt []byte) error {
	_, err := t.f.Write(pkt)
	return err
}
func (t *FileTunIO) Close() error { return t.f.Close() }

// ==================== CLIENT ENGINE ====================

type ClientEngine struct {
	cfg      config.WrtcConfig
	mode     config.WrtcMode
	roomURL  string
	password string
	clientID string
	workerID int

	cipher       *proto.ASTPCipher
	serverPubKey ed25519.PublicKey
	serverSuffix string

	peer       *wrtc.WrtcPeer
	colibri    *wrtc.ColibriChannel
	batcher    *wrtc.PacketBatcher
	xmppSess   *xmpp.Session
	jingleSID  string
	jingleInit string

	serverEP   string
	clientTag  atomic.Uint32
	sessionID  string
	authResp   *proto.AuthResponse
	paused     atomic.Bool

	beaconCh   chan proto.WrtcMessage
	authRespCh chan proto.AuthResponse
	warmupOK   atomic.Bool
	tun        TunIO
	onPacket   func(pkt []byte) // optional callback if tun == nil
	silentStep bool             // suppress stdout STEP| lines during protocol probe

	turnClient  *turn.Client
	turnRelay   net.PacketConn
	turnSrvAddr *net.UDPAddr
	turnSeq     uint32
	turnOutCh   chan []byte
}

func NewClientEngine(roomURL, password, clientID string, mode config.WrtcMode, cfg config.WrtcConfig) (*ClientEngine, error) {
	cipher, err := proto.NewASTPCipher(password)
	if err != nil {
		return nil, err
	}
	if mode == config.ModeWs || mode == config.ModeWsTurbo || mode == config.ModeSplitWs {
		cfg.UdpIceSocketCount = 1
		cfg.WsBatcherMaxBytes = 8192
		cfg.WsBatcherMaxDelay = 1 * time.Millisecond
	}
	if mode == config.ModeTurnVideo || mode == config.ModeTurnP2P || mode == config.ModeTurnCross || mode == config.ModeTurnTLS {
		cfg.JvbUseTurn = true
		cfg.TurnsProxyPriority = true
	}
	if mode == config.ModeTurnVideo || mode == config.ModeMediaVideo || mode == config.ModeTurboVideo || mode == config.ModeSplitVideo || mode == config.ModeAuto {
		// Maximum throughput pacing & batching ceilings
		cfg.DownlinkPacingNsPerByte = 5
		cfg.UplinkPacingNsPerByte = 8
		cfg.MaxVideoBatchBytes = 1300
		cfg.VideoBatchMaxPackets = 32
		cfg.UplinkBurstMaxPackets = 128
		cfg.VideoAssumedBandwidthBps = 300_000_000
	}
	if mode == config.ModeTurnTLS {
		cfg.TurnProto = "tcp"
	}
	pub, _ := proto.DeriveServerSigningKey(password)
	return &ClientEngine{
		cfg:          cfg,
		mode:         mode,
		roomURL:      roomURL,
		password:     password,
		clientID:     clientID,
		cipher:       cipher,
		serverPubKey: pub,
		beaconCh:     make(chan proto.WrtcMessage, 4),
		authRespCh:   make(chan proto.AuthResponse, 2),
	}, nil
}

func (c *ClientEngine) SetWorkerID(id int)         { c.workerID = id }
func (c *ClientEngine) SetPaused(p bool)           { c.paused.Store(p) }
func (c *ClientEngine) Peer() *wrtc.WrtcPeer { return c.peer }
func (c *ClientEngine) AuthInfo() *proto.AuthResponse { return c.authResp }

func (c *ClientEngine) emitStep(msg string) {
	if !c.silentStep && c.workerID == 0 {
		fmt.Printf("STEP|%s\n", msg)
	}
}

// ConnectAndRun bootstraps the room, connects XMPP + ICE/DTLS-SRTP + Colibri,
// discovers the server, authenticates, emits RAWCONF, and pumps packets.
func (c *ClientEngine) ConnectAndRun(ctx context.Context, tunProvider func(auth *proto.AuthResponse) (TunIO, error)) error {
	target, err := config.ParseRoomURL(c.roomURL)
	if err != nil {
		return err
	}

	c.emitStep("1/5 Bootstrap комнаты " + target.Domain + "...")
	log.Printf("[CLIENT] Bootstrapping room %s on %s...", target.RoomName, target.Domain)
	boot, err := providers.BootstrapRoom(ctx, target, c.cfg)
	if err != nil {
		return fmt.Errorf("bootstrap: %w", err)
	}
	c.serverSuffix = proto.ComputeServerSuffix(c.serverPubKey, boot.ConferenceID)
	epID := xmpp.NewEndpointID("")

	c.emitStep("2/5 Подключение XMPP-WS...")
	log.Printf("[CLIENT] Connecting XMPP-WS (%s), expecting server suffix *%s", boot.ConferenceID, c.serverSuffix)
	xs, err := xmpp.Connect(ctx, boot, c.cfg, epID)
	if err != nil {
		return fmt.Errorf("xmpp connect: %w", err)
	}
	c.xmppSess = xs
	defer func() {
		var aSSRC, vSSRC uint32
		if c.peer != nil {
			aSSRC = c.peer.AudioSSRC()
			vSSRC = c.peer.VideoSSRC()
		}
		xs.LeaveRoom(c.jingleSID, c.jingleInit, aSSRC, vSSRC)
	}()

	c.emitStep("3/5 ICE + DTLS-SRTP...")
	offer, err := xs.WaitJingleOffer(ctx, c.serverSuffix)
	if err != nil {
		return fmt.Errorf("wait jingle offer (occupants=%v): %w", xs.Occupants(), err)
	}
	log.Printf("[CLIENT] Jingle offer received (sid=%s, colibri=%v, data=%v)", offer.SID, offer.ColibriWsURL != "", offer.HasDataChannel)
	c.jingleSID = offer.SID
	c.jingleInit = offer.Initiator

	peer, err := wrtc.NewWrtcPeer(c.cfg, epID, c.cfg.UplinkPacingNsPerByte, c.handleDownlinkVideo)
	if err != nil {
		return err
	}
	if c.mode == config.ModeWs || c.mode == config.ModeWsTurbo || c.mode == config.ModeSplitWs {
		peer.DisableMediaKeepalive = true
	}
	if c.mode == config.ModeWsTurbo || c.mode == config.ModeSplitWs {
		peer.DisableMediaKeepalive = true
	}
	c.peer = peer
	defer peer.Close()

	colibri := wrtc.NewColibriChannel(offer.ColibriWsURL, boot.Domain, c.cfg, boot.Profile, xs, c.handleColibriMsg)
	c.colibri = colibri
	colibri.Start(ctx)

	if err := peer.ConnectFromJingle(ctx, offer, xs, colibri); err != nil {
		return fmt.Errorf("wrtc connect: %w", err)
	}
	log.Printf("[CLIENT] ICE + DTLS-SRTP connected (video_ssrc=%d)", peer.VideoSSRC())

	return c.runAuthenticatedLoop(ctx, xs, tunProvider)
}

// RunOverDirectPeer runs Discovery -> Auth -> Warmup -> Packet Pump over an already-attached WrtcPeer + Colibri (for E2E testing).
func (c *ClientEngine) RunOverDirectPeer(
	ctx context.Context,
	peer *wrtc.WrtcPeer,
	colibri *wrtc.ColibriChannel,
	conferenceID string,
	serverEP string,
	tunProvider func(auth *proto.AuthResponse) (TunIO, error),
) error {
	c.peer = peer
	c.colibri = colibri
	c.serverEP = serverEP
	c.serverSuffix = proto.ComputeServerSuffix(c.serverPubKey, conferenceID)
	return c.runAuthenticatedLoop(ctx, nil, tunProvider)
}

func (c *ClientEngine) runAuthenticatedLoop(
	ctx context.Context,
	xs *xmpp.Session,
	tunProvider func(auth *proto.AuthResponse) (TunIO, error),
) error {
	// 1. Unicast Discovery
	if c.serverEP == "" && xs != nil {
		srvEP, ok := xs.HasServerWithSuffix(c.serverSuffix)
		if !ok {
			return fmt.Errorf("server with suffix %s not present in MUC", c.serverSuffix)
		}
		c.serverEP = srvEP
	}

	var cliRelayAddr string
	if (c.mode == config.ModeTurnP2P || c.mode == config.ModeTurnCross || c.mode == config.ModeTurnTLS) && xs != nil {
		c.emitStep("4/5 Аллокация TURN клиента...")
		var srv xmpp.IceServer
		var ok bool
		if c.mode == config.ModeTurnTLS || c.mode == config.ModeTurnCross {
			srv, ok = PickRoomTurnTLS(xs.IceServers())
		} else {
			srv, ok = PickRoomTurn(xs.IceServers())
		}
		if ok {
			domain := ""
			if t, pErr := config.ParseRoomURL(c.roomURL); pErr == nil {
				domain = t.Domain
			}
			tc, relay, aErr := AllocateTurnRelay(srv, domain, c.cfg.InsecureTLS)
			if aErr == nil {
				c.turnClient = tc
				c.turnRelay = relay
				cliRelayAddr = relay.LocalAddr().String()
				log.Printf("[TURN-P2P] Client TURN relay allocated: %s", cliRelayAddr)
				defer func() {
					_ = relay.Close()
					tc.Close()
					c.turnRelay = nil
					c.turnSrvAddr = nil
					c.turnClient = nil
				}()
			} else {
				log.Printf("[TURN-P2P] Client TURN allocate failed (%v), using TURN+Video", aErr)
			}
		}
	}

	var nonceB [8]byte
	_, _ = rand.Read(nonceB[:])
	nonce := hex.EncodeToString(nonceB[:])
	vSSRC := c.peer.VideoSSRC()
	sendDiscover := func() {
		_ = c.colibri.SendEndpointMsg(c.serverEP, proto.WrtcMessage{
			Type:        proto.MsgTypeDiscover,
			ClientNonce: nonce,
			VideoSSRC:   &vSSRC,
			Mode:        string(c.mode),
			RelayAddr:   cliRelayAddr,
		})
	}
	c.emitStep("4/5 Поиск сервера (Discover/Beacon)...")
	sendDiscover()

	discoverRetry := time.NewTicker(1500 * time.Millisecond)
	defer discoverRetry.Stop()
	discoverDeadline := time.NewTimer(15 * time.Second)
	defer discoverDeadline.Stop()

	var serverRelayStr string
discoverLoop:
	for {
		select {
		case beacon := <-c.beaconCh:
			if beacon.ClientNonce != nonce {
				continue
			}
			if !proto.VerifyBeacon(c.serverPubKey, nonce, beacon.ServerID, beacon.Signature) {
				return fmt.Errorf("beacon Ed25519 signature verification failed")
			}
			serverRelayStr = beacon.RelayAddr
			log.Printf("[CLIENT] Verified server beacon (%s)", c.serverEP)
			break discoverLoop
		case <-discoverRetry.C:
			c.emitStep("4/5 Поиск сервера (Discover/Beacon)...")
	sendDiscover()
		case <-discoverDeadline.C:
			return fmt.Errorf("discovery beacon timeout")
		case <-ctx.Done():
			return ctx.Err()
		}
	}

	authRelayAddr := ""
	if (c.mode == config.ModeTurnP2P || c.mode == config.ModeTurnCross || c.mode == config.ModeTurnTLS) && c.turnRelay != nil && serverRelayStr != "" {
		c.emitStep("4.5/5 Проверка эха TURN-to-TURN...")
		if srvAddr, rErr := net.ResolveUDPAddr("udp", serverRelayStr); rErr == nil {
			probeMsg := "TURN_P2P_PROBE:" + nonce
			probe, pErr := SealRTPDirect(c.cipher, proto.TagUntagged, []byte(probeMsg), 1, vSSRC)
			if pErr == nil {
				var wErr error
				for p := 0; p < 3; p++ {
					_, wErr = c.turnRelay.WriteTo(probe, srvAddr)
					if wErr == nil {
						time.Sleep(40 * time.Millisecond)
					}
				}
				echoOK := false
				if wErr == nil {
					_ = c.turnRelay.SetReadDeadline(time.Now().Add(1500 * time.Millisecond))
					var pbuf [256]byte
					for tries := 0; tries < 4; tries++ {
						rn, _, rErr := c.turnRelay.ReadFrom(pbuf[:])
						if rErr != nil {
							break
						}
						if _, pt, oErr := OpenRTPDirect(c.cipher, pbuf[:rn], 0, true); oErr == nil && string(pt) == "TURN_P2P_ACK:"+nonce {
							echoOK = true
							break
						}
					}
					_ = c.turnRelay.SetReadDeadline(time.Time{})
				}
				if echoOK {
					c.turnSrvAddr = srvAddr
					authRelayAddr = cliRelayAddr
					log.Printf("[TURN-P2P] Direct TURN-to-TURN verified (echo OK): %s <-> %s", cliRelayAddr, serverRelayStr)
				} else {
					log.Printf("[TURN-P2P] TURN-to-TURN echo failed (wErr=%v), falling back to TURN+Video (JVB)", wErr)
					_ = c.turnRelay.Close()
					c.turnClient.Close()
					c.turnRelay = nil
					c.turnClient = nil
				}
			}
		}
	}

	c.emitStep("5/5 Авторизация ASTP...")
	// 2. ASTP AuthRequest (TagUntagged)
	authReq := proto.AuthRequest{
		ClientID:        c.clientID,
		WorkerID:        c.workerID,
		ResumeSessionID: c.sessionID,
		PreferWS:        c.mode == config.ModeWs || c.mode == config.ModeWsTurbo || c.mode == config.ModeSplitWs,
		TxOnly:          (c.mode == config.ModeSplitVideo || c.mode == config.ModeSplitWs) && c.workerID == 1,
		RelayAddr:       authRelayAddr,
	}
	reqBytes, _ := json.Marshal(authReq)
	sealedAuth, err := c.cipher.SealWithHeadroom(proto.ASTPClientTagSize, proto.TagUntagged, reqBytes)
	if err != nil {
		return err
	}
	_ = c.colibri.SendEndpointMsg(c.serverEP, proto.WrtcMessage{
		Type: proto.MsgTypeAstp,
		Data: base64.StdEncoding.EncodeToString(sealedAuth),
	})

	var authResp proto.AuthResponse
	select {
	case authResp = <-c.authRespCh:
		if !authResp.OK {
			return fmt.Errorf("auth rejected: %s", authResp.Error)
		}
		c.authResp = &authResp
		c.sessionID = authResp.SessionID
		c.clientTag.Store(uint32(authResp.ClientTag))
		log.Printf("[CLIENT w%d] Authenticated: IP=%s MTU=%d Tag=0x%04X", c.workerID, authResp.TunIP, authResp.MTU, authResp.ClientTag)
		if c.workerID == 0 {
			fmt.Printf("RAWCONF|%s|%s|%d\n", authResp.TunIP, authResp.DNS, authResp.MTU)
		}
	case <-time.After(10 * time.Second):
		return fmt.Errorf("auth response timeout")
	case <-ctx.Done():
		return ctx.Err()
	}

	// 3. Open TUN & PacketBatcher
	if tunProvider != nil {
		tun, err := tunProvider(&authResp)
		if err != nil {
			return fmt.Errorf("tun open: %w", err)
		}
		c.tun = tun
		defer tun.Close()
	}

	c.batcher = wrtc.NewPacketBatcher(
		c.colibri, c.serverEP, c.cipher, authResp.ClientTag,
		c.cfg.WsBatcherMaxBytes, c.cfg.WsBatcherMaxDelay,
	)
	defer c.batcher.Close()

	runCtx, runCancel := context.WithCancel(ctx)
	defer runCancel()

	// 4. Bidirectional VP8 warmup, stall monitor & dead-link ping watchdog
	go c.warmupAndWatchdogLoop(runCtx, runCancel)
	if c.turnRelay != nil && c.turnSrvAddr != nil {
		c.turnOutCh = make(chan []byte, 512)
		go c.readClientTurnRelay(runCtx)
		go c.writeClientTurnRelay(runCtx)
	}

	// 5. Uplink TUN -> VP8 / Colibri-WS
	if c.tun == nil {
		<-runCtx.Done()
		return runCtx.Err()
	}
	return c.uplinkLoop(runCtx, authResp.MTU)
}

var errProbeDone = fmt.Errorf("probe ok")

// ProbeProtocol tests a single WrtcMode end-to-end (Bootstrap -> XMPP -> ICE/TURN -> Beacon -> Auth) without opening TUN.
func ProbeProtocol(ctx context.Context, roomURL, password, deviceID string, mode config.WrtcMode, cfg config.WrtcConfig) (string, error) {
	eng, err := NewClientEngine(roomURL, password, deviceID, mode, cfg)
	if err != nil {
		return "", err
	}
	eng.silentStep = true
	var detail string
	err = eng.ConnectAndRun(ctx, func(ar *proto.AuthResponse) (TunIO, error) {
		if mode == config.ModeTurnCross || mode == config.ModeTurnTLS || mode == config.ModeTurnP2P {
			if eng.turnRelay == nil || eng.turnSrvAddr == nil {
				return nil, fmt.Errorf("TURN echo failed (fallback to JVB)")
			}
			detail = fmt.Sprintf("TURN OK (%s <-> %s)", eng.turnRelay.LocalAddr().String(), eng.turnSrvAddr.String())
		} else {
			detail = fmt.Sprintf("OK (IP=%s MTU=%d)", ar.TunIP, ar.MTU)
		}
		return nil, errProbeDone
	})
	if err == nil || errors.Is(err, errProbeDone) {
		return detail, nil
	}
	return "", err
}

func (c *ClientEngine) warmupAndWatchdogLoop(ctx context.Context, cancel context.CancelFunc) {
	isWSOnly := c.mode == config.ModeWs || c.mode == config.ModeWsTurbo || c.mode == config.ModeSplitWs
	if isWSOnly {
		c.warmupOK.Store(true)
		c.peer.Stats.VideoWarmedUp.Store(true)
		c.peer.Stats.FallbackActive.Store(true)
	} else if c.mode == config.ModeSplitVideo && c.workerID == 1 {
		c.warmupOK.Store(true)
		c.peer.Stats.VideoWarmedUp.Store(true)
		for i := 0; i < 3; i++ {
			c.sendWarmupProbe()
		}
	} else {
		// Initial 3-frame warmup burst
		for i := 0; i < 3; i++ {
			c.sendWarmupProbe()
		}
	}

	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()

	pingInt := c.cfg.TunnelPingInterval
	if pingInt <= 0 {
		pingInt = 15 * time.Second
	}
	pingTimeout := c.cfg.TunnelPingTimeout
	if pingTimeout <= 0 {
		pingTimeout = 45 * time.Second
	}
	lastPing := time.Now()

	for {
		select {
		case <-ctx.Done():
			return
		case <-c.peer.Done():
			cancel()
			return
		case <-ticker.C:
			if time.Since(lastPing) >= pingInt && c.colibri != nil {
				_ = c.colibri.SendEndpointMsg(c.serverEP, proto.WrtcMessage{Type: proto.MsgTypePing})
				lastPing = time.Now()
			}
			if c.colibri != nil && c.colibri.LastRxAge() > pingTimeout && (isWSOnly || c.peer.VideoRxAge() > pingTimeout) {
				log.Printf("[CLIENT w%d] Connection stalled (>%v no RX), reconnecting", c.workerID, pingTimeout)
				cancel()
				return
			}
			if isWSOnly || (c.mode == config.ModeSplitVideo && c.workerID == 1) {
				continue
			}
			if !c.warmupOK.Load() {
				c.colibri.SendConstraints()
				c.sendWarmupProbe()
				continue
			}
			age := c.peer.VideoRxAge()
			if !c.peer.Stats.DlVideoStalled.Load() && age >= 3*time.Second && c.colibri != nil {
				c.peer.Stats.DlVideoStalled.Store(true)
				c.peer.Stats.FallbackActive.Store(true)
				st := true
				_ = c.colibri.SendEndpointMsg(c.serverEP, proto.WrtcMessage{
					Type:    proto.MsgTypeVideoRxStall,
					Stalled: &st,
				})
			} else if c.peer.Stats.DlVideoStalled.Load() && age < 1500*time.Millisecond {
				c.peer.Stats.DlVideoStalled.Store(false)
				c.peer.Stats.FallbackActive.Store(false)
				st := false
				_ = c.colibri.SendEndpointMsg(c.serverEP, proto.WrtcMessage{
					Type:    proto.MsgTypeVideoRxStall,
					Stalled: &st,
				})
			}
		}
	}
}

func (c *ClientEngine) sendWarmupProbe() {
	tag := uint16(c.clientTag.Load())
	if tag == 0 {
		tag = proto.TagUntagged
	}
	buf, err := c.cipher.SealWithHeadroom(proto.VP8ASTPPrefixLen, tag, proto.VideoWarmupPayload[:])
	if err == nil {
		_ = c.peer.SendVideoFramePreallocated(buf)
	}
}

func (c *ClientEngine) uplinkLoop(ctx context.Context, tunMTU int) error {
	if (c.mode == config.ModeSplitVideo || c.mode == config.ModeSplitWs) && c.workerID == 0 {
		// Worker 0 is RX-only in split_video / split_ws modes.
		<-ctx.Done()
		return ctx.Err()
	}
	buf := make([]byte, 2048)
	var pending [][]byte
	pendingBytes := 0

	flushVideo := func() {
		if len(pending) == 0 {
			return
		}
		tag := uint16(c.clientTag.Load())
		packed := proto.PackBatch(pending)
		if c.mode == config.ModeWs || c.mode == config.ModeWsTurbo || c.mode == config.ModeSplitWs || c.peer.Stats.DlVideoStalled.Load() || !c.warmupOK.Load() {
			for _, p := range pending {
				c.batcher.Enqueue(p)
			}
		} else {
			sealed, err := c.cipher.SealWithHeadroom(proto.VP8ASTPPrefixLen, tag, packed)
			if err == nil {
				_ = c.peer.SendVideoFramePreallocated(sealed)
			}
		}
		pending = pending[:0]
		pendingBytes = 0
	}

	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		n, err := c.tun.ReadPacket(buf)
		if err != nil {
			return err
		}
		if c.paused.Load() || n == 0 {
			continue
		}
		pkt := make([]byte, n)
		copy(pkt, buf[:n])

		if c.turnRelay != nil && c.turnSrvAddr != nil && c.turnOutCh != nil {
			select {
			case c.turnOutCh <- pkt:
			default:
				// Drop oldest queued packet under heavy saturation so TUN read never stalls.
				select {
				case <-c.turnOutCh:
				default:
				}
				select {
				case c.turnOutCh <- pkt:
				default:
				}
			}
			continue
		}
		if n > tunMTU || c.mode == config.ModeWs || c.mode == config.ModeWsTurbo || c.mode == config.ModeSplitWs || c.peer.Stats.DlVideoStalled.Load() {
			if c.peer != nil {
				c.peer.Stats.TxBytes.Add(uint64(len(pkt)))
			}
			c.batcher.Enqueue(pkt)
			continue
		}

		if pendingBytes+2+n > c.cfg.MaxVideoBatchBytes || len(pending) >= c.cfg.VideoBatchMaxPackets {
			flushVideo()
		}
		pending = append(pending, pkt)
		pendingBytes += 2 + n
		if len(pending) == 1 {
			flushVideo()
		}
	}
}

func (c *ClientEngine) writeClientTurnRelay(ctx context.Context) {
	var batch [][]byte
	for {
		var first []byte
		select {
		case <-ctx.Done():
			return
		case first = <-c.turnOutCh:
		}
		if c.turnRelay == nil || c.turnSrvAddr == nil {
			return
		}
		batch = append(batch[:0], first)
		total := len(first)
		rawBytes := len(first)
		for len(batch) < 6 {
			var next []byte
			select {
			case next = <-c.turnOutCh:
			default:
			}
			if next == nil {
				break
			}
			if total+2+len(next) > 1180 {
				// Re-queue if possible, else send current batch first then next.
				select {
				case c.turnOutCh <- next:
				default:
					// Queue full; flush current batch and send next separately.
					c.sendTurnBatch(batch, rawBytes)
					batch = append(batch[:0], next)
					total = len(next)
					rawBytes = len(next)
					continue
				}
				break
			}
			batch = append(batch, next)
			total += 2 + len(next)
			rawBytes += len(next)
		}
		c.sendTurnBatch(batch, rawBytes)
	}
}

func (c *ClientEngine) sendTurnBatch(batch [][]byte, rawBytes int) {
	if len(batch) == 0 || c.turnRelay == nil || c.turnSrvAddr == nil {
		return
	}
	payload := batch[0]
	if len(batch) > 1 {
		payload = proto.PackBatch(batch)
	}
	seq := uint16(atomic.AddUint32(&c.turnSeq, 1))
	if sealed, sErr := SealRTPDirect(c.cipher, uint16(c.clientTag.Load()), payload, seq, c.peer.VideoSSRC()); sErr == nil {
		if _, wErr := c.turnRelay.WriteTo(sealed, c.turnSrvAddr); wErr == nil && c.peer != nil {
			c.peer.Stats.TxBytes.Add(uint64(rawBytes))
		}
	}
}

func (c *ClientEngine) readClientTurnRelay(ctx context.Context) {
	buf := make([]byte, 2048)
	myTag := uint16(c.clientTag.Load())
	for {
		if ctx.Err() != nil || c.turnRelay == nil {
			return
		}
		n, _, err := c.turnRelay.ReadFrom(buf)
		if err != nil {
			return
		}
		_, pt, err := OpenRTPDirect(c.cipher, buf[:n], myTag, true)
		if err != nil || len(pt) == 0 {
			continue
		}
		if c.peer != nil {
			c.peer.Stats.RxBytes.Add(uint64(len(pt)))
			c.peer.Stats.LastVideoRxMs.Store(time.Now().UnixMilli())
		}
		c.deliverDecryptedBatch(pt)
	}
}

// HandleDownlinkVideo processes incoming VP8 RTP payloads (public for E2E test wiring).
func (c *ClientEngine) HandleDownlinkVideo(tagged []byte) { c.handleDownlinkVideo(tagged) }

func (c *ClientEngine) handleDownlinkVideo(tagged []byte) {
	if (c.mode == config.ModeSplitVideo || c.mode == config.ModeSplitWs) && c.workerID == 1 {
		// Worker 1 is TX-only: ignore downlink video frames to avoid duplicate decryption/TUN writes.
		return
	}
	myTag := uint16(c.clientTag.Load())
	_, pt, err := c.cipher.OpenTagged(tagged, myTag, true)
	if err != nil {
		return
	}
	if isWarmup, isAck := proto.IsVideoWarmupProbe(pt); isWarmup {
		if isAck {
			c.warmupOK.Store(true)
			if c.peer != nil {
				c.peer.Stats.VideoWarmedUp.Store(true)
			}
		}
		return
	}
	c.warmupOK.Store(true)
	if c.peer != nil {
		c.peer.Stats.VideoWarmedUp.Store(true)
	}
	c.deliverDecryptedBatch(pt)
}

// HandleColibriMsg processes incoming Colibri-WS / XMPP MUC messages (public for E2E test wiring).
func (c *ClientEngine) HandleColibriMsg(from string, msg proto.WrtcMessage) {
	c.handleColibriMsg(from, msg)
}

func (c *ClientEngine) handleColibriMsg(from string, msg proto.WrtcMessage) {
	switch msg.Type {
	case proto.MsgTypeBeacon:
		select {
		case c.beaconCh <- msg:
		default:
		}
	case proto.MsgTypeAstp, proto.MsgTypeAstpBatch:
		raw, err := wrtc.DecodeAstpData(msg.Data)
		if err != nil {
			return
		}
		myTag := uint16(c.clientTag.Load())
		_, pt, err := c.cipher.OpenTagged(raw, myTag, true)
		if err != nil {
			return
		}
		if len(pt) > 0 && pt[0] == '{' {
			var resp proto.AuthResponse
			if json.Unmarshal(pt, &resp) == nil && resp.SessionID != "" {
				select {
				case c.authRespCh <- resp:
				default:
				}
				return
			}
		}
		c.deliverDecryptedBatch(pt)
	case proto.MsgTypePing:
		_ = c.colibri.SendEndpointMsg(from, proto.WrtcMessage{Type: proto.MsgTypePong})
	}
}

func (c *ClientEngine) deliverDecryptedBatch(pt []byte) {
	if (c.mode == config.ModeSplitVideo || c.mode == config.ModeSplitWs) && c.workerID == 1 {
		return
	}
	pkts, err := proto.UnpackBatch(pt)
	if err != nil {
		return
	}
	if c.peer != nil {
		c.peer.Stats.RxBytes.Add(uint64(len(pt)))
	}
	for _, p := range pkts {
		if c.tun != nil {
			_ = c.tun.WritePacket(p)
		} else if c.onPacket != nil {
			c.onPacket(p)
		}
	}
}

// ==================== SERVER ENGINE ====================

type ServerEngine struct {
	cfg          config.WrtcConfig
	networkMTU   int
	roomURL      string
	cipher       *proto.ASTPCipher
	pubKey       ed25519.PublicKey
	privKey      ed25519.PrivateKey
	registry     *ClientRegistry
	peer         *wrtc.WrtcPeer
	colibri      *wrtc.ColibriChannel
	xmppSess     *xmpp.Session
	endpointID   string
	onTunPacket  func(pkt []byte) // writes decrypted uplink IP packets to server TUN / NAT

	dedupMu   sync.Mutex
	seenNonce map[string]time.Time

	wsOutCh chan serverWsOutItem

	turnMu        sync.Mutex
	turnClient    *turn.Client
	turnRelay     net.PacketConn
	turnRelayAddr string
	turnModeTag   string
	turnSeq       uint32
	turnOutCh     chan serverWsOutItem
}

type serverWsOutItem struct {
	sess *ClientSession
	pkt  []byte
}

func NewServerEngine(roomURL, password string, networkMTU int, cfg config.WrtcConfig, onTunPacket func(pkt []byte)) (*ServerEngine, error) {
	cipher, err := proto.NewASTPCipher(password)
	if err != nil {
		return nil, err
	}
	pub, priv := proto.DeriveServerSigningKey(password)
	return &ServerEngine{
		cfg:         cfg,
		networkMTU:  networkMTU,
		roomURL:     roomURL,
		cipher:      cipher,
		pubKey:      pub,
		privKey:     priv,
		registry:    NewClientRegistry([3]byte{172, 112, 224}),
		onTunPacket: onTunPacket,
		seenNonce:   make(map[string]time.Time),
		wsOutCh:     make(chan serverWsOutItem, 4096),
		turnOutCh:   make(chan serverWsOutItem, 4096),
	}, nil
}

func (s *ServerEngine) Registry() *ClientRegistry { return s.registry }

func (s *ServerEngine) AttachDirectPeer(peer *wrtc.WrtcPeer, colibri *wrtc.ColibriChannel, endpointID string) {
	s.peer = peer
	s.colibri = colibri
	s.endpointID = endpointID
}

// Run connects the server to the Jitsi/Ktalk room and serves clients indefinitely.
func (s *ServerEngine) Run(ctx context.Context) error {
	target, err := config.ParseRoomURL(s.roomURL)
	if err != nil {
		return err
	}
	boot, err := providers.BootstrapRoom(ctx, target, s.cfg)
	if err != nil {
		return err
	}
	suffix := proto.ComputeServerSuffix(s.pubKey, boot.ConferenceID)
	s.endpointID = xmpp.NewEndpointID(suffix)

	log.Printf("[SERVER] Joining room %s as %s (suffix *%s)", boot.ConferenceID, s.endpointID, suffix)
	xs, err := xmpp.Connect(ctx, boot, s.cfg, s.endpointID)
	if err != nil {
		return err
	}
	s.xmppSess = xs

	offer, err := xs.WaitJingleOffer(ctx, "")
	if err != nil {
		xs.Close()
		return err
	}
	defer xs.LeaveRoom(offer.SID, offer.Initiator, 0, 0)

	peer, err := wrtc.NewWrtcPeer(s.cfg, s.endpointID, s.cfg.DownlinkPacingNsPerByte, s.HandleUplinkVideo)
	if err != nil {
		return err
	}
	s.peer = peer
	defer peer.Close()

	colibri := wrtc.NewColibriChannel(offer.ColibriWsURL, boot.Domain, s.cfg, boot.Profile, xs, s.HandleColibriMsg)
	s.colibri = colibri
	colibri.Start(ctx)
	go s.wsBatchLoop(ctx)
	defer s.closeTurnRelay()

	if err := peer.ConnectFromJingle(ctx, offer, xs, colibri); err != nil {
		return err
	}
	colibri.SendConstraints()
	s.sendWarmupProbe(proto.TagUntagged)
	log.Printf("[SERVER] Ready in room %s (WRTC TUN MTU=%d)", boot.ConferenceID, s.cfg.ComputeWrtcTunMTU(s.networkMTU))

	constraintsTicker := time.NewTicker(5 * time.Second)
	defer constraintsTicker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-peer.Done():
			return fmt.Errorf("server peer closed")
		case <-xs.Done():
			return fmt.Errorf("server xmpp closed")
		case <-constraintsTicker.C:
			colibri.SendConstraints()
			s.sendWarmupProbe(proto.TagUntagged)
		}
	}
}

func (s *ServerEngine) wsBatchLoop(ctx context.Context) {
	if s.wsOutCh == nil {
		return
	}
	const maxBatchBytes = 8192
	const maxDelay = 1 * time.Millisecond

	type pendingBatch struct {
		sess  *ClientSession
		pkts  [][]byte
		bytes int
	}
	batches := make(map[uint16]*pendingBatch)
	timer := time.NewTimer(maxDelay)
	timer.Stop()
	timerRunning := false

	flushSess := func(pb *pendingBatch) {
		if len(pb.pkts) == 0 || s.colibri == nil {
			pb.pkts = pb.pkts[:0]
			pb.bytes = 0
			return
		}
		packed := proto.PackBatch(pb.pkts)
		sealed, err := s.cipher.SealWithHeadroom(proto.ASTPClientTagSize, pb.sess.ClientTag, packed)
		if err == nil {
			ep := s.registry.NextEndpoint(pb.sess)
			err = s.colibri.SendEndpointMsg(ep, proto.WrtcMessage{
				Type: proto.MsgTypeAstpBatch,
				Data: base64.StdEncoding.EncodeToString(sealed),
			})
			if err != nil {
				s.registry.RemoveEndpoint(pb.sess, ep)
				if ep != pb.sess.EndpointID && pb.sess.EndpointID != "" {
					_ = s.colibri.SendEndpointMsg(pb.sess.EndpointID, proto.WrtcMessage{
						Type: proto.MsgTypeAstpBatch,
						Data: base64.StdEncoding.EncodeToString(sealed),
					})
				}
			}
		}
		pb.pkts = pb.pkts[:0]
		pb.bytes = 0
	}

	flushAll := func() {
		for _, pb := range batches {
			flushSess(pb)
		}
		if timerRunning {
			timer.Stop()
			timerRunning = false
		}
	}

	for {
		select {
		case <-ctx.Done():
			flushAll()
			return
		case item := <-s.wsOutCh:
			pb, ok := batches[item.sess.ClientTag]
			if !ok {
				pb = &pendingBatch{sess: item.sess}
				batches[item.sess.ClientTag] = pb
			}
			pb.pkts = append(pb.pkts, item.pkt)
			pb.bytes += 2 + len(item.pkt)
			if pb.bytes >= maxBatchBytes || len(s.wsOutCh) == 0 {
				flushSess(pb)
				if len(batches) == 1 && timerRunning {
					timer.Stop()
					timerRunning = false
				}
			} else if !timerRunning {
				timer.Reset(maxDelay)
				timerRunning = true
			}
		case <-timer.C:
			timerRunning = false
			flushAll()
		}
	}
}

// SendToClient encrypts an IP packet (or batch) destined for a client TUN IP and sends it over VP8 or Colibri-WS.
func (s *ServerEngine) SendToClient(pkt []byte) error {
	_, err := s.TrySendToClient(pkt)
	return err
}

// TrySendToClient attempts to route a downlink IP packet to a connected client in this room.
// Returns (false, nil) if the destination IP is not registered in this ServerEngine or transport is not ready.
func (s *ServerEngine) TrySendToClient(pkt []byte) (bool, error) {
	if len(pkt) < 20 {
		return false, nil
	}
	var dstIP [4]byte
	copy(dstIP[:], pkt[16:20])
	sess, ok := s.registry.GetByIP(dstIP)
	if !ok {
		return false, nil
	}
	if sess.RelayAddr != nil {
		s.turnMu.Lock()
		relay := s.turnRelay
		s.turnMu.Unlock()
		if relay != nil {
			if s.turnOutCh != nil {
				select {
				case s.turnOutCh <- serverWsOutItem{sess: sess, pkt: pkt}:
					return true, nil
				default:
					// Drop oldest queued item so TUN reader never blocks.
					select {
					case <-s.turnOutCh:
					default:
					}
					select {
					case s.turnOutCh <- serverWsOutItem{sess: sess, pkt: pkt}:
					default:
					}
					return true, nil
				}
			}
			seq := uint16(atomic.AddUint32(&s.turnSeq, 1))
			sealed, err := SealRTPDirect(s.cipher, sess.ClientTag, pkt, seq, 0x53525631)
			if err != nil {
				return true, err
			}
			_, err = relay.WriteTo(sealed, sess.RelayAddr)
			return true, err
		}
	}
	if (sess.PreferWS || time.Now().Before(sess.DlStalledUntil) || !sess.VideoWarmedUp) && s.colibri != nil {
		if s.wsOutCh != nil {
			select {
			case s.wsOutCh <- serverWsOutItem{sess: sess, pkt: pkt}:
				return true, nil
			default:
			}
		}
		sealed, err := s.cipher.SealWithHeadroom(proto.ASTPClientTagSize, sess.ClientTag, pkt)
		if err != nil {
			return true, err
		}
		ep := s.registry.NextEndpoint(sess)
		err = s.colibri.SendEndpointMsg(ep, proto.WrtcMessage{
			Type: proto.MsgTypeAstp,
			Data: base64.StdEncoding.EncodeToString(sealed),
		})
		if err != nil {
			s.registry.RemoveEndpoint(sess, ep)
			if ep != sess.EndpointID && sess.EndpointID != "" {
				err = s.colibri.SendEndpointMsg(sess.EndpointID, proto.WrtcMessage{
					Type: proto.MsgTypeAstp,
					Data: base64.StdEncoding.EncodeToString(sealed),
				})
			}
		}
		return true, err
	}
	if s.peer == nil {
		return false, nil
	}
	sealed, err := s.cipher.SealWithHeadroom(proto.VP8ASTPPrefixLen, sess.ClientTag, pkt)
	if err != nil {
		return true, err
	}
	return true, s.peer.SendVideoFramePreallocated(sealed)
}

func (s *ServerEngine) HandleUplinkVideo(tagged []byte) {
	tag, pt, err := s.cipher.OpenAnyTag(tagged)
	if err != nil {
		return
	}
	if isWarmup, isAck := proto.IsVideoWarmupProbe(pt); isWarmup && !isAck {
		ackBuf, err := s.cipher.SealWithHeadroom(proto.VP8ASTPPrefixLen, tag, proto.VideoWarmupAckPayload[:])
		if err == nil {
			_ = s.peer.SendVideoFramePreallocated(ackBuf)
		}
		if sess, ok := s.registry.GetByTag(tag); ok {
			if !sess.VideoWarmedUp {
				log.Printf("[SERVER] Client 0x%04X video uplink warmed up!", tag)
			}
			sess.VideoWarmedUp = true
			sess.LastSeen = time.Now()
		}
		return
	}
	if sess, ok := s.registry.GetByTag(tag); ok {
		if !sess.VideoWarmedUp {
			log.Printf("[SERVER] Client 0x%04X video uplink active!", tag)
		}
		sess.VideoWarmedUp = true
		sess.LastSeen = time.Now()
	}
	pkts, err := proto.UnpackBatch(pt)
	if err != nil {
		return
	}
	for _, p := range pkts {
		if s.onTunPacket != nil {
			s.onTunPacket(p)
		}
	}
}

func (s *ServerEngine) HandleColibriMsg(from string, msg proto.WrtcMessage) {
	switch msg.Type {
	case proto.MsgTypeDiscover:
		// Deduplicate Discover within 1500ms
		key := from + ":" + msg.ClientNonce
		s.dedupMu.Lock()
		now := time.Now()
		if prev, ok := s.seenNonce[key]; ok && now.Sub(prev) < 1500*time.Millisecond {
			s.dedupMu.Unlock()
			return
		}
		s.seenNonce[key] = now
		s.dedupMu.Unlock()

		go func(m proto.WrtcMessage) {
			var srvRelayAddr string
			if m.RelayAddr != "" {
				srvRelayAddr = s.ensureTurnRelay(m.RelayAddr, m.Mode == string(config.ModeTurnTLS), m.Mode == string(config.ModeTurnCross))
			}

			sig := proto.SignBeacon(s.privKey, m.ClientNonce, s.endpointID)
			vSSRC := s.peer.VideoSSRC()
			_ = s.colibri.SendEndpointMsg(from, proto.WrtcMessage{
				Type:        proto.MsgTypeBeacon,
				ServerID:    s.endpointID,
				ClientNonce: m.ClientNonce,
				Signature:   sig,
				VideoSSRC:   &vSSRC,
				RelayAddr:   srvRelayAddr,
			})
		}(msg)

	case proto.MsgTypeAstp, proto.MsgTypeAstpBatch:
		raw, err := wrtc.DecodeAstpData(msg.Data)
		if err != nil {
			return
		}
		tag, pt, err := s.cipher.OpenAnyTag(raw)
		if err != nil {
			return
		}
		if tag == proto.TagUntagged && len(pt) > 0 && pt[0] == '{' {
			var req proto.AuthRequest
			if json.Unmarshal(pt, &req) == nil && req.ClientID != "" {
				s.handleAuth(from, req)
				return
			}
		}
		pkts, err := proto.UnpackBatch(pt)
		if err != nil {
			return
		}
		for _, p := range pkts {
			if s.onTunPacket != nil {
				s.onTunPacket(p)
			}
		}

	case proto.MsgTypeVideoRxStall:
		if msg.Stalled != nil {
			// Find client by endpointID
			s.registry.mu.Lock()
			for _, sess := range s.registry.byTag {
				if sess.EndpointID == from {
					if *msg.Stalled {
						sess.DlStalledUntil = time.Now().Add(8 * time.Second)
					} else {
						sess.DlStalledUntil = time.Time{}
					}
				}
			}
			s.registry.mu.Unlock()
		}

	case proto.MsgTypePing:
		_ = s.colibri.SendEndpointMsg(from, proto.WrtcMessage{Type: proto.MsgTypePong})
	}
}

func (s *ServerEngine) handleAuth(from string, req proto.AuthRequest) {
	sess, err := s.registry.AllocateOrResumeWithOpts(req.ClientID, from, req.ResumeSessionID, req.TxOnly)
	if err == nil {
		if req.PreferWS {
			sess.PreferWS = true
		}
		if req.RelayAddr != "" {
			if ra, rErr := net.ResolveUDPAddr("udp", req.RelayAddr); rErr == nil {
				sess.RelayAddr = ra
			}
		} else {
			sess.RelayAddr = nil
		}
	}
	resp := proto.AuthResponse{OK: err == nil}
	if err != nil {
		resp.Error = err.Error()
	} else {
		resp.SessionID = sess.SessionID
		resp.TunIP = FormatIPv4(sess.TunIP)
		resp.Gateway = "172.112.224.1"
		resp.Mask = "255.255.255.0"
		resp.DNS = "77.88.8.8,77.88.8.1"
		resp.MTU = s.cfg.ComputeWrtcTunMTU(s.networkMTU)
		resp.ClientTag = sess.ClientTag
	}
	b, _ := json.Marshal(resp)
	sealed, err := s.cipher.SealWithHeadroom(proto.ASTPClientTagSize, proto.TagUntagged, b)
	if err != nil {
		return
	}
	_ = s.colibri.SendEndpointMsg(from, proto.WrtcMessage{
		Type: proto.MsgTypeAstp,
		Data: base64.StdEncoding.EncodeToString(sealed),
	})
	if err == nil && sess != nil {
		log.Printf("[SERVER] Auth OK: from=%s ip=%s tag=0x%04X preferWS=%v colibriOpen=%v",
			from, resp.TunIP, sess.ClientTag, sess.PreferWS, s.colibri != nil && s.colibri.IsOpen())
		tag := sess.ClientTag
		go func() {
			for _, d := range []time.Duration{0, 120 * time.Millisecond, 350 * time.Millisecond, 800 * time.Millisecond} {
				if d > 0 {
					time.Sleep(d)
				}
				s.sendWarmupProbe(tag)
			}
		}()
	}
}

func (s *ServerEngine) sendWarmupProbe(tag uint16) {
	if s.peer == nil || s.cipher == nil {
		return
	}
	if tag == 0 {
		tag = proto.TagUntagged
	}
	buf, err := s.cipher.SealWithHeadroom(proto.VP8ASTPPrefixLen, tag, proto.VideoWarmupPayload[:])
	if err == nil {
		_ = s.peer.SendVideoFramePreallocated(buf)
	}
}

func (s *ServerEngine) ensureTurnRelay(cliRelayStr string, preferTLS bool, crossRelay bool) string {
	s.turnMu.Lock()
	defer s.turnMu.Unlock()
	modeTag := "udp"
	if preferTLS {
		modeTag = "tls"
	} else if crossRelay {
		modeTag = "cross"
	}
	if s.turnRelay != nil && s.turnModeTag != modeTag {
		_ = s.turnRelay.Close()
		s.turnRelay = nil
		if s.turnClient != nil {
			s.turnClient.Close()
			s.turnClient = nil
		}
		s.turnRelayAddr = ""
	}
	if s.turnRelay == nil && s.xmppSess != nil {
		var srv xmpp.IceServer
		var ok bool
		if preferTLS {
			srv, ok = PickRoomTurnTLS(s.xmppSess.IceServers())
		} else if crossRelay {
			first, _ := PickRoomTurnTLS(s.xmppSess.IceServers())
			srv, ok = PickRoomTurnDistinct(s.xmppSess.IceServers(), first.Host)
		} else {
			srv, ok = PickRoomTurn(s.xmppSess.IceServers())
		}
		if ok {
			domain := ""
			if t, pErr := config.ParseRoomURL(s.roomURL); pErr == nil {
				domain = t.Domain
			}
			tc, relay, err := AllocateTurnRelay(srv, domain, s.cfg.InsecureTLS)
			if err == nil {
				s.turnClient = tc
				s.turnRelay = relay
				s.turnRelayAddr = relay.LocalAddr().String()
				s.turnModeTag = modeTag
				log.Printf("[SERVER] TURN-P2P relay allocated: %s", s.turnRelayAddr)
				go s.readServerTurnRelay(relay)
				go s.writeServerTurnRelay(relay)
			} else {
				log.Printf("[SERVER] TURN-P2P allocate err: %v", err)
			}
		}
	}
	if s.turnRelay != nil && cliRelayStr != "" {
		relay := s.turnRelay
		go func() {
			if ra, err := net.ResolveUDPAddr("udp", cliRelayStr); err == nil {
				_, _ = relay.WriteTo([]byte{0}, ra)
			}
		}()
	}
	return s.turnRelayAddr
}

func (s *ServerEngine) writeServerTurnRelay(relay net.PacketConn) {
	var batch [][]byte
	var pending *serverWsOutItem
	for {
		var first serverWsOutItem
		if pending != nil {
			first = *pending
			pending = nil
		} else {
			first = <-s.turnOutCh
		}
		s.turnMu.Lock()
		activeRelay := s.turnRelay
		s.turnMu.Unlock()
		if activeRelay != relay {
			return
		}
		if first.sess == nil || first.sess.RelayAddr == nil {
			continue
		}
		batch = append(batch[:0], first.pkt)
		total := len(first.pkt)
		for len(batch) < 6 {
			var next serverWsOutItem
			var hasNext bool
			select {
			case next = <-s.turnOutCh:
				hasNext = true
			default:
			}
			if !hasNext {
				break
			}
			if next.sess != first.sess || total+2+len(next.pkt) > 1180 {
				cp := next
				pending = &cp
				break
			}
			batch = append(batch, next.pkt)
			total += 2 + len(next.pkt)
		}
		payload := batch[0]
		if len(batch) > 1 {
			payload = proto.PackBatch(batch)
		}
		seq := uint16(atomic.AddUint32(&s.turnSeq, 1))
		if sealed, err := SealRTPDirect(s.cipher, first.sess.ClientTag, payload, seq, 0x53525631); err == nil {
			if _, wErr := relay.WriteTo(sealed, first.sess.RelayAddr); wErr != nil {
				// Exit if relay was closed.
				s.turnMu.Lock()
				stillActive := s.turnRelay == relay
				s.turnMu.Unlock()
				if !stillActive {
					return
				}
			}
		}
	}
}

func (s *ServerEngine) readServerTurnRelay(relay net.PacketConn) {
	buf := make([]byte, 2048)
	for {
		n, addr, err := relay.ReadFrom(buf)
		if err != nil {
			return
		}
		tag, pt, err := OpenRTPDirect(s.cipher, buf[:n], 0, true)
		if err != nil || len(pt) == 0 {
			continue
		}
		if tag == proto.TagUntagged {
			if len(pt) > 15 && string(pt[:15]) == "TURN_P2P_PROBE:" {
				ackMsg := "TURN_P2P_ACK:" + string(pt[15:])
				if ack, aErr := SealRTPDirect(s.cipher, proto.TagUntagged, []byte(ackMsg), 1, 0x53525631); aErr == nil {
					_, _ = relay.WriteTo(ack, addr)
				}
			}
			continue
		}
		if sess, ok := s.registry.GetByTag(tag); ok {
			if ua, ok := addr.(*net.UDPAddr); ok {
				sess.RelayAddr = ua
			}
			sess.LastSeen = time.Now()
		}
		pkts, err := proto.UnpackBatch(pt)
		if err != nil {
			continue
		}
		for _, p := range pkts {
			if s.onTunPacket != nil {
				s.onTunPacket(p)
			}
		}
	}
}

func (s *ServerEngine) closeTurnRelay() {
	s.turnMu.Lock()
	defer s.turnMu.Unlock()
	if s.turnRelay != nil {
		_ = s.turnRelay.Close()
		s.turnRelay = nil
	}
	if s.turnClient != nil {
		s.turnClient.Close()
		s.turnClient = nil
	}
	s.turnRelayAddr = ""
}
