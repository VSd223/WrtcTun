package tunnel

import (
	"context"
	"io"
	"sync"
	"sync/atomic"
	"time"
)

const (
	muxSendBuf       = 1024
	muxPrioBuf       = 256
	muxReturnBuf     = 4096
	muxPrioThreshold = 256
	muxMaxDwellMS    = 5
)

// isPriorityPacket classifies ICMP, DNS (53/853), TCP SYN/FIN/RST/pure-ACK,
// and small interactive packets (<= 256B) for QoS Fast-Lane delivery.
func isPriorityPacket(pkt []byte) bool {
	n := len(pkt)
	if n == 0 {
		return false
	}
	if n <= muxPrioThreshold {
		return true
	}
	ver := pkt[0] >> 4
	if ver == 4 && n >= 20 {
		ihl := int(pkt[0]&0x0f) * 4
		if ihl < 20 || n < ihl {
			return false
		}
		proto := pkt[9]
		switch proto {
		case 1: // ICMP
			return true
		case 17: // UDP
			if n >= ihl+4 {
				srcPort := uint16(pkt[ihl])<<8 | uint16(pkt[ihl+1])
				dstPort := uint16(pkt[ihl+2])<<8 | uint16(pkt[ihl+3])
				if srcPort == 53 || dstPort == 53 || srcPort == 853 || dstPort == 853 {
					return true
				}
			}
		case 6: // TCP
			if n >= ihl+14 {
				srcPort := uint16(pkt[ihl])<<8 | uint16(pkt[ihl+1])
				dstPort := uint16(pkt[ihl+2])<<8 | uint16(pkt[ihl+3])
				if srcPort == 53 || dstPort == 53 || srcPort == 853 || dstPort == 853 {
					return true
				}
				flags := pkt[ihl+13]
				if flags&0x07 != 0 { // FIN, SYN, RST
					return true
				}
				tcpHdrLen := int(pkt[ihl+12]>>4) * 4
				totLen := int(pkt[2])<<8 | int(pkt[3])
				if flags&0x10 != 0 && totLen <= ihl+tcpHdrLen { // pure ACK
					return true
				}
			}
		}
	} else if ver == 6 && n >= 40 {
		nh := pkt[6]
		switch nh {
		case 58: // ICMPv6
			return true
		case 17: // UDP
			if n >= 44 {
				srcPort := uint16(pkt[40])<<8 | uint16(pkt[41])
				dstPort := uint16(pkt[42])<<8 | uint16(pkt[43])
				if srcPort == 53 || dstPort == 53 || srcPort == 853 || dstPort == 853 {
					return true
				}
			}
		case 6: // TCP
			if n >= 54 {
				flags := pkt[53]
				if flags&0x07 != 0 {
					return true
				}
				tcpHdrLen := int(pkt[52]>>4) * 4
				payloadLen := int(pkt[4])<<8 | int(pkt[5])
				if flags&0x10 != 0 && payloadLen <= tcpHdrLen {
					return true
				}
			}
		}
	}
	return false
}

var tunPktPool = sync.Pool{
	New: func() any {
		return make([]byte, 2048)
	},
}

func getTunBuf(n int) []byte {
	b := tunPktPool.Get().([]byte)
	if cap(b) < n {
		b = make([]byte, n)
	}
	return b[:n]
}

func putTunBuf(b []byte) {
	if cap(b) >= 2048 {
		tunPktPool.Put(b[:cap(b)])
	}
}

func muxChunkSizeFor(pktSize int) int {
	switch {
	case pktSize > 1100:
		return 16
	case pktSize >= 701:
		return 12
	case pktSize >= 301:
		return 6
	case pktSize >= 101:
		return 3
	default:
		return 1
	}
}

// SharedTunMux distributes packets read from a single TunIO across N parallel workers
// using Adaptive Chunked Round-Robin + a separate priority queue for small packets
// (<= 128B such as TCP ACKs / ICMP / DNS), and decouples downlink TUN writes via a
// 512-slot returnCh so worker ReadFrom loops never stall on TUN I/O.
type SharedTunMux struct {
	base     TunIO
	queues   []chan []byte
	prios    []chan []byte
	active   []atomic.Bool
	returnCh chan []byte
	once     sync.Once
	doneCh   chan struct{}

	flowPin atomic.Bool

	rrMu         sync.Mutex
	rrIndex      int
	rrCount      int
	lastPktMS    int64
	chunkStartMS int64
}

func (m *SharedTunMux) SetFlowPin(enabled bool) {
	m.flowPin.Store(enabled)
}

func flowWorkerHash(pkt []byte) uint32 {
	n := len(pkt)
	if n < 20 {
		return 0
	}
	var h uint32 = 2166136261
	mix := func(b []byte) {
		for _, c := range b {
			h ^= uint32(c)
			h *= 16777619
		}
	}
	switch pkt[0] >> 4 {
	case 4:
		ihl := int(pkt[0]&0x0f) * 4
		mix([]byte{pkt[9]})
		mix(pkt[12:20])
		if (pkt[9] == 6 || pkt[9] == 17) && ihl >= 20 && n >= ihl+4 {
			mix(pkt[ihl : ihl+4])
		}
	case 6:
		if n >= 40 {
			mix([]byte{pkt[6]})
			mix(pkt[8:40])
			if (pkt[6] == 6 || pkt[6] == 17) && n >= 44 {
				mix(pkt[40:44])
			}
		}
	}
	return h
}

func NewSharedTunMux(base TunIO, numWorkers int) *SharedTunMux {
	if numWorkers < 1 {
		numWorkers = 1
	}
	queues := make([]chan []byte, numWorkers)
	prios := make([]chan []byte, numWorkers)
	active := make([]atomic.Bool, numWorkers)
	for i := range queues {
		queues[i] = make(chan []byte, muxSendBuf)
		prios[i] = make(chan []byte, muxPrioBuf)
		active[i].Store(true)
	}
	m := &SharedTunMux{
		base:     base,
		queues:   queues,
		prios:    prios,
		active:   active,
		returnCh: make(chan []byte, muxReturnBuf),
		doneCh:   make(chan struct{}),
	}
	go m.readLoop()
	go m.writeLoop()
	return m
}

func (m *SharedTunMux) ActiveCount() int {
	cnt := 0
	for i := range m.active {
		if m.active[i].Load() {
			cnt++
		}
	}
	return cnt
}

func (m *SharedTunMux) SetWorkerActive(workerID int, isActive bool) {
	if workerID < 0 || workerID >= len(m.active) {
		return
	}
	m.active[workerID].Store(isActive)
	if !isActive {
		// Drain stale queued packets from inactive worker so they don't sit behind a dead relay
		for {
			select {
			case pkt := <-m.queues[workerID]:
				putTunBuf(pkt)
			default:
				return
			}
		}
	}
}

func (m *SharedTunMux) writeLoop() {
	for {
		select {
		case pkt := <-m.returnCh:
			_ = m.base.WritePacket(pkt)
			putTunBuf(pkt)
		case <-m.doneCh:
			return
		}
	}
}

func (m *SharedTunMux) readLoop() {
	defer m.Close()
	buf := make([]byte, 2048)
	nQ := len(m.queues)
	for {
		n, err := m.base.ReadPacket(buf)
		if err != nil {
			return
		}
		if n == 0 {
			continue
		}
		pkt := getTunBuf(n)
		copy(pkt, buf[:n])

		nowMS := time.Now().UnixMilli()
		m.rrMu.Lock()
		if m.flowPin.Load() && nQ > 1 {
			idx := int(flowWorkerHash(pkt) % uint32(nQ))
			m.rrMu.Unlock()
			isPrio := isPriorityPacket(pkt)
			sent := false
			for attempt := 0; attempt < nQ; attempt++ {
				w := (idx + attempt) % nQ
				if !m.active[w].Load() {
					continue
				}
				if isPrio {
					select {
					case m.prios[w] <- pkt:
						sent = true
					default:
					}
				}
				if !sent {
					select {
					case m.queues[w] <- pkt:
						sent = true
					default:
					}
				}
				if sent {
					break
				}
			}
			if !sent {
				putTunBuf(pkt)
			}
			continue
		}
		if isPriorityPacket(pkt) {
			idx := m.rrIndex % nQ
			m.rrIndex = (m.rrIndex + 1) % nQ
			m.rrMu.Unlock()
			sent := false
			for attempt := 0; attempt < nQ; attempt++ {
				w := (idx + attempt) % nQ
				if !m.active[w].Load() {
					continue
				}
				select {
				case m.prios[w] <- pkt:
					sent = true
				default:
				}
				if sent {
					break
				}
			}
			if !sent {
				select {
				case m.queues[idx] <- pkt:
				default:
					putTunBuf(pkt)
				}
			}
			continue
		}

		chunkLimit := muxChunkSizeFor(n)
		if m.lastPktMS > 0 && nowMS-m.lastPktMS > 50 {
			m.rrCount = 0
			m.chunkStartMS = nowMS
		}
		if m.rrCount == 0 {
			m.chunkStartMS = nowMS
		}
		if m.rrCount >= chunkLimit || (nowMS-m.chunkStartMS >= muxMaxDwellMS && m.rrCount > 0) {
			m.rrIndex = (m.rrIndex + 1) % nQ
			m.rrCount = 0
			m.chunkStartMS = nowMS
		}
		startIdx := m.rrIndex % nQ
		m.lastPktMS = nowMS

		sent := false
		for attempt := 0; attempt < nQ; attempt++ {
			w := (startIdx + attempt) % nQ
			if !m.active[w].Load() {
				continue
			}
			select {
			case m.queues[w] <- pkt:
				if attempt > 0 {
					m.rrIndex = w
					m.rrCount = 1
					m.chunkStartMS = nowMS
				} else {
					m.rrCount++
				}
				sent = true
			default:
			}
			if sent {
				break
			}
		}
		m.rrMu.Unlock()

		if !sent {
			if m.ActiveCount() > 0 {
				select {
				case <-m.doneCh:
					putTunBuf(pkt)
					return
				case <-time.After(5 * time.Millisecond):
				}
				for attempt := 0; attempt < nQ; attempt++ {
					w := (startIdx + attempt) % nQ
					if !m.active[w].Load() {
						continue
					}
					select {
					case m.queues[w] <- pkt:
						sent = true
					default:
					}
					if sent {
						break
					}
				}
			}
			if !sent {
				putTunBuf(pkt)
			}
		}
	}
}

func (m *SharedTunMux) ReadPacketForWorker(workerID int, buf []byte) (int, error) {
	return m.ReadPacketForWorkerCtx(context.Background(), workerID, buf)
}

func (m *SharedTunMux) ReadPacketForWorkerCtx(ctx context.Context, workerID int, buf []byte) (int, error) {
	if workerID < 0 || workerID >= len(m.queues) {
		workerID = 0
	}
	pq := m.prios[workerID]
	sq := m.queues[workerID]

	// Priority drain first (ACKs / ping / DNS)
	select {
	case pkt, ok := <-pq:
		if !ok {
			return 0, io.EOF
		}
		n := copy(buf, pkt)
		putTunBuf(pkt)
		return n, nil
	default:
	}

	select {
	case pkt, ok := <-pq:
		if !ok {
			return 0, io.EOF
		}
		n := copy(buf, pkt)
		putTunBuf(pkt)
		return n, nil
	case pkt, ok := <-sq:
		if !ok {
			return 0, io.EOF
		}
		n := copy(buf, pkt)
		putTunBuf(pkt)
		return n, nil
	case <-ctx.Done():
		return 0, ctx.Err()
	case <-m.doneCh:
		return 0, io.EOF
	}
}

// ReadBatchForWorkerCtx blocks for the first packet and then non-blockingly
// drains additional queued packets up to maxBytes / maxPackets for micro-batching.
func (m *SharedTunMux) ReadBatchForWorkerCtx(ctx context.Context, workerID int, maxBytes int, maxPackets int) ([][]byte, error) {
	if workerID < 0 || workerID >= len(m.queues) {
		workerID = 0
	}
	if maxPackets < 1 {
		maxPackets = 1
	}
	pq := m.prios[workerID]
	sq := m.queues[workerID]

	var first []byte
	select {
	case pkt, ok := <-pq:
		if !ok {
			return nil, io.EOF
		}
		first = pkt
	default:
		select {
		case pkt, ok := <-pq:
			if !ok {
				return nil, io.EOF
			}
			first = pkt
		case pkt, ok := <-sq:
			if !ok {
				return nil, io.EOF
			}
			first = pkt
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-m.doneCh:
			return nil, io.EOF
		}
	}

	batch := make([][]byte, 1, maxPackets)
	batch[0] = first
	totalBytes := len(first)

	for len(batch) < maxPackets && totalBytes < maxBytes {
		var next []byte
		select {
		case pkt, ok := <-pq:
			if ok {
				next = pkt
			}
		default:
			select {
			case pkt, ok := <-sq:
				if ok {
					next = pkt
				}
			default:
			}
		}
		if next == nil {
			break
		}
		// Account for 2-byte length prefix per packet in micro-batch
		if totalBytes+2+len(next) > maxBytes {
			// Put back? Can't un-read cleanly, so send as single? Instead, if channel has room, push back; otherwise include if <= 1400.
			select {
			case sq <- next:
			default:
				batch = append(batch, next)
			}
			break
		}
		batch = append(batch, next)
		totalBytes += 2 + len(next)
	}
	return batch, nil
}

func (m *SharedTunMux) WritePacket(pkt []byte) error {
	cp := getTunBuf(len(pkt))
	copy(cp, pkt)
	select {
	case m.returnCh <- cp:
		return nil
	case <-m.doneCh:
		putTunBuf(cp)
		return io.EOF
	default:
		select {
		case m.returnCh <- cp:
			return nil
		case <-m.doneCh:
			putTunBuf(cp)
			return io.EOF
		case <-time.After(1 * time.Millisecond):
			putTunBuf(cp)
			return nil
		}
	}
}

func (m *SharedTunMux) Close() error {
	m.once.Do(func() {
		close(m.doneCh)
	})
	return m.base.Close()
}

// WorkerTunView presents a worker-specific TunIO view backed by SharedTunMux.
type WorkerTunView struct {
	Mux      *SharedTunMux
	WorkerID int
}

func (w *WorkerTunView) ReadPacket(buf []byte) (int, error) {
	return w.Mux.ReadPacketForWorker(w.WorkerID, buf)
}

func (w *WorkerTunView) WritePacket(pkt []byte) error {
	return w.Mux.WritePacket(pkt)
}

func (w *WorkerTunView) Close() error {
	return nil
}
