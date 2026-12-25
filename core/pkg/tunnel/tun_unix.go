//go:build linux || android

package tunnel

import (
	"fmt"
	"net"
	"os"

	"golang.org/x/sys/unix"
)

// RecvTunFD listens on an abstract unix socket (`@name`) and receives the Android VpnService
// TUN file descriptor via SCM_RIGHTS (matching RTpTUN1's TunFdBridge.kt).
func RecvTunFD(sockPath string) (*os.File, error) {
	addr, err := net.ResolveUnixAddr("unix", sockPath)
	if err != nil {
		return nil, fmt.Errorf("tun-fd-sock resolve: %w", err)
	}
	ln, err := net.ListenUnix("unix", addr)
	if err != nil {
		return nil, fmt.Errorf("tun-fd-sock listen: %w", err)
	}
	defer ln.Close()

	uc, err := ln.AcceptUnix()
	if err != nil {
		return nil, fmt.Errorf("tun-fd-sock accept: %w", err)
	}
	defer uc.Close()

	buf := make([]byte, 4)
	oob := make([]byte, unix.CmsgSpace(4))
	_, oobn, _, _, err := uc.ReadMsgUnix(buf, oob)
	if err != nil {
		return nil, fmt.Errorf("tun-fd-sock read: %w", err)
	}
	scms, err := unix.ParseSocketControlMessage(oob[:oobn])
	if err != nil || len(scms) == 0 {
		return nil, fmt.Errorf("tun-fd-sock parse cmsg: %v", err)
	}
	fds, err := unix.ParseUnixRights(&scms[0])
	if err != nil || len(fds) == 0 {
		return nil, fmt.Errorf("tun-fd-sock parse rights: %v", err)
	}
	return os.NewFile(uintptr(fds[0]), "tun"), nil
}
