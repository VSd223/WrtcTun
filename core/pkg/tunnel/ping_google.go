package tunnel

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"wrtctun/pkg/config"
	"wrtctun/pkg/proto"
)

type memTunIO struct {
	txCh      chan []byte
	closeOnce sync.Once
	doneCh    chan struct{}
	onWrite   func(pkt []byte)
}

func newMemTunIO(onWrite func(pkt []byte)) *memTunIO {
	return &memTunIO{
		txCh:    make(chan []byte, 128),
		doneCh:  make(chan struct{}),
		onWrite: onWrite,
	}
}

func (m *memTunIO) ReadPacket(buf []byte) (int, error) {
	select {
	case <-m.doneCh:
		return 0, io.EOF
	case pkt := <-m.txCh:
		n := copy(buf, pkt)
		return n, nil
	}
}

func (m *memTunIO) WritePacket(pkt []byte) error {
	if m.onWrite != nil {
		m.onWrite(pkt)
	}
	return nil
}

func (m *memTunIO) Close() error {
	m.closeOnce.Do(func() { close(m.doneCh) })
	return nil
}

func (m *memTunIO) send(pkt []byte) {
	if len(pkt) == 0 {
		return
	}
	cp := make([]byte, len(pkt))
	copy(cp, pkt)
	select {
	case <-m.doneCh:
	case m.txCh <- cp:
	default:
	}
}

func ipChecksum(b []byte) uint16 {
	var sum uint32
	for i := 0; i+1 < len(b); i += 2 {
		sum += uint32(binary.BigEndian.Uint16(b[i : i+2]))
	}
	if len(b)%2 == 1 {
		sum += uint32(b[len(b)-1]) << 8
	}
	for sum>>16 != 0 {
		sum = (sum & 0xFFFF) + (sum >> 16)
	}
	return ^uint16(sum)
}

func transportChecksum(srcIP, dstIP net.IP, protoNum byte, seg []byte) uint16 {
	s4 := srcIP.To4()
	d4 := dstIP.To4()
	var sum uint32
	sum += uint32(binary.BigEndian.Uint16(s4[0:2]))
	sum += uint32(binary.BigEndian.Uint16(s4[2:4]))
	sum += uint32(binary.BigEndian.Uint16(d4[0:2]))
	sum += uint32(binary.BigEndian.Uint16(d4[2:4]))
	sum += uint32(protoNum)
	sum += uint32(len(seg))
	for i := 0; i+1 < len(seg); i += 2 {
		sum += uint32(binary.BigEndian.Uint16(seg[i : i+2]))
	}
	if len(seg)%2 == 1 {
		sum += uint32(seg[len(seg)-1]) << 8
	}
	for sum>>16 != 0 {
		sum = (sum & 0xFFFF) + (sum >> 16)
	}
	return ^uint16(sum)
}

func buildUDPPacket(srcIP, dstIP net.IP, srcPort, dstPort uint16, payload []byte) []byte {
	s4 := srcIP.To4()
	d4 := dstIP.To4()
	if s4 == nil || d4 == nil {
		return nil
	}
	udpLen := 8 + len(payload)
	pkt := make([]byte, 20+udpLen)
	pkt[0] = 0x45
	binary.BigEndian.PutUint16(pkt[2:4], uint16(len(pkt)))
	binary.BigEndian.PutUint16(pkt[4:6], srcPort^dstPort)
	binary.BigEndian.PutUint16(pkt[6:8], 0x4000)
	pkt[8] = 64
	pkt[9] = 17 // UDP
	copy(pkt[12:16], s4)
	copy(pkt[16:20], d4)
	binary.BigEndian.PutUint16(pkt[10:12], ipChecksum(pkt[:20]))

	binary.BigEndian.PutUint16(pkt[20:22], srcPort)
	binary.BigEndian.PutUint16(pkt[22:24], dstPort)
	binary.BigEndian.PutUint16(pkt[24:26], uint16(udpLen))
	copy(pkt[28:], payload)
	cs := transportChecksum(s4, d4, 17, pkt[20:])
	if cs == 0 {
		cs = 0xFFFF
	}
	binary.BigEndian.PutUint16(pkt[26:28], cs)
	return pkt
}

func buildDNSQueryA(txID uint16, host string) []byte {
	var buf bytes.Buffer
	var hdr [12]byte
	binary.BigEndian.PutUint16(hdr[0:2], txID)
	binary.BigEndian.PutUint16(hdr[2:4], 0x0100) // RD=1
	binary.BigEndian.PutUint16(hdr[4:6], 1)      // QDCOUNT=1
	buf.Write(hdr[:])
	for _, lbl := range strings.Split(strings.TrimSuffix(host, "."), ".") {
		if len(lbl) == 0 || len(lbl) > 63 {
			continue
		}
		buf.WriteByte(byte(len(lbl)))
		buf.WriteString(lbl)
	}
	buf.WriteByte(0)
	var tail [4]byte
	binary.BigEndian.PutUint16(tail[0:2], 1) // QTYPE=A
	binary.BigEndian.PutUint16(tail[2:4], 1) // QCLASS=IN
	buf.Write(tail[:])
	return buf.Bytes()
}

func skipDNSName(pkt []byte, off int) int {
	for off < len(pkt) {
		l := int(pkt[off])
		if l == 0 {
			return off + 1
		}
		if l&0xC0 == 0xC0 {
			if off+2 > len(pkt) {
				return -1
			}
			return off + 2
		}
		off += 1 + l
	}
	return -1
}

func parseDNSResponseA(pkt []byte, expectedTxID uint16) net.IP {
	if len(pkt) < 12 {
		return nil
	}
	if binary.BigEndian.Uint16(pkt[0:2]) != expectedTxID {
		return nil
	}
	qdCount := int(binary.BigEndian.Uint16(pkt[4:6]))
	anCount := int(binary.BigEndian.Uint16(pkt[6:8]))
	off := 12
	for i := 0; i < qdCount; i++ {
		off = skipDNSName(pkt, off)
		if off < 0 || off+4 > len(pkt) {
			return nil
		}
		off += 4
	}
	for i := 0; i < anCount; i++ {
		off = skipDNSName(pkt, off)
		if off < 0 || off+10 > len(pkt) {
			return nil
		}
		rType := binary.BigEndian.Uint16(pkt[off : off+2])
		rClass := binary.BigEndian.Uint16(pkt[off+2 : off+4])
		rdLen := int(binary.BigEndian.Uint16(pkt[off+8 : off+10]))
		off += 10
		if off+rdLen > len(pkt) {
			return nil
		}
		if rType == 1 && rClass == 1 && rdLen == 4 {
			return net.IPv4(pkt[off], pkt[off+1], pkt[off+2], pkt[off+3])
		}
		off += rdLen
	}
	return nil
}

func randUint16(minVal uint16) uint16 {
	var b [2]byte
	_, _ = rand.Read(b[:])
	v := binary.BigEndian.Uint16(b[:])
	if v < minVal {
		v += minVal
	}
	return v
}

func randUint32() uint32 {
	var b [4]byte
	_, _ = rand.Read(b[:])
	return binary.BigEndian.Uint32(b[:])
}

type memTCPConn struct {
	mt      *memTunIO
	srcIP   net.IP
	dstIP   net.IP
	srcPort uint16
	dstPort uint16

	mu         sync.Mutex
	sndUna     uint32
	sndNxt     uint32
	rcvNxt     uint32
	ipID       uint16
	synAckCh   chan uint32
	ackNotify  chan struct{}
	rxDataCh   chan []byte
	rxPending  []byte
	closed     bool
	remoteEOF  bool
	closeOnce  sync.Once
	doneCh     chan struct{}
	readDead   atomic.Int64
	writeDead  atomic.Int64
}

func newMemTCPConn(mt *memTunIO, srcIP, dstIP net.IP, srcPort, dstPort uint16) *memTCPConn {
	isn := randUint32()
	return &memTCPConn{
		mt:        mt,
		srcIP:     srcIP.To4(),
		dstIP:     dstIP.To4(),
		srcPort:   srcPort,
		dstPort:   dstPort,
		sndUna:    isn,
		sndNxt:    isn,
		ipID:      randUint16(1),
		synAckCh:  make(chan uint32, 1),
		ackNotify: make(chan struct{}, 16),
		rxDataCh:  make(chan []byte, 64),
		doneCh:    make(chan struct{}),
	}
}

func (c *memTCPConn) buildSegment(flags byte, seq, ack uint32, payload []byte) []byte {
	c.mu.Lock()
	c.ipID++
	id := c.ipID
	c.mu.Unlock()

	pkt := make([]byte, 40+len(payload))
	pkt[0] = 0x45
	binary.BigEndian.PutUint16(pkt[2:4], uint16(len(pkt)))
	binary.BigEndian.PutUint16(pkt[4:6], id)
	binary.BigEndian.PutUint16(pkt[6:8], 0x4000)
	pkt[8] = 64
	pkt[9] = 6 // TCP
	copy(pkt[12:16], c.srcIP)
	copy(pkt[16:20], c.dstIP)
	binary.BigEndian.PutUint16(pkt[10:12], ipChecksum(pkt[:20]))

	binary.BigEndian.PutUint16(pkt[20:22], c.srcPort)
	binary.BigEndian.PutUint16(pkt[22:24], c.dstPort)
	binary.BigEndian.PutUint32(pkt[24:28], seq)
	binary.BigEndian.PutUint32(pkt[28:32], ack)
	pkt[32] = 0x50 // data offset = 5 (20 bytes)
	pkt[33] = flags
	binary.BigEndian.PutUint16(pkt[34:36], 65535) // window
	copy(pkt[40:], payload)
	binary.BigEndian.PutUint16(pkt[36:38], transportChecksum(c.srcIP, c.dstIP, 6, pkt[20:]))
	return pkt
}

func (c *memTCPConn) onPacket(pkt []byte) {
	if len(pkt) < 40 || pkt[0]>>4 != 4 || pkt[9] != 6 {
		return
	}
	ihl := int(pkt[0]&0x0F) * 4
	if len(pkt) < ihl+20 {
		return
	}
	if !bytes.Equal(pkt[12:16], c.dstIP) || !bytes.Equal(pkt[16:20], c.srcIP) {
		return
	}
	tcp := pkt[ihl:]
	sp := binary.BigEndian.Uint16(tcp[0:2])
	dp := binary.BigEndian.Uint16(tcp[2:4])
	if sp != c.dstPort || dp != c.srcPort {
		return
	}
	doff := int(tcp[12]>>4) * 4
	if doff < 20 || len(tcp) < doff {
		return
	}
	seq := binary.BigEndian.Uint32(tcp[4:8])
	ack := binary.BigEndian.Uint32(tcp[8:12])
	flags := tcp[13]
	payload := tcp[doff:]

	// RST
	if flags&0x04 != 0 {
		_ = c.Close()
		return
	}

	// SYN+ACK
	if flags&0x12 == 0x12 {
		c.mu.Lock()
		if int32(ack-c.sndUna) > 0 {
			c.sndUna = ack
		}
		c.mu.Unlock()
		select {
		case c.synAckCh <- seq:
		default:
		}
		return
	}

	// ACK update
	if flags&0x10 != 0 {
		c.mu.Lock()
		if int32(ack-c.sndUna) > 0 {
			c.sndUna = ack
			select {
			case c.ackNotify <- struct{}{}:
			default:
			}
		}
		c.mu.Unlock()
	}

	needAck := false
	c.mu.Lock()
	if len(payload) > 0 {
		if seq == c.rcvNxt {
			cp := make([]byte, len(payload))
			copy(cp, payload)
			c.rcvNxt += uint32(len(payload))
			needAck = true
			select {
			case c.rxDataCh <- cp:
			default:
			}
		} else if int32(seq-c.rcvNxt) < 0 {
			// Duplicate segment; re-ACK current rcvNxt
			needAck = true
		}
	}
	if flags&0x01 != 0 { // FIN
		if seq+uint32(len(payload)) == c.rcvNxt {
			c.rcvNxt++
			needAck = true
		}
		c.remoteEOF = true
		select {
		case c.rxDataCh <- nil:
		default:
		}
	}
	ackSeq := c.sndNxt
	ackNum := c.rcvNxt
	c.mu.Unlock()

	if needAck {
		c.mt.send(c.buildSegment(0x10, ackSeq, ackNum, nil))
	}
}

func (c *memTCPConn) connect(ctx context.Context) error {
	c.mu.Lock()
	synSeq := c.sndNxt
	c.sndNxt = synSeq + 1
	c.mu.Unlock()

	for attempt := 0; attempt < 6; attempt++ {
		c.mt.send(c.buildSegment(0x02, synSeq, 0, nil))
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-c.doneCh:
			return io.ErrClosedPipe
		case srvSeq := <-c.synAckCh:
			c.mu.Lock()
			c.rcvNxt = srvSeq + 1
			nxt := c.sndNxt
			rcv := c.rcvNxt
			c.mu.Unlock()
			c.mt.send(c.buildSegment(0x10, nxt, rcv, nil))
			return nil
		case <-time.After(500 * time.Millisecond):
		}
	}
	return fmt.Errorf("TCP SYN timeout to %s:%d", c.dstIP, c.dstPort)
}

func (c *memTCPConn) Read(b []byte) (int, error) {
	for {
		c.mu.Lock()
		if len(c.rxPending) > 0 {
			n := copy(b, c.rxPending)
			c.rxPending = c.rxPending[n:]
			c.mu.Unlock()
			return n, nil
		}
		eof := c.remoteEOF
		closed := c.closed
		c.mu.Unlock()
		if closed {
			return 0, io.ErrClosedPipe
		}
		if eof {
			return 0, io.EOF
		}

		var timerCh <-chan time.Time
		if dl := c.readDead.Load(); dl > 0 {
			rem := time.Until(time.Unix(0, dl))
			if rem <= 0 {
				return 0, osTimeoutError{}
			}
			t := time.NewTimer(rem)
			timerCh = t.C
			defer t.Stop()
		}

		select {
		case <-c.doneCh:
			return 0, io.EOF
		case <-timerCh:
			return 0, osTimeoutError{}
		case chunk := <-c.rxDataCh:
			if chunk == nil {
				return 0, io.EOF
			}
			c.mu.Lock()
			c.rxPending = append(c.rxPending, chunk...)
			c.mu.Unlock()
		}
	}
}

func (c *memTCPConn) Write(b []byte) (int, error) {
	const mss = 1160
	total := 0
	for total < len(b) {
		end := total + mss
		if end > len(b) {
			end = len(b)
		}
		chunk := b[total:end]

		c.mu.Lock()
		if c.closed {
			c.mu.Unlock()
			return total, io.ErrClosedPipe
		}
		segSeq := c.sndNxt
		c.sndNxt += uint32(len(chunk))
		segEnd := c.sndNxt
		ackNum := c.rcvNxt
		c.mu.Unlock()

		seg := c.buildSegment(0x18, segSeq, ackNum, chunk)
		for retries := 0; retries < 10; retries++ {
			c.mt.send(seg)
			c.mu.Lock()
			acked := int32(c.sndUna-segEnd) >= 0
			c.mu.Unlock()
			if acked {
				break
			}
			if dl := c.writeDead.Load(); dl > 0 && time.Now().UnixNano() >= dl {
				return total, osTimeoutError{}
			}
			select {
			case <-c.doneCh:
				return total, io.ErrClosedPipe
			case <-c.ackNotify:
				c.mu.Lock()
				acked = int32(c.sndUna-segEnd) >= 0
				c.mu.Unlock()
				if acked {
					retries = 10
				}
			case <-time.After(350 * time.Millisecond):
			}
		}
		total = end
	}
	return total, nil
}

func (c *memTCPConn) Close() error {
	c.closeOnce.Do(func() {
		c.mu.Lock()
		c.closed = true
		seq := c.sndNxt
		ack := c.rcvNxt
		c.mu.Unlock()
		c.mt.send(c.buildSegment(0x11, seq, ack, nil))
		close(c.doneCh)
	})
	return nil
}

func (c *memTCPConn) LocalAddr() net.Addr {
	return &net.TCPAddr{IP: c.srcIP, Port: int(c.srcPort)}
}

func (c *memTCPConn) RemoteAddr() net.Addr {
	return &net.TCPAddr{IP: c.dstIP, Port: int(c.dstPort)}
}

func (c *memTCPConn) SetDeadline(t time.Time) error {
	_ = c.SetReadDeadline(t)
	_ = c.SetWriteDeadline(t)
	return nil
}

func (c *memTCPConn) SetReadDeadline(t time.Time) error {
	if t.IsZero() {
		c.readDead.Store(0)
	} else {
		c.readDead.Store(t.UnixNano())
	}
	return nil
}

func (c *memTCPConn) SetWriteDeadline(t time.Time) error {
	if t.IsZero() {
		c.writeDead.Store(0)
	} else {
		c.writeDead.Store(t.UnixNano())
	}
	return nil
}

type osTimeoutError struct{}

func (osTimeoutError) Error() string   { return "i/o timeout" }
func (osTimeoutError) Timeout() bool   { return true }
func (osTimeoutError) Temporary() bool { return true }

// ProbePingGoogle starts a lightweight local background tunnel (without Android VpnService),
// resolves www.google.com and performs an HTTPS GET /generate_204 request through the tunnel
// to verify real web connectivity and measure latency in milliseconds.
func ProbePingGoogle(
	ctx context.Context,
	roomURL, password, deviceID, serverUDP, serverTCP, wrtcMode string,
	cfg config.WrtcConfig,
) (int64, error) {
	pCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	var rttMs atomic.Int64
	rttMs.Store(-1)
	var probeErrMu sync.Mutex
	var probeErr error
	setProbeErr := func(err error) {
		probeErrMu.Lock()
		if probeErr == nil {
			probeErr = err
		}
		probeErrMu.Unlock()
	}

	var startOnce sync.Once

	openMemTun := func(ipStr string) (TunIO, error) {
		srcIP := net.ParseIP(ipStr)
		if srcIP == nil {
			srcIP = net.IPv4(172, 112, 224, 10)
		}
		srcIP = srcIP.To4()

		dnsPort := randUint16(20000)
		dnsTxID := randUint16(1000)
		dnsRespCh := make(chan net.IP, 4)

		var tcpConnMu sync.Mutex
		var activeTCP *memTCPConn

		var mt *memTunIO
		mt = newMemTunIO(func(pkt []byte) {
			if len(pkt) < 20 || pkt[0]>>4 != 4 {
				return
			}
			ihl := int(pkt[0]&0x0F) * 4
			if len(pkt) < ihl {
				return
			}
			switch pkt[9] {
			case 17: // UDP (DNS response)
				if len(pkt) < ihl+8 {
					return
				}
				dp := binary.BigEndian.Uint16(pkt[ihl+2 : ihl+4])
				if dp == dnsPort {
					if ip := parseDNSResponseA(pkt[ihl+8:], dnsTxID); ip != nil {
						select {
						case dnsRespCh <- ip:
						default:
						}
					}
				}
			case 6: // TCP (HTTPS to Google)
				tcpConnMu.Lock()
				tc := activeTCP
				tcpConnMu.Unlock()
				if tc != nil {
					tc.onPacket(pkt)
				}
			}
		})

		startOnce.Do(func() {
			go func() {
				// Give the single worker enough time to finish TURN/DTLS settle before probing
				select {
				case <-pCtx.Done():
					return
				case <-mt.doneCh:
					return
				case <-time.After(450 * time.Millisecond):
				}

				// Step 1: Resolve www.google.com via tunnel DNS (8.8.8.8 & 1.1.1.1)
				dnsQuery := buildDNSQueryA(dnsTxID, "www.google.com")
				var googleIP net.IP
				dnsServers := []net.IP{net.IPv4(8, 8, 8, 8), net.IPv4(1, 1, 1, 1)}
				for attempt := 0; attempt < 5 && googleIP == nil; attempt++ {
					srv := dnsServers[attempt%len(dnsServers)]
					mt.send(buildUDPPacket(srcIP, srv, dnsPort, 53, dnsQuery))
					select {
					case <-pCtx.Done():
						return
					case <-mt.doneCh:
						return
					case ip := <-dnsRespCh:
						googleIP = ip
					case <-time.After(600 * time.Millisecond):
					}
				}
				if googleIP == nil {
					googleIP = net.IPv4(142, 250, 74, 46)
				}

				// Step 2: Open TCP+TLS to www.google.com:443 and run 3 HTTP GET /generate_204 checks
				var tlsConn *tls.Conn
				openTLS := func() (*tls.Conn, error) {
					localPort := randUint16(30000)
					tc := newMemTCPConn(mt, srcIP, googleIP, localPort, 443)
					tcpConnMu.Lock()
					activeTCP = tc
					tcpConnMu.Unlock()
					if err := tc.connect(pCtx); err != nil {
						_ = tc.Close()
						return nil, fmt.Errorf("Google TCP connect (%s:443): %w", googleIP, err)
					}
					c := tls.Client(tc, &tls.Config{ServerName: "www.google.com"})
					if dl, ok := pCtx.Deadline(); ok {
						_ = c.SetDeadline(dl)
					}
					if err := c.HandshakeContext(pCtx); err != nil {
						_ = c.Close()
						return nil, fmt.Errorf("Google TLS handshake: %w", err)
					}
					return c, nil
				}

				var rtts []int64
				defer func() {
					if tlsConn != nil {
						_ = tlsConn.Close()
					}
				}()

				for probeIdx := 0; probeIdx < 3; probeIdx++ {
					if pCtx.Err() != nil {
						break
					}
					select {
					case <-mt.doneCh:
						probeIdx = 3
						continue
					default:
					}

					if tlsConn == nil {
						var err error
						tlsConn, err = openTLS()
						if err != nil {
							setProbeErr(err)
							continue
						}
					}

					connMode := "keep-alive"
					if probeIdx == 2 {
						connMode = "close"
					}
					req := fmt.Sprintf("GET /generate_204 HTTP/1.1\r\nHost: www.google.com\r\nUser-Agent: Mozilla/5.0\r\nConnection: %s\r\n\r\n", connMode)

					reqStart := time.Now()
					if _, err := tlsConn.Write([]byte(req)); err != nil {
						_ = tlsConn.Close()
						tlsConn = nil
						setProbeErr(fmt.Errorf("Google HTTP write: %w", err))
						continue
					}

					buf := make([]byte, 512)
					n, err := tlsConn.Read(buf)
					if n == 0 && err != nil {
						_ = tlsConn.Close()
						tlsConn = nil
						setProbeErr(fmt.Errorf("Google HTTP read: %w", err))
						continue
					}
					resp := string(buf[:n])
					if !strings.HasPrefix(resp, "HTTP/") {
						_ = tlsConn.Close()
						tlsConn = nil
						setProbeErr(fmt.Errorf("некорректный ответ от Google: %q", strings.TrimSpace(resp)))
						continue
					}

					ms := time.Since(reqStart).Milliseconds()
					if ms < 1 {
						ms = 1
					}
					rtts = append(rtts, ms)

					if probeIdx < 2 {
						select {
						case <-pCtx.Done():
						case <-mt.doneCh:
						case <-time.After(150 * time.Millisecond):
						}
					}
				}

				if len(rtts) > 0 {
					var sum int64
					for _, v := range rtts {
						sum += v
					}
					avg := sum / int64(len(rtts))
					if avg < 1 {
						avg = 1
					}
					if rttMs.CompareAndSwap(-1, avg) {
						cancel()
					}
					return
				}
				cancel()
			}()
		})

		return mt, nil
	}

	var runErr error
	mode := config.WrtcMode(wrtcMode)
	switch mode {
	case "turn_direct", "turn_postgres":
		effRoom := roomURL
		if mode == "turn_postgres" && !IsJitsiBoshTurnDomain(effRoom) {
			effRoom = "wrtc://jitsi.postgrespro.ru/wrtctun,wrtc://meet.pesochnitsa.net/wrtctun,wrtc://jitsi.4lapy.ru/wrtctun,wrtc://jitsi.crpt.ru/wrtctun"
		}
		runErr = RunTurnDirectClient(pCtx, effRoom, password, serverUDP, deviceID+"-ping", "auto", 1, cfg, func(ip, dns string, mtu int) (TunIO, error) {
			return openMemTun(ip)
		}, &TurnDirectStats{}, nil)
	case "tcp_direct":
		runErr = RunTCPDirectClient(pCtx, password, serverTCP, deviceID+"-ping", 1, func(ip, dns string, mtu int) (TunIO, error) {
			return openMemTun(ip)
		}, &TurnDirectStats{})
	default:
		if mode == "" {
			mode = config.ModeMediaVideo
		}
		eng, err := NewClientEngine(roomURL, password, deviceID+"-ping", mode, cfg)
		if err != nil {
			return 0, err
		}
		runErr = eng.ConnectAndRun(pCtx, func(auth *proto.AuthResponse) (TunIO, error) {
			return openMemTun(auth.TunIP)
		})
	}

	if got := rttMs.Load(); got > 0 {
		return got, nil
	}
	probeErrMu.Lock()
	pErr := probeErr
	probeErrMu.Unlock()
	if pErr != nil {
		return 0, pErr
	}
	if runErr != nil && pCtx.Err() == nil {
		return 0, runErr
	}
	return 0, fmt.Errorf("не удалось открыть www.google.com через туннель (таймаут)")
}
