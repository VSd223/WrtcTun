package wrtc

import (
	"sync"
	"time"
)

// AdaptiveVideoPacer implements the EDT Micro-Pacer from wrtc.video.ru.md §3.3.
// It prevents SO_RCVBUF (416 KiB) and wgcf-profile queue overflow during bursts
// while coalescing small intervals within a 1.5ms horizon.
type AdaptiveVideoPacer struct {
	mu           sync.Mutex
	minNsPerByte uint64
	maxNsPerByte uint64
	curNsPerByte uint64
	horizonNs    uint64
	nextSend     time.Time
}

// NewAdaptiveVideoPacer creates an EDT pacer. When configuredNsPerByte == 0, pacing is disabled (turbo unthrottled).
func NewAdaptiveVideoPacer(configuredNsPerByte, horizonNs uint64) *AdaptiveVideoPacer {
	if configuredNsPerByte == 0 {
		return &AdaptiveVideoPacer{}
	}
	minNs := configuredNsPerByte
	if minNs < 32 {
		minNs = 32
	}
	if horizonNs == 0 {
		horizonNs = 4_000_000 // 4 ms coalescing horizon for fast TCP slow-start
	}
	return &AdaptiveVideoPacer{
		minNsPerByte: minNs,
		maxNsPerByte: 120, // ~66 Mbps floor
		curNsPerByte: minNs,
		horizonNs:    horizonNs,
		nextSend:     time.Now(),
	}
}

// Pace blocks if the scheduled departure time exceeds the coalescing horizon.
func (p *AdaptiveVideoPacer) Pace(pktBytes int) {
	if p.minNsPerByte == 0 || pktBytes <= 0 {
		return
	}
	p.mu.Lock()
	now := time.Now()
	if p.nextSend.Before(now) {
		p.nextSend = now
	}
	delta := time.Duration(uint64(pktBytes) * p.curNsPerByte)
	target := p.nextSend.Add(delta)
	p.nextSend = target
	wait := target.Sub(now)
	horizon := time.Duration(p.horizonNs)
	p.mu.Unlock()

	if wait > horizon {
		time.Sleep(wait - horizon)
	}
}

// OnLoss applies smooth AIMD backoff up to 160 ns/byte (~50 Mbps floor).
func (p *AdaptiveVideoPacer) OnLoss() {
	p.mu.Lock()
	defer p.mu.Unlock()
	next := p.curNsPerByte + 12
	if next > p.maxNsPerByte {
		next = p.maxNsPerByte
	}
	p.curNsPerByte = next
}

// OnAck gently recovers pacing rate down toward minNsPerByte.
func (p *AdaptiveVideoPacer) OnAck() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.curNsPerByte >= p.minNsPerByte+2 {
		p.curNsPerByte -= 2
	} else if p.curNsPerByte > p.minNsPerByte {
		p.curNsPerByte = p.minNsPerByte
	}
}
