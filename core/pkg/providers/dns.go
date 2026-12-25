package providers

import (
	"context"
	"crypto/tls"
	"net"
	"sync/atomic"
	"time"
)

var yandexDotServers = []string{
	"77.88.8.8:853",
	"77.88.8.1:853",
}

var yandexUDPServers = []string{
	"77.88.8.8:53",
	"77.88.8.1:53",
}

var dnsIdx atomic.Uint32

// SetupDefaultResolver overrides net.DefaultResolver for Android/non-resolv.conf environments
// using Yandex Encrypted DNS (DoT 853 -> common.dot.dns.yandex.net) with Yandex UDP:53 fallback.
func SetupDefaultResolver() {
	net.DefaultResolver = &net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
			i := dnsIdx.Add(1)
			dotSrv := yandexDotServers[int(i)%len(yandexDotServers)]
			dialer := &net.Dialer{Timeout: 2 * time.Second}
			rawConn, err := dialer.DialContext(ctx, "tcp4", dotSrv)
			if err == nil {
				tlsConn := tls.Client(rawConn, &tls.Config{
					ServerName: "common.dot.dns.yandex.net",
				})
				_ = tlsConn.SetDeadline(time.Now().Add(2 * time.Second))
				if hErr := tlsConn.HandshakeContext(ctx); hErr == nil {
					_ = tlsConn.SetDeadline(time.Time{})
					return tlsConn, nil
				}
				_ = rawConn.Close()
			}
			udpSrv := yandexUDPServers[int(i)%len(yandexUDPServers)]
			return dialer.DialContext(ctx, "udp4", udpSrv)
		},
	}
}
