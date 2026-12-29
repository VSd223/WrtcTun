package tunnel

import (
	"context"
	"crypto/tls"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"log"
	"math/rand"
	"net"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/pion/turn/v5"
	"wrtctun/pkg/config"
	"wrtctun/pkg/proto"
	"wrtctun/pkg/providers"
	"wrtctun/pkg/wrtc"
	"wrtctun/pkg/xmpp"
)

const (
	rtpDirectHdrLen = 12
	astpDirectHdr   = rtpDirectHdrLen + proto.ASTPClientTagSize // 12B RTP + 2B clientTag
	peerAddrTTL     = 6 * time.Second
)

func stampRTPHeader(buf []byte, seq uint16, ssrc uint32, isVideo bool) {
	buf[0] = 0x80 // V=2, P=0, X=0, CC=0
	if isVideo {
		buf[1] = 0xE0 // M=1, PT=96 (VP8 video)
		binary.BigEndian.PutUint32(buf[4:8], uint32(time.Now().UnixMilli()*90))
	} else {
		buf[1] = 0x6F // PT=111 (Opus audio)
		binary.BigEndian.PutUint32(buf[4:8], uint32(time.Now().UnixMilli()*48))
	}
	binary.BigEndian.PutUint16(buf[2:4], seq)
	binary.BigEndian.PutUint32(buf[8:12], ssrc)
}

func sealRTPDirect(cipher *proto.ASTPCipher, tag uint16, payload []byte, seq uint16, ssrc uint32) ([]byte, error) {
	wire, err := cipher.SealWithHeadroom(astpDirectHdr, tag, payload)
	if err != nil {
		return nil, err
	}
	stampRTPHeader(wire[:rtpDirectHdrLen], seq, ssrc, len(payload) > 180)
	return wire, nil
}

func openRTPDirect(cipher *proto.ASTPCipher, pkt []byte, expectedTag uint16, allowUntagged bool) (uint16, []byte, error) {
	if len(pkt) < astpDirectHdr+proto.ASTPNonceSize+proto.ASTPTagSize {
		return 0, nil, proto.ErrPacketTooShort
	}
	if (pkt[0] & 0xC0) != 0x80 {
		return 0, nil, proto.ErrPacketTooShort
	}
	return cipher.OpenTagged(pkt[rtpDirectHdrLen:], expectedTag, allowUntagged)
}

type peerAddrEntry struct {
	addr     *net.UDPAddr
	lastSeen time.Time
}

type directPeer struct {
	clientID     string
	managedID    string
	cipher       *proto.ASTPCipher
	session      string
	tunIP        [4]byte
	tag          uint16
	ssrc         uint32
	seq          atomic.Uint32
	mu           sync.Mutex
	addrs        []peerAddrEntry
	rrIndex      int
	rrCount      int
	lastPktMS    int64
	chunkStartMS int64
	lastSeen     time.Time
	txBytes      atomic.Uint64
	rxBytes      atomic.Uint64
}

func (p *directPeer) resetAddrs(a *net.UDPAddr) {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	p.lastSeen = now
	p.rrIndex = 0
	p.rrCount = 0
	if a != nil {
		p.addrs = []peerAddrEntry{{addr: a, lastSeen: now}}
	} else {
		p.addrs = nil
	}
}

func (p *directPeer) addAddr(a *net.UDPAddr) {
	if a == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	p.lastSeen = now
	for i := range p.addrs {
		if p.addrs[i].addr.IP.Equal(a.IP) && p.addrs[i].addr.Port == a.Port {
			p.addrs[i].lastSeen = now
			return
		}
	}
	if len(p.addrs) >= 48 {
		p.addrs = append(p.addrs[1:], peerAddrEntry{addr: a, lastSeen: now})
	} else {
		p.addrs = append(p.addrs, peerAddrEntry{addr: a, lastSeen: now})
	}
}

func (p *directPeer) removeAddr(a *net.UDPAddr) {
	if a == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	kept := p.addrs[:0]
	for _, e := range p.addrs {
		if !(e.addr.IP.Equal(a.IP) && e.addr.Port == a.Port) {
			kept = append(kept, e)
		}
	}
	p.addrs = kept
}

func (p *directPeer) pickAddr(pkt []byte) *net.UDPAddr {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	// Prune stale relay addresses so dead workers never receive downlink traffic.
	alive := p.addrs[:0]
	for _, e := range p.addrs {
		if now.Sub(e.lastSeen) <= peerAddrTTL {
			alive = append(alive, e)
		}
	}
	p.addrs = alive
	nAddrs := len(p.addrs)
	if nAddrs == 0 {
		return nil
	}
	if nAddrs == 1 {
		return p.addrs[0].addr
	}
	n := len(pkt)
	if n <= muxPrioThreshold {
		idx := p.rrIndex % nAddrs
		p.rrIndex = (p.rrIndex + 1) % nAddrs
		return p.addrs[idx].addr
	}
	nowMS := now.UnixMilli()
	if p.lastPktMS > 0 && nowMS-p.lastPktMS > 50 {
		p.rrCount = 0
		p.chunkStartMS = nowMS
	}
	if p.rrCount == 0 {
		p.chunkStartMS = nowMS
	}
	chunkLimit := muxChunkSizeFor(n)
	if p.rrCount >= chunkLimit || (nowMS-p.chunkStartMS >= muxMaxDwellMS && p.rrCount > 0) {
		p.rrIndex = (p.rrIndex + 1) % nAddrs
		p.rrCount = 0
		p.chunkStartMS = nowMS
	}
	p.lastPktMS = nowMS
	p.rrCount++
	return p.addrs[p.rrIndex%nAddrs].addr
}

// DirectUDPServer accepts RTP-wrapped ASTP packets over UDP from TURN relays
// without requiring the server to join any Jitsi/Ktalk call.
type DirectUDPServer struct {
	conn     *net.UDPConn
	cipher   *proto.ASTPCipher
	mtu      int
	onPacket func([]byte)

	mu         sync.RWMutex
	byTag      map[uint16]*directPeer
	byClientID map[string]*directPeer
	nextHost   byte
	minHost    byte
	maxHost    byte

	rxUplinkPkts    atomic.Uint64
	rxUplinkBytes   atomic.Uint64
	txDownlinkPkts  atomic.Uint64
	txDownlinkBytes atomic.Uint64
	decryptErr      atomic.Uint64
	unpackErr       atomic.Uint64
	noPeerErr       atomic.Uint64
	writeErr        atomic.Uint64
	paused          atomic.Bool
	authValidator   func(clientID, devicePass string) (bool, string)
	passAuth        func(pkt []byte) (*proto.ASTPCipher, string, proto.AuthRequest, bool, bool, string)
}

func (s *DirectUDPServer) SetPaused(p bool) {
	s.paused.Store(p)
	if p {
		s.mu.Lock()
		for k, peer := range s.byTag {
			delete(s.byTag, k)
			delete(s.byClientID, peer.clientID)
		}
		s.mu.Unlock()
	}
}

func (s *DirectUDPServer) IsPaused() bool {
	return s.paused.Load()
}

func (s *DirectUDPServer) SetAuthValidator(fn func(clientID, devicePass string) (bool, string)) {
	s.mu.Lock()
	s.authValidator = fn
	s.mu.Unlock()
}

func (s *DirectUDPServer) SetPassAuth(fn func(pkt []byte) (*proto.ASTPCipher, string, proto.AuthRequest, bool, bool, string)) {
	s.mu.Lock()
	s.passAuth = fn
	s.mu.Unlock()
}

func NewDirectUDPServer(listenAddr, password string, mtu int, onPacket func([]byte)) (*DirectUDPServer, error) {
	udpAddr, err := net.ResolveUDPAddr("udp4", listenAddr)
	if err != nil {
		return nil, err
	}
	conn, err := net.ListenUDP("udp4", udpAddr)
	if err != nil {
		return nil, err
	}
	_ = conn.SetReadBuffer(8 * 1024 * 1024)
	_ = conn.SetWriteBuffer(8 * 1024 * 1024)
	cipher, err := proto.NewASTPCipher(password)
	if err != nil {
		conn.Close()
		return nil, err
	}
	return &DirectUDPServer{
		conn:       conn,
		cipher:     cipher,
		mtu:        mtu,
		onPacket:   onPacket,
		byTag:      make(map[uint16]*directPeer),
		byClientID: make(map[string]*directPeer),
		nextHost:   100,
		minHost:    100,
		maxHost:    250,
	}, nil
}

func (s *DirectUDPServer) SetHostRange(minH, maxH byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.minHost = minH
	s.maxHost = maxH
	if s.nextHost < minH || s.nextHost > maxH {
		s.nextHost = minH
	}
}

// DirectPeerSnapshot describes a connected peer for the web dashboard.
type DirectPeerSnapshot struct {
	ClientID   string `json:"client_id"`
	ManagedID  string `json:"managed_id,omitempty"`
	TunIP      string `json:"tun_ip"`
	Tag        string `json:"tag"`
	Relays     int    `json:"relays"`
	LastSeenMs int64  `json:"last_seen_ms"`
	TxBytes    uint64 `json:"tx_bytes"`
	RxBytes    uint64 `json:"rx_bytes"`
}

// DirectServerSnapshot holds live server counters for the web dashboard.
type DirectServerSnapshot struct {
	UplinkPkts    uint64               `json:"uplink_pkts"`
	UplinkBytes   uint64               `json:"uplink_bytes"`
	DownlinkPkts  uint64               `json:"downlink_pkts"`
	DownlinkBytes uint64               `json:"downlink_bytes"`
	DecryptErr    uint64               `json:"decrypt_err"`
	UnpackErr     uint64               `json:"unpack_err"`
	NoPeerErr     uint64               `json:"no_peer_err"`
	WriteErr      uint64               `json:"write_err"`
	Peers         []DirectPeerSnapshot `json:"peers"`
}

// Snapshot returns a thread-safe snapshot of DirectUDPServer metrics and active peers.
func (s *DirectUDPServer) Snapshot() DirectServerSnapshot {
	snap := DirectServerSnapshot{
		UplinkPkts:    s.rxUplinkPkts.Load(),
		UplinkBytes:   s.rxUplinkBytes.Load(),
		DownlinkPkts:  s.txDownlinkPkts.Load(),
		DownlinkBytes: s.txDownlinkBytes.Load(),
		DecryptErr:    s.decryptErr.Load(),
		UnpackErr:     s.unpackErr.Load(),
		NoPeerErr:     s.noPeerErr.Load(),
		WriteErr:      s.writeErr.Load(),
	}
	now := time.Now()
	s.mu.RLock()
	for _, p := range s.byTag {
		p.mu.Lock()
		alive := 0
		for _, e := range p.addrs {
			if now.Sub(e.lastSeen) <= peerAddrTTL {
				alive++
			}
		}
		ageMs := now.Sub(p.lastSeen).Milliseconds()
		p.mu.Unlock()
		if ageMs > 25000 {
			continue
		}
		snap.Peers = append(snap.Peers, DirectPeerSnapshot{
			ClientID:   p.clientID,
			ManagedID:  p.managedID,
			TunIP:      fmt.Sprintf("%d.%d.%d.%d", p.tunIP[0], p.tunIP[1], p.tunIP[2], p.tunIP[3]),
			Tag:        fmt.Sprintf("0x%04x", p.tag),
			Relays:     alive,
			LastSeenMs: ageMs,
			TxBytes:    p.txBytes.Load(),
			RxBytes:    p.rxBytes.Load(),
		})
	}
	s.mu.RUnlock()
	return snap
}

// KickPeer removes a peer by hex tag (e.g. "0xe064") so it must re-authenticate.
func (s *DirectUDPServer) KickPeer(hexTag string) bool {
	hexTag = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(hexTag)), "0x")
	v, err := strconv.ParseUint(hexTag, 16, 16)
	if err != nil {
		return false
	}
	tag := uint16(v)
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.byTag[tag]
	if !ok {
		return false
	}
	delete(s.byTag, tag)
	delete(s.byClientID, p.clientID)
	return true
}

func (s *DirectUDPServer) Close() error {
	if s.conn != nil {
		return s.conn.Close()
	}
	return nil
}

func (s *DirectUDPServer) Run(ctx context.Context) {
	go func() {
		<-ctx.Done()
		_ = s.conn.Close()
	}()
	go func() {
		t := time.NewTicker(10 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				upP := s.rxUplinkPkts.Load()
				upB := s.rxUplinkBytes.Load()
				dnP := s.txDownlinkPkts.Load()
				dnB := s.txDownlinkBytes.Load()
				decE := s.decryptErr.Load()
				unpE := s.unpackErr.Load()
				npE := s.noPeerErr.Load()
				wrE := s.writeErr.Load()
				now := time.Now()
				s.mu.Lock()
				for tag, p := range s.byTag {
					p.mu.Lock()
					idle := now.Sub(p.lastSeen) > 25*time.Second
					p.mu.Unlock()
					if idle {
						delete(s.byTag, tag)
						delete(s.byClientID, p.clientID)
					}
				}
				peers := len(s.byTag)
				s.mu.Unlock()
				if upP > 0 || dnP > 0 || decE > 0 || unpE > 0 || npE > 0 || wrE > 0 {
					log.Printf("[DIRECT-UDP] stats peers=%d up=%d(%dB) down=%d(%dB) decErr=%d unpackErr=%d noPeer=%d writeErr=%d",
						peers, upP, upB, dnP, dnB, decE, unpE, npE, wrE)
				}
			}
		}
	}()
	buf := make([]byte, 2048)
	for {
		n, addr, err := s.conn.ReadFromUDP(buf)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			continue
		}
		if s.paused.Load() || n < astpDirectHdr+proto.ASTPNonceSize+proto.ASTPTagSize || (buf[0]&0xC0) != 0x80 {
			continue
		}
		pktTag := binary.BigEndian.Uint16(buf[rtpDirectHdrLen : rtpDirectHdrLen+2])
		if pktTag == proto.TagUntagged {
			s.mu.RLock()
			pa := s.passAuth
			av := s.authValidator
			s.mu.RUnlock()

			var req proto.AuthRequest
			var peerCipher *proto.ASTPCipher = s.cipher
			var managedID string

			if pa != nil {
				cCipher, mID, parsedReq, matched, allowed, reason := pa(buf[:n])
				if !matched {
					log.Printf("[DIRECT-UDP] Auth REJECTED from=%s reason=%s", addr, reason)
					continue
				}
				if !allowed {
					rej := proto.AuthResponse{OK: false, Error: reason}
					b, _ := json.Marshal(rej)
					if wire, err := sealRTPDirect(cCipher, proto.TagUntagged, b, 1, 0x52454A); err == nil {
						_, _ = s.conn.WriteToUDP(wire, addr)
					}
					log.Printf("[DIRECT-UDP] Auth REJECTED client=%s from=%s reason=%s", parsedReq.ClientID, addr, reason)
					continue
				}
				req = parsedReq
				peerCipher = cCipher
				managedID = mID
			} else {
				_, plain, err := openRTPDirect(s.cipher, buf[:n], proto.TagUntagged, true)
				if err != nil {
					continue
				}
				if json.Unmarshal(plain, &req) != nil || req.ClientID == "" {
					continue
				}
				if av != nil {
					if ok, reason := av(req.ClientID, req.DevicePass); !ok {
						rej := proto.AuthResponse{OK: false, Error: reason}
						b, _ := json.Marshal(rej)
						if wire, err := sealRTPDirect(s.cipher, proto.TagUntagged, b, 1, 0x52454A); err == nil {
							_, _ = s.conn.WriteToUDP(wire, addr)
						}
						log.Printf("[DIRECT-UDP] Auth REJECTED client=%s from=%s reason=%s", req.ClientID, addr, reason)
						continue
					}
				}
			}

			peer := s.allocatePeer(req.ClientID, addr)
			peer.mu.Lock()
			peer.cipher = peerCipher
			peer.managedID = managedID
			peer.mu.Unlock()
			resp := proto.AuthResponse{
				OK:        true,
				SessionID: peer.session,
				TunIP:     fmt.Sprintf("%d.%d.%d.%d", peer.tunIP[0], peer.tunIP[1], peer.tunIP[2], peer.tunIP[3]),
				Gateway:   "172.112.224.2",
				Mask:      "255.255.255.0",
				DNS:       "77.88.8.8,77.88.8.1",
				MTU:       1340,
				ClientTag: peer.tag,
			}
			if s.mtu > 0 && s.mtu < resp.MTU {
				resp.MTU = s.mtu
			}
			b, _ := json.Marshal(resp)
			if wire, err := sealRTPDirect(peerCipher, proto.TagUntagged, b, uint16(peer.seq.Add(1)), peer.ssrc); err == nil {
				_, _ = s.conn.WriteToUDP(wire, addr)
			}
			log.Printf("[DIRECT-UDP] Auth OK client=%s ip=%s tag=0x%04x from=%s", req.ClientID, resp.TunIP, peer.tag, addr)
			continue
		}

		s.mu.RLock()
		peer := s.byTag[pktTag]
		s.mu.RUnlock()
		if peer == nil {
			s.noPeerErr.Add(1)
			continue
		}
		peer.mu.Lock()
		pc := peer.cipher
		peer.mu.Unlock()
		if pc == nil {
			pc = s.cipher
		}
		_, plain, err := openRTPDirect(pc, buf[:n], pktTag, false)
		if err != nil || len(plain) == 0 {
			s.decryptErr.Add(1)
			continue
		}
		peer.addAddr(addr)
		if plain[0] == 0x01 {
			continue // keepalive
		}
		if plain[0] == 0x02 {
			peer.removeAddr(addr)
			continue // graceful worker close
		}
		pkts, uerr := proto.UnpackBatch(plain)
		if uerr != nil {
			s.unpackErr.Add(1)
			continue
		}
		if s.onPacket != nil {
			for _, p := range pkts {
				if len(p) > 0 {
					if ver := p[0] >> 4; ver == 4 || ver == 6 {
						s.rxUplinkPkts.Add(1)
						s.rxUplinkBytes.Add(uint64(len(p)))
						peer.txBytes.Add(uint64(len(p)))
						s.onPacket(p)
					}
				}
			}
		}
	}
}

func (s *DirectUDPServer) allocatePeer(clientID string, addr *net.UDPAddr) *directPeer {
	s.mu.Lock()
	defer s.mu.Unlock()
	if existing, ok := s.byClientID[clientID]; ok {
		existing.resetAddrs(addr)
		return existing
	}
	minH := s.minHost
	maxH := s.maxHost
	if minH == 0 {
		minH = 100
	}
	if maxH < minH {
		maxH = 250
	}
	host := s.nextHost
	if host < minH || host > maxH {
		host = minH
	}
	s.nextHost = host + 1
	ip := [4]byte{172, 112, 224, host}
	tag := proto.ClientTagFromIPv4(ip)
	peer := &directPeer{
		clientID: clientID,
		session:  uuid.NewString(),
		tunIP:    ip,
		tag:      tag,
		ssrc:     rand.Uint32(),
		lastSeen: time.Now(),
	}
	peer.resetAddrs(addr)
	s.byClientID[clientID] = peer
	s.byTag[tag] = peer
	return peer
}

// SendToClient encrypts and sends an IPv4 packet to the matching direct-UDP peer if present.
func (s *DirectUDPServer) SendToClient(pkt []byte) bool {
	if s.paused.Load() || len(pkt) < 20 || pkt[0]>>4 != 4 {
		return false
	}
	tag := (uint16(pkt[18]) << 8) | uint16(pkt[19])
	s.mu.RLock()
	peer := s.byTag[tag]
	s.mu.RUnlock()
	if peer == nil {
		return false
	}
	addr := peer.pickAddr(pkt)
	if addr == nil {
		return false
	}
	peer.mu.Lock()
	pc := peer.cipher
	peer.mu.Unlock()
	if pc == nil {
		pc = s.cipher
	}
	wire, err := sealRTPDirect(pc, tag, pkt, uint16(peer.seq.Add(1)), peer.ssrc)
	if err != nil {
		return false
	}
	_, err = s.conn.WriteToUDP(wire, addr)
	if err != nil {
		s.writeErr.Add(1)
		return false
	}
	s.txDownlinkPkts.Add(1)
	s.txDownlinkBytes.Add(uint64(len(pkt)))
	peer.rxBytes.Add(uint64(len(pkt)))
	return true
}

// WorkerStat holds per-worker traffic and status counters.
type WorkerStat struct {
	Active    atomic.Bool
	TxBytes   atomic.Uint64
	RxBytes   atomic.Uint64
	TxPackets atomic.Uint64
	RxPackets atomic.Uint64
}

// TurnDirectStats holds counters for TURN-direct mode.
type TurnDirectStats struct {
	TxBytes       atomic.Uint64
	RxBytes       atomic.Uint64
	TxPackets     atomic.Uint64
	RxPackets     atomic.Uint64
	ActiveWorkers atomic.Int32
	TotalWorkers  atomic.Int32
	Workers       [36]WorkerStat
}

func dionIceToXmpp(svrs []providers.DionIceServer) []xmpp.IceServer {
	var out []xmpp.IceServer
	for _, s := range svrs {
		for _, rawURL := range s.URLs {
			rawURL = strings.TrimSpace(rawURL)
			scheme := ""
			rest := ""
			switch {
			case strings.HasPrefix(rawURL, "turns:"):
				scheme = "turns"
				rest = strings.TrimPrefix(rawURL, "turns:")
			case strings.HasPrefix(rawURL, "turn:"):
				scheme = "turn"
				rest = strings.TrimPrefix(rawURL, "turn:")
			case strings.HasPrefix(rawURL, "stun:"):
				scheme = "stun"
				rest = strings.TrimPrefix(rawURL, "stun:")
			default:
				continue
			}
			transport := ""
			hostPort := rest
			if qIdx := strings.IndexByte(rest, '?'); qIdx >= 0 {
				hostPort = rest[:qIdx]
				q := rest[qIdx+1:]
				if strings.Contains(strings.ToLower(q), "transport=tcp") {
					transport = "tcp"
				} else if strings.Contains(strings.ToLower(q), "transport=udp") {
					transport = "udp"
				}
			}
			host := hostPort
			port := 3478
			if scheme == "turns" {
				port = 5349
			}
			if h, p, err := net.SplitHostPort(hostPort); err == nil {
				host = h
				if pn, err := strconv.Atoi(p); err == nil && pn > 0 {
					port = pn
				}
			}
			if host == "" {
				continue
			}
			out = append(out, xmpp.IceServer{
				Type:       scheme,
				Host:       host,
				Port:       port,
				Transport:  transport,
				Username:  s.Username,
				Password:  s.Credential,
			})
		}
	}
	return out
}

// IsJitsiBoshTurnDomain reports whether a domain uses anonymous XMPP BOSH extdisco:2 TURN.
func IsJitsiBoshTurnDomain(domain string) bool {
	low := strings.ToLower(strings.TrimSpace(domain))
	for _, d := range []string{
		"postgrespro.ru",
		"pesochnitsa.net",
		"boomstream.com",
		"4lapy.ru",
		"bcs.ru",
		"crpt.ru",
		"ntv.ru",
		"adengi.tech",
		"fst.sh",
		"iitrust.ru",
	} {
		if strings.Contains(low, d) {
			return true
		}
	}
	return false
}

func boshTurnToXmpp(svrs []providers.BoshTurnService) []xmpp.IceServer {
	out := make([]xmpp.IceServer, 0, len(svrs))
	for _, s := range svrs {
		out = append(out, xmpp.IceServer{
			Type:      s.Type,
			Host:      s.Host,
			Port:      s.Port,
			Transport: s.Transport,
			Username:  s.Username,
			Password:  s.Password,
		})
	}
	return out
}

func fetchTurnServers(ctx context.Context, roomURL string, cfg config.WrtcConfig) (udpTurns, tcpTurns []xmpp.IceServer, realm string, err error) {
	target, err := config.ParseRoomURL(roomURL)
	if err != nil {
		return nil, nil, "", err
	}
	if providers.DetectProvider(target.Domain) == providers.ProviderDion {
		info, dErr := providers.DionFetchIceServers(ctx, target.RoomName, cfg)
		if dErr != nil {
			return nil, nil, "", dErr
		}
		for _, s := range dionIceToXmpp(info.IceServers) {
			if s.Username == "" {
				continue
			}
			t := strings.ToLower(s.Type)
			tr := strings.ToLower(s.Transport)
			if t == "turns" || (t == "turn" && tr == "tcp") {
				tcpTurns = append(tcpTurns, s)
			} else if t == "turn" && (tr == "udp" || tr == "") {
				udpTurns = append(udpTurns, s)
			}
		}
		if len(udpTurns) == 0 && len(tcpTurns) == 0 {
			return nil, nil, "", fmt.Errorf("no TURN servers returned by dion.vc")
		}
		return udpTurns, tcpTurns, target.Domain, nil
	}
	if IsJitsiBoshTurnDomain(target.Domain) {
		boshSvrs, bErr := providers.FetchBoshTurnServers(ctx, target.Domain, target.RoomName, cfg)
		if bErr != nil {
			return nil, nil, "", bErr
		}
		for _, s := range boshTurnToXmpp(boshSvrs) {
			t := strings.ToLower(s.Type)
			tr := strings.ToLower(s.Transport)
			if t == "turns" || (t == "turn" && tr == "tcp") {
				tcpTurns = append(tcpTurns, s)
			} else if t == "turn" && (tr == "udp" || tr == "") {
				udpTurns = append(udpTurns, s)
			}
		}
		if len(udpTurns) == 0 && len(tcpTurns) == 0 {
			return nil, nil, "", fmt.Errorf("no TURN servers returned by %s", target.Domain)
		}
		return udpTurns, tcpTurns, target.Domain, nil
	}
	boot, err := providers.BootstrapRoom(ctx, target, cfg)
	if err != nil {
		return nil, nil, "", err
	}
	sess, err := xmpp.Connect(ctx, boot, cfg, xmpp.NewEndpointID(""))
	if err != nil {
		return nil, nil, "", err
	}
	defer sess.Close()

	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		svrs := sess.IceServers()
		udpTurns = nil
		tcpTurns = nil
		for _, s := range svrs {
			if s.Username == "" {
				continue
			}
			t := strings.ToLower(s.Type)
			tr := strings.ToLower(s.Transport)
			if t == "turns" || (t == "turn" && tr == "tcp") {
				tcpTurns = append(tcpTurns, s)
			} else if t == "turn" && (tr == "udp" || tr == "") {
				udpTurns = append(udpTurns, s)
			}
		}
		if len(udpTurns) > 0 || len(tcpTurns) > 0 {
			return udpTurns, tcpTurns, target.Domain, nil
		}
		select {
		case <-ctx.Done():
			return nil, nil, "", ctx.Err()
		case <-time.After(150 * time.Millisecond):
		}
	}
	return nil, nil, "", fmt.Errorf("no TURN servers returned by %s", target.Domain)
}

// ProbeRoomTurn checks whether a room/domain supports Jitsi/KonturTalk signaling, TURN relays,
// and (if serverUDP is provided) whether CreatePermission to the VPS UDP port is permitted.
func ProbeRoomTurn(ctx context.Context, roomURL string, serverUDP string, cfg config.WrtcConfig) (kind providers.ProviderKind, udpCount, tcpCount int, ms int64, turnList []string, relayStatus string, err error) {
	t0 := time.Now()
	target, err := config.ParseRoomURL(roomURL)
	if err != nil {
		return "", 0, 0, 0, nil, "", err
	}
	if providers.DetectProvider(target.Domain) == providers.ProviderDion {
		kind = providers.ProviderDion
		info, dErr := providers.DionFetchIceServers(ctx, target.RoomName, cfg)
		if dErr != nil {
			return kind, 0, 0, time.Since(t0).Milliseconds(), nil, "", dErr
		}
		svrs := dionIceToXmpp(info.IceServers)
		seen := make(map[string]bool)
		var firstTURN *xmpp.IceServer
		for _, s := range svrs {
			if s.Username == "" {
				continue
			}
			t := strings.ToLower(s.Type)
			tr := strings.ToLower(s.Transport)
			if t == "turns" || (t == "turn" && tr == "tcp") {
				tcpCount++
				entry := fmt.Sprintf("%s:%d(%s)", s.Host, s.Port, t)
				if !seen[entry] {
					seen[entry] = true
					turnList = append(turnList, entry)
				}
				if firstTURN == nil {
					sc := s
					firstTURN = &sc
				}
			} else if t == "turn" && (tr == "udp" || tr == "") {
				udpCount++
				entry := fmt.Sprintf("%s:%d(udp)", s.Host, s.Port)
				if !seen[entry] {
					seen[entry] = true
					turnList = append(turnList, entry)
				}
				if firstTURN == nil {
					sc := s
					firstTURN = &sc
				}
			}
		}
		if firstTURN != nil {
			c, r, aErr := allocateTurnRelay(*firstTURN, target.Domain, cfg.InsecureTLS)
			if aErr != nil {
				relayStatus = fmt.Sprintf("TURN allocate err: %v", aErr)
			} else {
				relayStatus = fmt.Sprintf("TURN OK (%s)", r.LocalAddr().String())
				if serverUDP != "" {
					if srvAddr, rErr := net.ResolveUDPAddr("udp4", strings.TrimSpace(serverUDP)); rErr == nil {
						if _, wErr := r.WriteTo([]byte{0x80, 0x00, 0x00, 0x00}, srvAddr); wErr == nil {
							relayStatus = "TURN OK • перенаправление на VPS разрешено"
						} else {
							relayStatus = "TURN OK • VPS запрещён (используйте turn_p2p/SFU)"
						}
					}
				}
				_ = r.Close()
				c.Close()
			}
		}
		return kind, udpCount, tcpCount, time.Since(t0).Milliseconds(), turnList, relayStatus, nil
	}
	boot, err := providers.BootstrapRoom(ctx, target, cfg)
	if err != nil {
		return providers.DetectProvider(target.Domain), 0, 0, time.Since(t0).Milliseconds(), nil, "", err
	}
	kind = boot.Kind
	sess, err := xmpp.Connect(ctx, boot, cfg, xmpp.NewEndpointID(""))
	if err != nil {
		return kind, 0, 0, time.Since(t0).Milliseconds(), nil, "", err
	}
	defer sess.Close()

	deadline := time.Now().Add(3500 * time.Millisecond)
	var firstTURN *xmpp.IceServer
	for time.Now().Before(deadline) {
		svrs := sess.IceServers()
		udpCount, tcpCount = 0, 0
		turnList = nil
		firstTURN = nil
		seen := make(map[string]bool)
		for _, s := range svrs {
			if s.Username == "" {
				continue
			}
			t := strings.ToLower(s.Type)
			tr := strings.ToLower(s.Transport)
			if t == "turns" || (t == "turn" && tr == "tcp") {
				tcpCount++
				entry := fmt.Sprintf("%s:%d(%s)", s.Host, s.Port, t)
				if !seen[entry] {
					seen[entry] = true
					turnList = append(turnList, entry)
				}
				if firstTURN == nil {
					sc := s
					firstTURN = &sc
				}
			} else if t == "turn" && (tr == "udp" || tr == "") {
				udpCount++
				entry := fmt.Sprintf("%s:%d(udp)", s.Host, s.Port)
				if !seen[entry] {
					seen[entry] = true
					turnList = append(turnList, entry)
				}
				if firstTURN == nil {
					sc := s
					firstTURN = &sc
				}
			}
		}
		if udpCount > 0 || tcpCount > 0 {
			break
		}
		select {
		case <-ctx.Done():
			return kind, 0, 0, time.Since(t0).Milliseconds(), nil, "", ctx.Err()
		case <-time.After(150 * time.Millisecond):
		}
	}
	if serverUDP != "" && firstTURN != nil {
		if srvAddr, rErr := net.ResolveUDPAddr("udp4", strings.TrimSpace(serverUDP)); rErr == nil {
			c, r, aErr := allocateTurnRelay(*firstTURN, target.Domain, cfg.InsecureTLS)
			if aErr != nil {
				relayStatus = fmt.Sprintf("allocate err: %v", aErr)
			} else {
				_, wErr := r.WriteTo([]byte{0x80, 0x00, 0x00, 0x00}, srvAddr)
				if wErr != nil {
					// Test real end-to-end TURN-to-TURN (turn_p2p) packet delivery
					p2pOK := false
					if c2, r2, aErr2 := allocateTurnRelay(*firstTURN, target.Domain, cfg.InsecureTLS); aErr2 == nil {
						if r2Addr, ok := r2.LocalAddr().(*net.UDPAddr); ok {
							if _, wErr2 := r.WriteTo([]byte("P2P_PING"), r2Addr); wErr2 == nil {
								_ = r2.SetReadDeadline(time.Now().Add(800 * time.Millisecond))
								var tmp [64]byte
								if n2, _, rErr2 := r2.ReadFrom(tmp[:]); rErr2 == nil && n2 > 0 {
									p2pOK = true
								}
							}
						}
						_ = r2.Close()
						c2.Close()
					}
					if p2pOK {
						relayStatus = "VPS запрещён, но TURN-to-TURN (turn_p2p) РАБОТАЕТ (эхо ОК)"
					} else {
						relayStatus = "VPS/P2P дропает пакеты — используйте turn_video (TURN→JVB)"
					}
				} else {
					relayStatus = "перенаправление на VPS разрешено"
				}
				_ = r.Close()
				c.Close()
			}
		}
	}
	return kind, udpCount, tcpCount, time.Since(t0).Milliseconds(), turnList, relayStatus, nil
}

type connectedUDPConn struct {
	*net.UDPConn
}

func (c *connectedUDPConn) ReadFrom(b []byte) (int, net.Addr, error) {
	n, err := c.UDPConn.Read(b)
	return n, c.UDPConn.RemoteAddr(), err
}

func (c *connectedUDPConn) WriteTo(b []byte, _ net.Addr) (int, error) {
	return c.UDPConn.Write(b)
}

// SealRTPDirect wraps an ASTP packet in a 12-byte RTP header for TURN relay transport.
func SealRTPDirect(cipher *proto.ASTPCipher, tag uint16, payload []byte, seq uint16, ssrc uint32) ([]byte, error) {
	return sealRTPDirect(cipher, tag, payload, seq, ssrc)
}

// OpenRTPDirect unwraps a 12-byte RTP header and decrypts the ASTP packet.
func OpenRTPDirect(cipher *proto.ASTPCipher, pkt []byte, expectedTag uint16, allowUntagged bool) (uint16, []byte, error) {
	return openRTPDirect(cipher, pkt, expectedTag, allowUntagged)
}

// PickRoomTurn deterministically selects the best TURN server from XMPP extdisco (preferring UDP TURN, then TCP/TLS TURN).
func PickRoomTurn(servers []xmpp.IceServer) (xmpp.IceServer, bool) {
	var bestUDP, bestTCP *xmpp.IceServer
	for i := range servers {
		s := servers[i]
		if isUDPTurnServer(s) {
			if bestUDP == nil || s.Host < bestUDP.Host {
				cp := s
				bestUDP = &cp
			}
		} else if s.Type == "turn" || s.Type == "turns" {
			if bestTCP == nil || s.Host < bestTCP.Host {
				cp := s
				bestTCP = &cp
			}
		}
	}
	if bestUDP != nil {
		return *bestUDP, true
	}
	if bestTCP != nil {
		return *bestTCP, true
	}
	return xmpp.IceServer{}, false
}

// PickRoomTurnTLS selects a TCP/TLS TURN (:443) server from XMPP extdisco, falling back to UDP TURN.
func PickRoomTurnTLS(servers []xmpp.IceServer) (xmpp.IceServer, bool) {
	var bestTLS, bestAny *xmpp.IceServer
	for i := range servers {
		s := servers[i]
		if strings.EqualFold(s.Type, "turns") {
			if bestTLS == nil || s.Host < bestTLS.Host {
				cp := s
				bestTLS = &cp
			}
		} else if s.Type == "turn" {
			if bestAny == nil || s.Host < bestAny.Host {
				cp := s
				bestAny = &cp
			}
		}
	}
	if bestTLS != nil {
		return *bestTLS, true
	}
	if bestAny != nil {
		return *bestAny, true
	}
	return xmpp.IceServer{}, false
}

// PickRoomTurnDistinct selects a TURN server different from index 0 (for cross-TURN relay to bypass --no-loopback-peers).
func PickRoomTurnDistinct(servers []xmpp.IceServer, avoidHost string) (xmpp.IceServer, bool) {
	var fallback *xmpp.IceServer
	for i := range servers {
		s := servers[i]
		if !isUDPTurnServer(s) && !strings.EqualFold(s.Type, "turns") && !strings.EqualFold(s.Type, "turn") {
			continue
		}
		if isUDPTurnServer(s) && s.Host != avoidHost {
			return s, true
		}
		if fallback == nil && s.Host != avoidHost {
			cp := s
			fallback = &cp
		}
	}
	if fallback != nil {
		return *fallback, true
	}
	return PickRoomTurn(servers)
}

// AllocateTurnRelay opens a TURN allocation (UDP or TCP/TLS) on a room TURN server.
func AllocateTurnRelay(s xmpp.IceServer, realm string, insecureTLS bool) (*turn.Client, net.PacketConn, error) {
	return allocateTurnRelay(s, realm, insecureTLS)
}

// VerifyDionTurn tests that at least one TURN server in DionJoinInfo actually allocates a relay.
func VerifyDionTurn(ctx context.Context, info *providers.DionJoinInfo, insecureTLS bool) bool {
	if info == nil {
		return false
	}
	for _, s := range dionIceToXmpp(info.IceServers) {
		if ctx.Err() != nil {
			return false
		}
		t := strings.ToLower(s.Type)
		if t != "turn" && t != "turns" {
			continue
		}
		if s.Username == "" {
			continue
		}
		c, r, err := allocateTurnRelay(s, "dion.vc", insecureTLS)
		if err == nil {
			_ = r.Close()
			c.Close()
			return true
		}
	}
	return false
}

func isUDPTurnServer(s xmpp.IceServer) bool {
	t := strings.ToLower(s.Type)
	tr := strings.ToLower(s.Transport)
	return t == "turn" && (tr == "udp" || tr == "")
}

func allocateTurnRelay(s xmpp.IceServer, realm string, insecureTLS bool) (*turn.Client, net.PacketConn, error) {
	t := strings.ToLower(s.Type)
	forceUDP := isUDPTurnServer(s)
	port := s.Port
	if port == 0 {
		if t == "turns" {
			port = 5349
		} else {
			port = 3478
		}
	}
	hostPort := fmt.Sprintf("%s:%d", s.Host, port)
	var pktConn net.PacketConn
	var udpConn *net.UDPConn
	if forceUDP {
		raddr, err := net.ResolveUDPAddr("udp4", hostPort)
		if err != nil {
			return nil, nil, err
		}
		uc, err := net.DialUDP("udp4", nil, raddr)
		if err != nil {
			return nil, nil, err
		}
		_ = uc.SetReadBuffer(8 * 1024 * 1024)
		_ = uc.SetWriteBuffer(8 * 1024 * 1024)
		_ = uc.SetDeadline(time.Now().Add(3 * time.Second))
		udpConn = uc
		pktConn = &connectedUDPConn{uc}
	} else {
		d := net.Dialer{Timeout: 4 * time.Second, KeepAlive: 15 * time.Second}
		rawConn, err := d.Dial("tcp4", hostPort)
		if err != nil {
			return nil, nil, err
		}
		_ = rawConn.SetDeadline(time.Now().Add(5 * time.Second))
		if tc, ok := rawConn.(*net.TCPConn); ok {
			_ = tc.SetNoDelay(true)
			_ = tc.SetKeepAlive(true)
			_ = tc.SetKeepAlivePeriod(15 * time.Second)
			_ = tc.SetReadBuffer(2 * 1024 * 1024)
			_ = tc.SetWriteBuffer(2 * 1024 * 1024)
		}
		if t == "turns" {
			tlsConn := tls.Client(rawConn, &tls.Config{
				ServerName:         s.Host,
				InsecureSkipVerify: insecureTLS,
			})
			if err := tlsConn.Handshake(); err != nil {
				_ = rawConn.Close()
				if insecureTLS {
					return nil, nil, err
				}
				// Auto-fallback for TURN servers with expired/self-signed certs (e.g. jitsi.postgrespro.ru:5349, dion :443)
				rawConn2, dErr := d.Dial("tcp4", hostPort)
				if dErr != nil {
					return nil, nil, err
				}
				_ = rawConn2.SetDeadline(time.Now().Add(5 * time.Second))
				if tc2, ok := rawConn2.(*net.TCPConn); ok {
					_ = tc2.SetNoDelay(true)
					_ = tc2.SetKeepAlive(true)
					_ = tc2.SetKeepAlivePeriod(15 * time.Second)
					_ = tc2.SetReadBuffer(2 * 1024 * 1024)
					_ = tc2.SetWriteBuffer(2 * 1024 * 1024)
				}
				tlsConn2 := tls.Client(rawConn2, &tls.Config{
					ServerName:         s.Host,
					InsecureSkipVerify: true,
				})
				if err2 := tlsConn2.Handshake(); err2 != nil {
					_ = rawConn2.Close()
					return nil, nil, err
				}
				log.Printf("[TURN-DIRECT] TLS cert verify failed for %s (%v), connected with InsecureSkipVerify", hostPort, err)
				rawConn = rawConn2
				pktConn = turn.NewSTUNConn(tlsConn2)
			} else {
				pktConn = turn.NewSTUNConn(tlsConn)
			}
		} else {
			pktConn = turn.NewSTUNConn(rawConn)
		}
		defer func() {
			// Clear handshake/allocate deadline if Allocate succeeded; harmless if closed.
			_ = rawConn.SetDeadline(time.Time{})
		}()
	}

	tcClient, err := turn.NewClient(&turn.ClientConfig{
		STUNServerAddr: hostPort,
		TURNServerAddr: hostPort,
		Conn:           pktConn,
		Username:       s.Username,
		Password:       s.Password,
		Realm:          realm,
		Net:            wrtc.NewAndroidSafeNet(),
	})
	if err != nil {
		_ = pktConn.Close()
		return nil, nil, err
	}
	if err := tcClient.Listen(); err != nil {
		tcClient.Close()
		return nil, nil, err
	}
	relay, err := tcClient.Allocate()
	if err != nil {
		tcClient.Close()
		if realm != "" && strings.Contains(err.Error(), "401") {
			return allocateTurnRelay(s, "", insecureTLS)
		}
		return nil, nil, err
	}
	if udpConn != nil {
		_ = udpConn.SetDeadline(time.Time{})
	}
	return tcClient, relay, nil
}

// RunTurnDirectClient connects via TURN (auto | udp | tcp | both)
// directly to the VPS UDP port using RTP-wrapped ASTP without joining a call.
func RunTurnDirectClient(
	ctx context.Context,
	roomURL, password, serverUDPAddr, clientID, turnProto string,
	numWorkers int,
	cfg config.WrtcConfig,
	openTun func(ip, dns string, mtu int) (TunIO, error),
	stats *TurnDirectStats,
	rebindCh <-chan struct{},
) error {
	if numWorkers < 1 {
		numWorkers = 1
	}
	if numWorkers > 36 {
		numWorkers = 36
	}
	turnProto = strings.ToLower(strings.TrimSpace(turnProto))
	if turnProto == "mixed" {
		turnProto = "both"
	}
	if turnProto == "" {
		turnProto = "auto"
	}
	srvAddr, err := net.ResolveUDPAddr("udp4", serverUDPAddr)
	if err != nil {
		return fmt.Errorf("invalid server UDP addr %q: %w", serverUDPAddr, err)
	}
	cipher, err := proto.NewASTPCipher(password)
	if err != nil {
		return err
	}

	targets, err := config.ParseRoomURLs(roomURL)
	if err != nil {
		return err
	}
	fmt.Println("STEP|1/5 Получение TURN-релеев...")
	log.Printf("[TURN-DIRECT] Fetching TURN credentials from %d domain(s)...", len(targets))
	type credSet struct {
		udp   []xmpp.IceServer
		tcp   []xmpp.IceServer
		realm string
	}
	numGroups := numWorkers
	if numGroups > 12 {
		numGroups = 12
	}
	if numGroups < len(targets) {
		numGroups = len(targets)
	}
	if numGroups < 1 {
		numGroups = 1
	}
	credPool := make([]credSet, 0, numGroups)
	var credMu sync.Mutex
	var credWg sync.WaitGroup
	var g0Once sync.Once
	g0Done := make(chan struct{})
	for g := 0; g < numGroups; g++ {
		credWg.Add(1)
		go func(gIdx int) {
			defer credWg.Done()
			t := targets[gIdx%len(targets)]
			gRoom := t.RawURL
			if gIdx >= len(targets) && providers.DetectProvider(t.Domain) == providers.ProviderStandardJitsi {
				gRoom = fmt.Sprintf("%s-g%d", t.RawURL, gIdx)
			}
			uT, tT, rlm, gErr := fetchTurnServers(ctx, gRoom, cfg)
			if gErr == nil && (len(uT) > 0 || len(tT) > 0) {
				credMu.Lock()
				credPool = append(credPool, credSet{udp: uT, tcp: tT, realm: rlm})
				credMu.Unlock()
				g0Once.Do(func() { close(g0Done) })
			} else if gErr != nil {
				log.Printf("[TURN-DIRECT] ЗВОНОК НЕ РАБОЧИЙ (%s): %v — замените звонок или сервис", gRoom, gErr)
			}
		}(g)
	}
	credDone := make(chan struct{})
	go func() {
		credWg.Wait()
		g0Once.Do(func() { close(g0Done) })
		close(credDone)
	}()

	select {
	case <-g0Done:
	case <-ctx.Done():
		return ctx.Err()
	}
	credMu.Lock()
	if len(credPool) == 0 {
		credMu.Unlock()
		// Wait for any other group if group 0 failed
		select {
		case <-credDone:
		case <-ctx.Done():
			return ctx.Err()
		}
		credMu.Lock()
		if len(credPool) == 0 {
			credMu.Unlock()
			return fmt.Errorf("звонок не рабочий (%s): не получены TURN-креды", roomURL)
		}
	}
	udpTurns := credPool[0].udp
	tcpTurns := credPool[0].tcp
	realm := credPool[0].realm
	credMu.Unlock()
	fmt.Printf("STEP|3/5 Аллокация TURN (%d UDP / %d TCP)...\n", len(udpTurns), len(tcpTurns))
	log.Printf("[TURN-DIRECT] Group 0 ready (%d UDP + %d TCP/TLS relays), dialing %s (%d workers)...",
		len(udpTurns), len(tcpTurns), srvAddr, numWorkers)

	type workerRelay struct {
		client *turn.Client
		relay  net.PacketConn
	}

	var activeList []xmpp.IceServer
	var firstClient *turn.Client
	var firstRelay net.PacketConn
	var authResp proto.AuthResponse
	ssrcBase := rand.Uint32()

	tryAuth := func(c *turn.Client, r net.PacketConn) (proto.AuthResponse, error) {
		var resp proto.AuthResponse
		reqBytes, _ := json.Marshal(proto.AuthRequest{ClientID: clientID, DevicePass: cfg.DevicePass})
		authWire, err := sealRTPDirect(cipher, proto.TagUntagged, reqBytes, 1, ssrcBase)
		if err != nil {
			return resp, err
		}
		for attempt := 0; attempt < 2; attempt++ {
			if _, err := r.WriteTo(authWire, srvAddr); err != nil {
				return resp, err
			}
			_ = r.SetReadDeadline(time.Now().Add(1500 * time.Millisecond))
			buf := make([]byte, 2048)
			n, _, err := r.ReadFrom(buf)
			if err != nil {
				continue
			}
			_, plain, err := openRTPDirect(cipher, buf[:n], proto.TagUntagged, true)
			if err != nil {
				continue
			}
			if json.Unmarshal(plain, &resp) == nil {
				if resp.OK {
					_ = r.SetReadDeadline(time.Time{})
					return resp, nil
				}
				if resp.Error != "" {
					_ = r.SetReadDeadline(time.Time{})
					return resp, fmt.Errorf("auth rejected: %s", resp.Error)
				}
			}
		}
		_ = r.SetReadDeadline(time.Time{})
		return resp, fmt.Errorf("auth timeout")
	}

	probeList := func(candidates []xmpp.IceServer, label string) (bool, *turn.Client, net.PacketConn, proto.AuthResponse) {
		for _, s := range candidates {
			c, r, err := allocateTurnRelay(s, realm, cfg.InsecureTLS)
			if err != nil {
				log.Printf("[TURN-DIRECT] %s %s (%s) allocate err: %v", label, s.Host, s.Type, err)
				continue
			}
			fmt.Println("STEP|5/5 Авторизация на VPS...")
			resp, aerr := tryAuth(c, r)
			if aerr != nil {
				log.Printf("[TURN-DIRECT] %s %s (%s) auth err: %v", label, s.Host, s.Type, aerr)
				_ = r.Close()
				c.Close()
				continue
			}
			log.Printf("[TURN-DIRECT] %s TURN active! worker 0 relay=%s via %s (%s/%s)", label, r.LocalAddr(), s.Host, s.Type, s.Transport)
			return true, c, r, resp
		}
		return false, nil, nil, proto.AuthResponse{}
	}

	toTLSFallback := func(list []xmpp.IceServer) []xmpp.IceServer {
		var out []xmpp.IceServer
		for _, item := range list {
			if strings.EqualFold(item.Type, "turn") && strings.EqualFold(item.Transport, "tcp") && item.Port == 443 {
				cp := item
				cp.Type = "turns"
				out = append(out, cp)
			}
		}
		return out
	}

	udpOK := false
	tcpOK := false
	if (turnProto == "auto" || turnProto == "udp" || turnProto == "both") && len(udpTurns) > 0 {
		probeUDPs := udpTurns
		if turnProto == "auto" && len(tcpTurns) > 0 && len(probeUDPs) > 2 {
			probeUDPs = probeUDPs[:2]
		}
		ok, c, r, resp := probeList(probeUDPs, "UDP")
		if ok {
			udpOK = true
			firstClient, firstRelay, authResp = c, r, resp
			activeList = append(activeList, udpTurns...)
		}
	}
	if turnProto == "tcp" || turnProto == "both" || (turnProto == "auto" && !udpOK) {
		if len(tcpTurns) > 0 {
			if turnProto == "both" && udpOK {
				// Interleave UDP and TCP/TLS relays 50/50 (like RTpTUN1 mixed mode)
				for _, s := range tcpTurns {
					c, r, err := allocateTurnRelay(s, realm, cfg.InsecureTLS)
					if err == nil {
						_ = r.Close()
						c.Close()
						tcpOK = true
						var interleaved []xmpp.IceServer
						maxLen := len(udpTurns)
						if len(tcpTurns) > maxLen {
							maxLen = len(tcpTurns)
						}
						for k := 0; k < maxLen; k++ {
							if k < len(udpTurns) {
								interleaved = append(interleaved, udpTurns[k])
							}
							if k < len(tcpTurns) {
								interleaved = append(interleaved, tcpTurns[k])
							}
						}
						activeList = interleaved
						log.Printf("[TURN-DIRECT] Mixed mode: interleaved %d UDP + %d TCP/TLS relays", len(udpTurns), len(tcpTurns))
						break
					}
				}
			} else {
				ok, c, r, resp := probeList(tcpTurns, "TCP/TLS")
				if ok {
					tcpOK = true
					firstClient, firstRelay, authResp = c, r, resp
					activeList = append(activeList, tcpTurns...)
				} else if tlsList := toTLSFallback(tcpTurns); len(tlsList) > 0 {
					if ok2, c2, r2, resp2 := probeList(tlsList, "TLS:443"); ok2 {
						tcpOK = true
						firstClient, firstRelay, authResp = c2, r2, resp2
						activeList = append(activeList, tlsList...)
					}
				}
			}
		}
	}
	_ = tcpOK
	// If group 0 failed (e.g. ktalk 403 CreatePermission), wait for remaining credPool domains (e.g. dion.vc) and try them
	if firstRelay == nil {
		select {
		case <-credDone:
		case <-ctx.Done():
			return ctx.Err()
		}
		credMu.Lock()
		extraSets := append([]credSet(nil), credPool...)
		credMu.Unlock()
		triedRealms := map[string]bool{realm: true}
		for _, cs := range extraSets {
			if triedRealms[cs.realm] {
				continue
			}
			triedRealms[cs.realm] = true
			if (turnProto == "auto" || turnProto == "udp" || turnProto == "both") && len(cs.udp) > 0 {
				if ok, c, r, resp := probeList(cs.udp, "UDP"); ok {
					udpOK = true
					firstClient, firstRelay, authResp = c, r, resp
					udpTurns, tcpTurns, realm = cs.udp, cs.tcp, cs.realm
					activeList = append([]xmpp.IceServer(nil), cs.udp...)
					break
				}
			}
			if (turnProto == "tcp" || turnProto == "both" || (turnProto == "auto" && !udpOK)) && len(cs.tcp) > 0 {
				if ok, c, r, resp := probeList(cs.tcp, "TCP/TLS"); ok {
					tcpOK = true
					firstClient, firstRelay, authResp = c, r, resp
					udpTurns, tcpTurns, realm = cs.udp, cs.tcp, cs.realm
					activeList = append([]xmpp.IceServer(nil), cs.tcp...)
					break
				} else if tlsList := toTLSFallback(cs.tcp); len(tlsList) > 0 {
					if ok2, c2, r2, resp2 := probeList(tlsList, "TLS:443"); ok2 {
						tcpOK = true
						firstClient, firstRelay, authResp = c2, r2, resp2
						udpTurns, tcpTurns, realm = cs.udp, tlsList, cs.realm
						activeList = append([]xmpp.IceServer(nil), tlsList...)
						break
					}
				}
			}
		}
	}
	if firstRelay == nil || !authResp.OK {
		return fmt.Errorf("TURN-direct (%s) failed to connect/auth with %s", turnProto, srvAddr)
	}

	log.Printf("[TURN-DIRECT] Authenticated: IP=%s MTU=%d Tag=0x%04x proto=%s", authResp.TunIP, authResp.MTU, authResp.ClientTag, turnProto)
	tunDev, err := openTun(authResp.TunIP, authResp.DNS, authResp.MTU)
	if err != nil {
		_ = firstRelay.Close()
		firstClient.Close()
		return err
	}
	defer tunDev.Close()

	mux := NewSharedTunMux(tunDev, numWorkers)
	mux.SetFlowPin(cfg.TurnFlowPin)
	defer mux.Close()
	go func() {
		<-ctx.Done()
		_ = mux.Close()
	}()
	stats.TotalWorkers.Store(int32(numWorkers))
	mux.SetWorkerActive(0, true)
	stats.Workers[0].Active.Store(true)
	for i := 1; i < numWorkers; i++ {
		mux.SetWorkerActive(i, false)
		stats.Workers[i].Active.Store(false)
	}
	stats.ActiveWorkers.Store(1)
	log.Printf("[TURN-DIRECT] Active workers: 1/%d (allocating %d background workers...)", numWorkers, numWorkers-1)

	pickServerForWorker := func(wIdx int, attempt int) (xmpp.IceServer, string) {
		credMu.Lock()
		defer credMu.Unlock()
		if len(credPool) == 0 {
			if cfg.TurnBalance {
				return activeList[(wIdx+attempt)%len(activeList)], realm
			}
			return activeList[attempt%len(activeList)], realm
		}
		buildPool := func(cs credSet) []xmpp.IceServer {
			var pool []xmpp.IceServer
			switch turnProto {
			case "udp":
				pool = cs.udp
			case "tcp":
				pool = cs.tcp
			case "both":
				if udpOK && len(cs.udp) > 0 && len(cs.tcp) > 0 {
					maxL := len(cs.udp)
					if len(cs.tcp) > maxL {
						maxL = len(cs.tcp)
					}
					for k := 0; k < maxL; k++ {
						if k < len(cs.udp) {
							pool = append(pool, cs.udp[k])
						}
						if k < len(cs.tcp) {
							pool = append(pool, cs.tcp[k])
						}
					}
				} else if len(cs.tcp) > 0 {
					pool = cs.tcp
				} else if udpOK {
					pool = cs.udp
				}
			default: // auto
				if udpOK && len(cs.udp) > 0 {
					pool = cs.udp
				} else if len(cs.tcp) > 0 {
					pool = cs.tcp
				} else {
					pool = cs.udp
				}
			}
			if len(pool) == 0 {
				pool = activeList
			}
			return pool
		}
		if !cfg.TurnBalance {
			cs := credPool[attempt%len(credPool)]
			p := buildPool(cs)
			return p[attempt%len(p)], cs.realm
		}
		// Balanced round-robin across all unique (credSet, TURN host) pairs
		type srvItem struct {
			srv   xmpp.IceServer
			realm string
		}
		var flat []srvItem
		perSet := make([][]srvItem, len(credPool))
		maxPerSet := 0
		for i, cs := range credPool {
			for _, s := range buildPool(cs) {
				perSet[i] = append(perSet[i], srvItem{srv: s, realm: cs.realm})
			}
			if len(perSet[i]) > maxPerSet {
				maxPerSet = len(perSet[i])
			}
		}
		for k := 0; k < maxPerSet; k++ {
			for i := range credPool {
				if k < len(perSet[i]) {
					flat = append(flat, perSet[i][k])
				}
			}
		}
		if len(flat) == 0 {
			return activeList[(wIdx+attempt)%len(activeList)], realm
		}
		chosen := flat[(wIdx+attempt)%len(flat)]
		return chosen.srv, chosen.realm
	}

	var epochMu sync.Mutex
	workerCancels := make([]context.CancelFunc, numWorkers)
	epochCtx, epochCancel := context.WithCancel(ctx)
	rotateEpoch := func(reason string, staggered bool) {
		if !staggered {
			epochMu.Lock()
			oldCancel := epochCancel
			epochCtx, epochCancel = context.WithCancel(ctx)
			epochMu.Unlock()
			log.Printf("[TURN-DIRECT] Rotating all TURN relays (%s)...", reason)
			oldCancel()
			return
		}
		log.Printf("[TURN-DIRECT] Rolling TURN relay refresh (%s)...", reason)
		const waves = 6
		for wave := 0; wave < waves; wave++ {
			if ctx.Err() != nil {
				return
			}
			epochMu.Lock()
			for i := wave; i < numWorkers; i += waves {
				if workerCancels[i] != nil {
					workerCancels[i]()
				}
			}
			epochMu.Unlock()
			if wave < waves-1 {
				select {
				case <-ctx.Done():
					return
				case <-time.After(800 * time.Millisecond):
				}
			}
		}
	}
	getEpochCtx := func() context.Context {
		epochMu.Lock()
		c := epochCtx
		epochMu.Unlock()
		return c
	}

	// Background network-change rebind + randomized 30m..95m TURN credential refresh
	go func() {
		nextRefreshDur := func() time.Duration {
			mins := 30 + rand.Intn(66) // 30..95 minutes
			secs := rand.Intn(60)
			return time.Duration(mins)*time.Minute + time.Duration(secs)*time.Second
		}
		refreshTimer := time.NewTimer(nextRefreshDur())
		defer refreshTimer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-rebindCh:
				rotateEpoch("network change", false)
			case <-refreshTimer.C:
				var freshPool []credSet
				var freshMu sync.Mutex
				var freshWg sync.WaitGroup
				for g := 0; g < numGroups; g++ {
					freshWg.Add(1)
					go func(gIdx int) {
						defer freshWg.Done()
						t := targets[gIdx%len(targets)]
						gRoom := t.RawURL
						if gIdx >= len(targets) && providers.DetectProvider(t.Domain) == providers.ProviderStandardJitsi {
							gRoom = fmt.Sprintf("%s-r%d-%d", t.RawURL, time.Now().Unix()%1000, gIdx)
						}
						rCtx, rCancel := context.WithTimeout(ctx, 10*time.Second)
						uT, tT, rlm, gErr := fetchTurnServers(rCtx, gRoom, cfg)
						rCancel()
						if gErr == nil && (len(uT) > 0 || len(tT) > 0) {
							freshMu.Lock()
							freshPool = append(freshPool, credSet{udp: uT, tcp: tT, realm: rlm})
							freshMu.Unlock()
						}
					}(g)
				}
				freshWg.Wait()
				if len(freshPool) > 0 {
					credMu.Lock()
					credPool = freshPool
					credMu.Unlock()
					rotateEpoch("scheduled TURN cred refresh", true)
				}
				refreshTimer.Reset(nextRefreshDur())
			}
		}
	}()

	var wg sync.WaitGroup
	for idx := 0; idx < numWorkers; idx++ {
		wg.Add(1)
		var initial workerRelay
		if idx == 0 {
			initial = workerRelay{client: firstClient, relay: firstRelay}
		}
		go func(wIdx int, initial workerRelay) {
			defer wg.Done()
			wr := initial
			ssrc := ssrcBase + uint32(wIdx)
			var seq atomic.Uint32

			if wIdx > 0 {
				select {
				case <-credDone:
				case <-ctx.Done():
					return
				}
				// Stagger dials slightly so TURN servers don't drop SYNs under burst
				select {
				case <-time.After(time.Duration(wIdx%8) * 35 * time.Millisecond):
				case <-ctx.Done():
					return
				}
			}

			attempt := 0
			for ctx.Err() == nil {
				if wr.relay == nil {
					mux.SetWorkerActive(wIdx, false)
					stats.Workers[wIdx].Active.Store(false)
					stats.ActiveWorkers.Store(int32(mux.ActiveCount()))
					s, wRealm := pickServerForWorker(wIdx, attempt)
					attempt++
					c, r, err := allocateTurnRelay(s, wRealm, cfg.InsecureTLS)
					if err != nil {
						log.Printf("[TURN-DIRECT] worker %d allocate failed (%v)", wIdx, err)
						waitDur := 750 * time.Millisecond
						if strings.Contains(err.Error(), "486") {
							waitDur = 3 * time.Second
						}
						select {
						case <-ctx.Done():
							return
						case <-time.After(waitDur):
							continue
						}
					}
					wr = workerRelay{client: c, relay: r}
					log.Printf("[TURN-DIRECT] worker %d active relay=%s via %s (%s/%s)", wIdx, r.LocalAddr(), s.Host, s.Type, s.Transport)
				}
				// Warm up CreatePermission + register relay on VPS before taking traffic
				for k := 0; k < 2; k++ {
					if kaWire, kErr := sealRTPDirect(cipher, authResp.ClientTag, []byte{0x01}, uint16(seq.Add(1)), ssrc); kErr == nil {
						_, _ = wr.relay.WriteTo(kaWire, srvAddr)
					}
					if k == 0 {
						time.Sleep(20 * time.Millisecond)
					}
				}
				mux.SetWorkerActive(wIdx, true)
				stats.Workers[wIdx].Active.Store(true)
				stats.ActiveWorkers.Store(int32(mux.ActiveCount()))

				wCtx, wCancel := context.WithCancel(getEpochCtx())
				epochMu.Lock()
				workerCancels[wIdx] = wCancel
				epochMu.Unlock()
				relayLoopDone := make(chan struct{})
				go func(relay net.PacketConn) {
					select {
					case <-wCtx.Done():
						_ = relay.Close()
					case <-relayLoopDone:
					}
				}(wr.relay)
				var relayWg sync.WaitGroup
				relayWg.Add(2)

				var lastRxNs atomic.Int64
				var lastDataTxNs atomic.Int64
				lastRxNs.Store(time.Now().UnixNano())

				// Downlink reader
				go func(relay net.PacketConn) {
					defer relayWg.Done()
					defer wCancel()
					buf := make([]byte, 2048)
					for {
						n, _, err := relay.ReadFrom(buf)
						if err != nil {
							return
						}
						_, plain, err := openRTPDirect(cipher, buf[:n], authResp.ClientTag, false)
						if err != nil || len(plain) == 0 {
							continue
						}
						lastRxNs.Store(time.Now().UnixNano())
						if pkts, uerr := proto.UnpackBatch(plain); uerr == nil {
							for _, p := range pkts {
								if len(p) > 0 {
									if ver := p[0] >> 4; ver == 4 || ver == 6 {
										stats.RxBytes.Add(uint64(len(p)))
										stats.RxPackets.Add(1)
										stats.Workers[wIdx].RxBytes.Add(uint64(len(p)))
										stats.Workers[wIdx].RxPackets.Add(1)
										_ = mux.WritePacket(p)
									}
								}
							}
						}
					}
				}(wr.relay)

				var lastTxNs atomic.Int64
				lastTxNs.Store(time.Now().UnixNano())

				// Keepalive + zombie-relay watchdog (4s check, 8s KA, 12s dead-relay eviction under active TX)
				go func(relay net.PacketConn) {
					defer relayWg.Done()
					sendKA := func() bool {
						// Comfort-noise sized Opus/RTP mimicry keepalive (0x01 + 32B padding)
						kaBody := make([]byte, 33)
						kaBody[0] = 0x01
						if kaWire, err := sealRTPDirect(cipher, authResp.ClientTag, kaBody, uint16(seq.Add(1)), ssrc); err == nil {
							if _, werr := relay.WriteTo(kaWire, srvAddr); werr != nil {
								return false
							}
						}
						return true
					}
					sendKA()
					t := time.NewTicker(4 * time.Second)
					defer t.Stop()
					for {
						select {
						case <-wCtx.Done():
							return
						case <-t.C:
							nowNs := time.Now().UnixNano()
							dtx := lastDataTxNs.Load()
							if dtx > 0 && nowNs-dtx < int64(10*time.Second) && nowNs-lastRxNs.Load() > int64(12*time.Second) {
								log.Printf("[TURN-DIRECT] worker %d relay stale (no RX for 12s under active TX), reconnecting...", wIdx)
								wCancel()
								return
							}
							if nowNs-lastTxNs.Load() >= int64(8*time.Second) {
								if !sendKA() {
									wCancel()
									return
								}
							}
						}
					}
				}(wr.relay)

				// Uplink writer (micro-batched)
				for wCtx.Err() == nil {
					pkts, err := mux.ReadBatchForWorkerCtx(wCtx, wIdx, 1320, 8)
					if err != nil {
						wCancel()
						break
					}
					payload := proto.PackBatch(pkts)
					var totalRawBytes uint64
					hasUnicast := false
					for _, p := range pkts {
						if len(p) >= 20 && (p[0]>>4) == 4 && p[16] < 224 && p[16] != 255 {
							hasUnicast = true
						}
						totalRawBytes += uint64(len(p))
						putTunBuf(p)
					}
					if len(payload) == 0 {
						continue
					}
					wire, err := sealRTPDirect(cipher, authResp.ClientTag, payload, uint16(seq.Add(1)), ssrc)
					if err != nil {
						continue
					}
					if _, err := wr.relay.WriteTo(wire, srvAddr); err != nil {
						wCancel()
						break
					}
					nowTx := time.Now().UnixNano()
					lastTxNs.Store(nowTx)
					if hasUnicast {
						lastDataTxNs.Store(nowTx)
					}
					stats.TxBytes.Add(totalRawBytes)
					stats.TxPackets.Add(uint64(len(pkts)))
					stats.Workers[wIdx].TxBytes.Add(totalRawBytes)
					stats.Workers[wIdx].TxPackets.Add(uint64(len(pkts)))
				}

				mux.SetWorkerActive(wIdx, false)
				stats.Workers[wIdx].Active.Store(false)
				stats.ActiveWorkers.Store(int32(mux.ActiveCount()))
				if byeWire, bErr := sealRTPDirect(cipher, authResp.ClientTag, []byte{0x02}, uint16(seq.Add(1)), ssrc); bErr == nil {
					_, _ = wr.relay.WriteTo(byeWire, srvAddr)
				}
				_ = wr.relay.Close()
				close(relayLoopDone)
				wr.client.Close()
				wr = workerRelay{}
				relayWg.Wait()

				if ctx.Err() != nil {
					return
				}
				select {
				case <-ctx.Done():
					return
				case <-time.After(300 * time.Millisecond):
				}
			}
		}(idx, initial)
	}

	<-ctx.Done()
	wg.Wait()
	return nil
}
