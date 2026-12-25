//go:build android

package tunnel

import (
	"context"
	"fmt"
)

func StartDesktopProxy(ctx context.Context, ipStr, dnsStr string, mtu int, socksAddr, httpAddr string) (TunIO, error) {
	return nil, fmt.Errorf("desktop proxy mode is not supported on Android")
}

func OpenDesktopTun(ipStr, dnsStr string, mtu int, serverHost string) (TunIO, error) {
	return nil, fmt.Errorf("desktop tun mode is not supported on Android")
}
