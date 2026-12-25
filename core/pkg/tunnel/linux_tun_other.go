//go:build !linux || android

package tunnel

import "fmt"

func OpenLinuxTun(ifName, cidr string, mtu int) (*FileTunIO, error) {
	return nil, fmt.Errorf("linux TUN is only supported on Linux servers (got %s)", ifName)
}
