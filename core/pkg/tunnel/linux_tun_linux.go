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
	fd, err := unix.Open("/dev/net/tun", unix.O_RDWR|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("open /dev/net/tun: %w", err)
	}
	var ifr [40]byte
	copy(ifr[:16], ifName)
	*(*uint16)(unsafe.Pointer(&ifr[16])) = iffTun | iffNoPi

	_, _, errno := unix.Syscall(unix.SYS_IOCTL, uintptr(fd), uintptr(tunSetIFF), uintptr(unsafe.Pointer(&ifr[0])))
	if errno != 0 {
		_ = unix.Close(fd)
		return nil, fmt.Errorf("ioctl TUNSETIFF: %v", errno)
	}
	if err := unix.SetNonblock(fd, true); err != nil {
		_ = unix.Close(fd)
		return nil, fmt.Errorf("setnonblock /dev/net/tun: %w", err)
	}
	f := os.NewFile(uintptr(fd), "/dev/net/tun")

	_ = exec.Command("ip", "addr", "add", cidr, "dev", ifName).Run()
	_ = exec.Command("ip", "link", "set", "dev", ifName, "mtu", fmt.Sprintf("%d", mtu), "up").Run()
	return NewFileTunIO(f), nil
}
