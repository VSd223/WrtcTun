//go:build linux && !android

package tunnel

import (
	"fmt"
	"os"
	"os/exec"
	"unsafe"

	"golang.org/x/sys/unix"
)

const (
	iffTun   = 0x0001
	iffNoPi  = 0x1000
	tunSetIFF = 0x400454ca
)

// OpenLinuxTun creates and configures a Linux TUN device for the server.
func OpenLinuxTun(ifName, cidr string, mtu int) (*FileTunIO, error) {
	f, err := os.OpenFile("/dev/net/tun", os.O_RDWR, 0)
	if err != nil {
		return nil, fmt.Errorf("open /dev/net/tun: %w", err)
	}
	var ifr [40]byte
	copy(ifr[:16], ifName)
	*(*uint16)(unsafe.Pointer(&ifr[16])) = iffTun | iffNoPi

	_, _, errno := unix.Syscall(unix.SYS_IOCTL, f.Fd(), uintptr(tunSetIFF), uintptr(unsafe.Pointer(&ifr[0])))
	if errno != 0 {
		f.Close()
		return nil, fmt.Errorf("ioctl TUNSETIFF: %v", errno)
	}

	_ = exec.Command("ip", "addr", "add", cidr, "dev", ifName).Run()
	_ = exec.Command("ip", "link", "set", "dev", ifName, "mtu", fmt.Sprintf("%d", mtu), "up").Run()
	return NewFileTunIO(f), nil
}
