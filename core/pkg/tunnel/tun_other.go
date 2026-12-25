//go:build !linux && !android

package tunnel

import (
	"fmt"
	"os"
)

func RecvTunFD(sockPath string) (*os.File, error) {
	return nil, fmt.Errorf("tun-fd-sock is only supported on Linux/Android (got %s)", sockPath)
}
