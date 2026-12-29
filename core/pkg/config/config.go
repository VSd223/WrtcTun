package config

import (
	"net/url"
	"strings"
	"time"
)

// WrtcMode defines the primary data-plane transport mode.
type WrtcMode string

const (
	ModeMediaVideo WrtcMode = "media_video"
	ModeTurboVideo WrtcMode = "turbo_video"
	ModeTurnVideo  WrtcMode = "turn_video"
	ModeTurnP2P    WrtcMode = "turn_p2p"
	ModeTurnCross  WrtcMode = "turn_cross"
	ModeTurnTLS    WrtcMode = "turn_tls"
	ModeWs         WrtcMode = "ws"
	ModeWsTurbo    WrtcMode = "ws_turbo"
	ModeSplitVideo WrtcMode = "split_video"
	ModeSplitWs    WrtcMode = "split_ws"
	ModeAuto       WrtcMode = "auto"
)

// BweMode defines RTCP/TWCC bandwidth estimation behavior.
type BweMode string

const (
	BweTwcc     BweMode = "twcc"
	BweRtcpOnly BweMode = "rtcp_only"
	BweOff      BweMode = "off"
)

// WrtcConfig mirrors the [wrtc] configuration section from wrtc.ru.md.
type WrtcConfig struct {
	// Signaling HTTP & WebSocket timeouts
	HTTPConnectTimeout     time.Duration
	HTTPRequestTimeout     time.Duration
	XmppHandshakeTimeout   time.Duration
	WsWriteTimeout         time.Duration
	ColibriWsConnectTimout time.Duration
	ColibriWsReadTimeout   time.Duration
	ColibriWsProbeTimeout  time.Duration

	// L4 ECMP / LAG stabilization
	TCPPortHopAttempts int
	TCPPortHopTimeout  time.Duration
	UdpIceSocketCount  int

	// UDP buffers & ICE / STUN / TURN
	UdpSocketBufferSize   int
	IceDisconnectedTimout time.Duration
	IceFailedTimeout      time.Duration
	IceKeepaliveInterval  time.Duration
	JvbUseTurn            bool
	TurnsProxyPriority    bool
	InsecureTLS           bool
	TurnProto             string // auto | mixed | both | tcp | udp
	TurnBalance           bool
	TurnFlowPin           bool
	DevicePass            string   // distribute workers evenly across all TURN hosts

	// MTU, VP8 micro-batching & EDT micro-pacer
	VideoMtuOverhead         int
	MinTunMtu                int
	MaxVideoBatchBytes       int
	VideoBatchMaxPackets     int
	UplinkBurstMaxPackets    int
	WsBatcherMaxBytes        int
	WsBatcherMaxDelay        time.Duration
	VideoKeepaliveInterval   time.Duration
	MediaKeepaliveIntervalMs int
	BweMode                  BweMode
	VideoAssumedBandwidthBps uint64
	DownlinkPacingNsPerByte  uint64
	UplinkPacingNsPerByte    uint64
	PacingHorizonNs          uint64

	// Watchdog & room lifecycle
	WatchdogDisconnectedTimeout time.Duration
	WatchdogChannelGrace        time.Duration
	TunnelPingInterval          time.Duration
	TunnelPingTimeout           time.Duration
	ServerIdleRoomRotation      time.Duration
}

// DirectProfile returns default [wrtc] settings for direct connections.
func DirectProfile() WrtcConfig {
	return WrtcConfig{
		HTTPConnectTimeout:          10 * time.Second,
		HTTPRequestTimeout:          15 * time.Second,
		XmppHandshakeTimeout:        15 * time.Second,
		WsWriteTimeout:              5 * time.Second,
		ColibriWsConnectTimout:      10 * time.Second,
		ColibriWsReadTimeout:        25 * time.Second,
		ColibriWsProbeTimeout:       6 * time.Second,
		TCPPortHopAttempts:          8,
		TCPPortHopTimeout:           1000 * time.Millisecond,
		UdpIceSocketCount:           6,
		UdpSocketBufferSize:         16 * 1024 * 1024,
		IceDisconnectedTimout:       10 * time.Second,
		IceFailedTimeout:            25 * time.Second,
		IceKeepaliveInterval:        2000 * time.Millisecond,
		JvbUseTurn:                  false,
		TurnsProxyPriority:          false,
		TurnBalance:                 true,
		VideoMtuOverhead:            110,
		MinTunMtu:                   900,
		MaxVideoBatchBytes:          1230,
		VideoBatchMaxPackets:        16,
		UplinkBurstMaxPackets:       64,
		WsBatcherMaxBytes:           32768,
		WsBatcherMaxDelay:           1 * time.Millisecond,
		VideoKeepaliveInterval:      1000 * time.Millisecond,
		MediaKeepaliveIntervalMs:    20,
		BweMode:                     BweTwcc,
		VideoAssumedBandwidthBps:    300_000_000,
		DownlinkPacingNsPerByte:     35,
		UplinkPacingNsPerByte:       45,
		PacingHorizonNs:             4_000_000,
		WatchdogDisconnectedTimeout: 8 * time.Second,
		WatchdogChannelGrace:        12 * time.Second,
		TunnelPingInterval:          15 * time.Second,
		TunnelPingTimeout:           45 * time.Second,
		ServerIdleRoomRotation:      1800 * time.Second,
	}
}

// WarpProfile returns [wrtc] settings tuned for Cloudflare WARP (MTU 1280).
func WarpProfile() WrtcConfig {
	c := DirectProfile()
	c.HTTPConnectTimeout = 15 * time.Second
	c.HTTPRequestTimeout = 20 * time.Second
	c.XmppHandshakeTimeout = 20 * time.Second
	c.WsWriteTimeout = 15 * time.Second
	c.ColibriWsConnectTimout = 15 * time.Second
	c.IceDisconnectedTimout = 15 * time.Second
	c.IceFailedTimeout = 35 * time.Second
	c.IceKeepaliveInterval = 1500 * time.Millisecond
	c.MaxVideoBatchBytes = 960
	c.VideoBatchMaxPackets = 12
	c.UplinkBurstMaxPackets = 32
	c.WsBatcherMaxBytes = 4096
	c.VideoKeepaliveInterval = 500 * time.Millisecond
	c.WatchdogDisconnectedTimeout = 12 * time.Second
	c.WatchdogChannelGrace = 15 * time.Second
	c.TunnelPingInterval = 10 * time.Second
	c.TunnelPingTimeout = 60 * time.Second
	return c
}

// ComputeWrtcTunMTU calculates the isolated WRTC tunnel MTU:
// min(max(max_video_batch_bytes + 30, min_tun_mtu), network_mtu).
func (c WrtcConfig) ComputeWrtcTunMTU(networkMTU int) int {
	if networkMTU <= 0 {
		networkMTU = 1400
	}
	v := c.MaxVideoBatchBytes + 30
	if v < c.MinTunMtu {
		v = c.MinTunMtu
	}
	if v > networkMTU {
		v = networkMTU
	}
	return v
}

// RoomTarget represents a parsed wrtc://domain/room URL or https://domain/room.
type RoomTarget struct {
	Domain   string
	RoomName string
	RawURL   string
}

// ParseRoomURL parses the first room from wrtc://example.ktalk.ru/my-room or a comma-separated list.
func ParseRoomURL(raw string) (RoomTarget, error) {
	targets, err := ParseRoomURLs(raw)
	if err != nil {
		return RoomTarget{}, err
	}
	return targets[0], nil
}

// ParseRoomURLs parses one or more comma/newline/space-separated room URLs or domains.
func ParseRoomURLs(raw string) ([]RoomTarget, error) {
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ';' || r == '\n' || r == '\r' || r == ' ' || r == '\t'
	})
	var out []RoomTarget
	seen := make(map[string]bool)
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if !strings.Contains(p, "://") {
			p = "wrtc://" + p
		}
		u, err := url.Parse(p)
		if err != nil {
			continue
		}
		host := strings.ToLower(u.Hostname())
		if host == "" {
			continue
		}
		if strings.EqualFold(u.Scheme, "dion") {
			slug := strings.Trim(host, "/")
			if slug == "" {
				continue
			}
			key := "dion.vc/" + slug
			if seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, RoomTarget{
				Domain:   "dion.vc",
				RoomName: slug,
				RawURL:   "https://dion.vc/event/" + slug,
			})
			continue
		}
		room := strings.Trim(u.Path, "/")
		if host == "dion.vc" || strings.HasSuffix(host, ".dion.vc") {
			room = strings.TrimPrefix(room, "event/")
			if idx := strings.IndexByte(room, '/'); idx >= 0 {
				room = room[:idx]
			}
			if room == "" {
				continue
			}
			key := host + "/" + room
			if seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, RoomTarget{
				Domain:   host,
				RoomName: room,
				RawURL:   "https://" + host + "/event/" + room,
			})
			continue
		}
		if idx := strings.IndexByte(room, '/'); idx >= 0 {
			room = room[:idx]
		}
		if room == "" {
			room = "wrtctun-room"
		}
		key := host + "/" + room
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, RoomTarget{
			Domain:   host,
			RoomName: room,
			RawURL:   "wrtc://" + host + "/" + room,
		})
	}
	if len(out) == 0 {
		return nil, url.InvalidHostError("empty room URL")
	}
	return out, nil
}
