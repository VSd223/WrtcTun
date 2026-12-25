package tunnel

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"wrtctun/pkg/proto"
)

func tuneTCPConn(c net.Conn) {
	if tc, ok := c.(*net.TCPConn); ok {
		_ = tc.SetNoDelay(true)
		_ = tc.SetKeepAlive(true)
		_ = tc.SetKeepAlivePeriod(15 * time.Second)
		_ = tc.SetReadBuffer(1024 * 1024)
		_ = tc.SetWriteBuffer(1024 * 1024)
	}
}

func writeTCPFrame(w io.Writer, payload []byte) error {
	var hdr [2]byte
	binary.BigEndian.PutUint16(hdr[:], uint16(len(payload)))
	buf := getTunBuf(2 + len(payload))
	copy(buf[:2], hdr[:])
	copy(buf[2:], payload)
	_, err := w.Write(buf)
	putTunBuf(buf)
	return err
}

func readTCPFrame(r io.Reader, buf []byte) ([]byte, error) {
	var hdr [2]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return nil, err
	}
	n := int(binary.BigEndian.Uint16(hdr[:]))
	if n == 0 || n > len(buf) {
		return nil, fmt.Errorf("invalid tcp frame len: %d", n)
	}
	if _, err := io.ReadFull(r, buf[:n]); err != nil {
		return nil, err
	}
	return buf[:n], nil
}

type tcpPeer struct {
	clientID string
	session  string
	tunIP    [4]byte
	tag      uint16

	mu      sync.Mutex
	conns   []net.Conn
	rrIndex int
}

func (p *tcpPeer) addConn(c net.Conn) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.conns = append(p.conns, c)
}

func (p *tcpPeer) removeConn(c net.Conn) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for i, ex := range p.conns {
		if ex == c {
			p.conns = append(p.conns[:i], p.conns[i+1:]...)
			break
		}
	}
}

func (p *tcpPeer) pickConn() net.Conn {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.conns) == 0 {
		return nil
	}
	c := p.conns[p.rrIndex%len(p.conns)]
	p.rrIndex = (p.rrIndex + 1) % len(p.conns)
	return c
}

// DirectTCPServer accepts ASTP-encrypted IP packets over raw TCP (:51822)
// without requiring any Jitsi/Ktalk call or TURN relay.
type DirectTCPServer struct {
	ln       net.Listener
	cipher   *proto.ASTPCipher
	mtu      int
	onPacket func([]byte)

	mu         sync.RWMutex
	byTag      map[uint16]*tcpPeer
	byClientID map[string]*tcpPeer
	nextHost   byte
}

func NewDirectTCPServer(listenAddr, password string, mtu int, onPacket func([]byte)) (*DirectTCPServer, error) {
	ln, err := net.Listen("tcp4", listenAddr)
	if err != nil {
		return nil, err
	}
	cipher, err := proto.NewASTPCipher(password)
	if err != nil {
		_ = ln.Close()
		return nil, err
	}
	return &DirectTCPServer{
		ln:         ln,
		cipher:     cipher,
		mtu:        mtu,
		onPacket:   onPacket,
		byTag:      make(map[uint16]*tcpPeer),
		byClientID: make(map[string]*tcpPeer),
		nextHost:   150,
	}, nil
}

func (s *DirectTCPServer) Run(ctx context.Context) {
	go func() {
		<-ctx.Done()
		_ = s.ln.Close()
	}()
	for {
		c, err := s.ln.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			continue
		}
		tuneTCPConn(c)
		go s.handleConn(ctx, c)
	}
}

func (s *DirectTCPServer) allocatePeer(clientID string, c net.Conn) *tcpPeer {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ex, ok := s.byClientID[clientID]; ok {
		ex.addConn(c)
		return ex
	}
	host := s.nextHost
	if host < 150 || host > 250 {
		host = 150
	}
	s.nextHost = host + 1
	ip := [4]byte{172, 112, 224, host}
	tag := proto.ClientTagFromIPv4(ip)
	peer := &tcpPeer{
		clientID: clientID,
		session:  uuid.NewString(),
		tunIP:    ip,
		tag:      tag,
	}
	peer.addConn(c)
	s.byClientID[clientID] = peer
	s.byTag[tag] = peer
	return peer
}

func (s *DirectTCPServer) handleConn(ctx context.Context, c net.Conn) {
	defer c.Close()
	buf := make([]byte, 2048)
	var peer *tcpPeer
	defer func() {
		if peer != nil {
			peer.removeConn(c)
		}
	}()

	for ctx.Err() == nil {
		frame, err := readTCPFrame(c, buf)
		if err != nil {
			return
		}
		if len(frame) < proto.ASTPClientTagSize+proto.ASTPNonceSize+proto.ASTPTagSize {
			continue
		}
		tag := binary.BigEndian.Uint16(frame[:2])
		if tag == proto.TagUntagged {
			_, plain, err := s.cipher.OpenTagged(frame, proto.TagUntagged, true)
			if err != nil {
				continue
			}
			var req proto.AuthRequest
			if json.Unmarshal(plain, &req) != nil || req.ClientID == "" {
				continue
			}
			peer = s.allocatePeer(req.ClientID, c)
			resp := proto.AuthResponse{
				OK:        true,
				SessionID: peer.session,
				TunIP:     fmt.Sprintf("%d.%d.%d.%d", peer.tunIP[0], peer.tunIP[1], peer.tunIP[2], peer.tunIP[3]),
				Gateway:   "172.112.224.2",
				Mask:      "255.255.255.0",
				DNS:       "77.88.8.8,77.88.8.1",
				MTU:       1380,
				ClientTag: peer.tag,
			}
			if s.mtu > 0 && s.mtu < resp.MTU {
				resp.MTU = s.mtu
			}
			b, _ := json.Marshal(resp)
			if wire, err := s.cipher.SealWithHeadroom(proto.ASTPClientTagSize, proto.TagUntagged, b); err == nil {
				_ = writeTCPFrame(c, wire)
			}
			log.Printf("[DIRECT-TCP] Auth OK client=%s ip=%s tag=0x%04x from=%s", req.ClientID, resp.TunIP, peer.tag, c.RemoteAddr())
			continue
		}

		if peer == nil {
			s.mu.RLock()
			peer = s.byTag[tag]
			s.mu.RUnlock()
			if peer == nil {
				continue
			}
			peer.addConn(c)
		}
		_, plain, err := s.cipher.OpenTagged(frame, peer.tag, false)
		if err != nil || len(plain) == 0 {
			continue
		}
		if plain[0] == 0x01 {
			continue
		}
		if ver := plain[0] >> 4; ver == 4 || ver == 6 {
			if s.onPacket != nil {
				s.onPacket(plain)
			}
		}
	}
}

func (s *DirectTCPServer) SendToClient(pkt []byte) bool {
	if len(pkt) < 20 || pkt[0]>>4 != 4 {
		return false
	}
	tag := (uint16(pkt[18]) << 8) | uint16(pkt[19])
	s.mu.RLock()
	peer := s.byTag[tag]
	s.mu.RUnlock()
	if peer == nil {
		return false
	}
	c := peer.pickConn()
	if c == nil {
		return false
	}
	wire, err := s.cipher.SealWithHeadroom(proto.ASTPClientTagSize, tag, pkt)
	if err != nil {
		return false
	}
	return writeTCPFrame(c, wire) == nil
}

// RunTCPDirectClient connects directly over TCP to serverTCPAddr with N parallel workers.
func RunTCPDirectClient(
	ctx context.Context,
	password, serverTCPAddr, clientID string,
	numWorkers int,
	openTun func(ip, dns string, mtu int) (TunIO, error),
	stats *TurnDirectStats,
) error {
	if numWorkers < 1 {
		numWorkers = 1
	}
	if numWorkers > 36 {
		numWorkers = 36
	}
	cipher, err := proto.NewASTPCipher(password)
	if err != nil {
		return err
	}

	dialAndAuth := func() (net.Conn, proto.AuthResponse, error) {
		var resp proto.AuthResponse
		d := net.Dialer{Timeout: 6 * time.Second, KeepAlive: 15 * time.Second}
		c, err := d.DialContext(ctx, "tcp4", serverTCPAddr)
		if err != nil {
			return nil, resp, err
		}
		tuneTCPConn(c)
		reqBytes, _ := json.Marshal(proto.AuthRequest{ClientID: clientID})
		wire, err := cipher.SealWithHeadroom(proto.ASTPClientTagSize, proto.TagUntagged, reqBytes)
		if err != nil {
			_ = c.Close()
			return nil, resp, err
		}
		if err := writeTCPFrame(c, wire); err != nil {
			_ = c.Close()
			return nil, resp, err
		}
		_ = c.SetReadDeadline(time.Now().Add(4 * time.Second))
		buf := make([]byte, 2048)
		frame, err := readTCPFrame(c, buf)
		_ = c.SetReadDeadline(time.Time{})
		if err != nil {
			_ = c.Close()
			return nil, resp, err
		}
		_, plain, err := cipher.OpenTagged(frame, proto.TagUntagged, true)
		if err != nil {
			_ = c.Close()
			return nil, resp, err
		}
		if err := json.Unmarshal(plain, &resp); err != nil || !resp.OK {
			_ = c.Close()
			return nil, resp, fmt.Errorf("tcp auth rejected")
		}
		return c, resp, nil
	}

	log.Printf("[TCP-DIRECT] Dialing %s (%d workers)...", serverTCPAddr, numWorkers)
	c0, authResp, err := dialAndAuth()
	if err != nil {
		return fmt.Errorf("TCP-direct connect failed: %w", err)
	}

	log.Printf("[TCP-DIRECT] Authenticated: IP=%s MTU=%d Tag=0x%04x", authResp.TunIP, authResp.MTU, authResp.ClientTag)
	tunDev, err := openTun(authResp.TunIP, authResp.DNS, authResp.MTU)
	if err != nil {
		_ = c0.Close()
		return err
	}
	defer tunDev.Close()

	mux := NewSharedTunMux(tunDev, numWorkers)
	defer mux.Close()
	go func() {
		<-ctx.Done()
		_ = mux.Close()
	}()

	var wg sync.WaitGroup
	for idx := 0; idx < numWorkers; idx++ {
		wg.Add(1)
		go func(wIdx int) {
			defer wg.Done()
			var conn net.Conn
			if wIdx == 0 {
				conn = c0
			}
			for ctx.Err() == nil {
				if conn == nil {
					mux.SetWorkerActive(wIdx, false)
					nc, _, derr := dialAndAuth()
					if derr != nil {
						select {
						case <-ctx.Done():
							return
						case <-time.After(500 * time.Millisecond):
							continue
						}
					}
					conn = nc
				}
				mux.SetWorkerActive(wIdx, true)
				wCtx, wCancel := context.WithCancel(ctx)
				var rw sync.WaitGroup
				rw.Add(1)
				go func(c net.Conn) {
					defer rw.Done()
					defer wCancel()
					buf := make([]byte, 2048)
					for {
						frame, err := readTCPFrame(c, buf)
						if err != nil {
							return
						}
						_, plain, err := cipher.OpenTagged(frame, authResp.ClientTag, false)
						if err != nil || len(plain) == 0 {
							continue
						}
						if ver := plain[0] >> 4; ver == 4 || ver == 6 {
							stats.RxBytes.Add(uint64(len(plain)))
							stats.RxPackets.Add(1)
							_ = mux.WritePacket(plain)
						}
					}
				}(conn)

				buf := make([]byte, 2048)
				for wCtx.Err() == nil {
					n, err := mux.ReadPacketForWorkerCtx(wCtx, wIdx, buf)
					if err != nil {
						wCancel()
						break
					}
					wire, err := cipher.SealWithHeadroom(proto.ASTPClientTagSize, authResp.ClientTag, buf[:n])
					if err != nil {
						continue
					}
					if err := writeTCPFrame(conn, wire); err != nil {
						wCancel()
						break
					}
					stats.TxBytes.Add(uint64(n))
					stats.TxPackets.Add(1)
				}

				mux.SetWorkerActive(wIdx, false)
				_ = conn.Close()
				conn = nil
				rw.Wait()
			}
		}(idx)
	}

	<-ctx.Done()
	wg.Wait()
	return nil
}

// Keep unused atomic import satisfied if needed
var _ atomic.Uint64
