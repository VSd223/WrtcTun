package wrtc

import (
	"context"
	"net"

	"github.com/pion/transport/v5"
	"github.com/wlynxg/anet"
)

// androidSafeNet implements transport.Net without calling net.Interfaces() (netlinkrib),
// which fails with "permission denied" on Android 11+ due to SELinux restrictions.
type androidSafeNet struct{}

// NewAndroidSafeNet creates a transport.Net without calling net.Interfaces() (netlinkrib),
// which fails with "permission denied" on Android 11+ due to SELinux restrictions.
func NewAndroidSafeNet() transport.Net {
	return &androidSafeNet{}
}

func setSocketBuffers(c interface {
	SetReadBuffer(int) error
	SetWriteBuffer(int) error
}) {
	for _, sz := range []int{8 * 1024 * 1024, 2 * 1024 * 1024, 1024 * 1024} {
		if c.SetReadBuffer(sz) == nil {
			_ = c.SetWriteBuffer(sz)
			return
		}
	}
}

func (n *androidSafeNet) ListenPacket(network, address string) (net.PacketConn, error) {
	pc, err := net.ListenPacket(network, address)
	if err == nil {
		if uc, ok := pc.(*net.UDPConn); ok {
			setSocketBuffers(uc)
		}
	}
	return pc, err
}

func (n *androidSafeNet) ListenUDP(network string, locAddr *net.UDPAddr) (transport.UDPConn, error) {
	uc, err := net.ListenUDP(network, locAddr)
	if err == nil {
		setSocketBuffers(uc)
	}
	return uc, err
}

func (n *androidSafeNet) ListenTCP(network string, laddr *net.TCPAddr) (transport.TCPListener, error) {
	ln, err := net.ListenTCP(network, laddr)
	if err != nil {
		return nil, err
	}
	return &tcpListenerAdapter{TCPListener: ln}, nil
}

type tcpListenerAdapter struct{ *net.TCPListener }

func (t *tcpListenerAdapter) AcceptTCP() (transport.TCPConn, error) { return t.TCPListener.AcceptTCP() }

func (n *androidSafeNet) Dial(network, address string) (net.Conn, error) {
	return net.Dial(network, address)
}

func (n *androidSafeNet) DialUDP(network string, laddr, raddr *net.UDPAddr) (transport.UDPConn, error) {
	return net.DialUDP(network, laddr, raddr)
}

func (n *androidSafeNet) DialTCP(network string, laddr, raddr *net.TCPAddr) (transport.TCPConn, error) {
	return net.DialTCP(network, laddr, raddr)
}

func (n *androidSafeNet) ResolveIPAddr(network, address string) (*net.IPAddr, error) {
	return net.ResolveIPAddr(network, address)
}

func (n *androidSafeNet) ResolveUDPAddr(network, address string) (*net.UDPAddr, error) {
	return net.ResolveUDPAddr(network, address)
}

func (n *androidSafeNet) ResolveTCPAddr(network, address string) (*net.TCPAddr, error) {
	return net.ResolveTCPAddr(network, address)
}

func (n *androidSafeNet) Interfaces() ([]*transport.Interface, error) {
	ifaces, err := anet.Interfaces()
	if err == nil && len(ifaces) > 0 {
		var out []*transport.Interface
		for _, ifc := range ifaces {
			ti := transport.NewInterface(ifc)
			if addrs, aerr := anet.InterfaceAddrsByInterface(&ifc); aerr == nil {
				for _, a := range addrs {
					ti.AddAddress(a)
				}
			}
			out = append(out, ti)
		}
		if len(out) > 0 {
			return out, nil
		}
	}

	// Fallback: detect physical outbound IPv4 address via UDP socket
	var localIP net.IP
	if c, derr := net.Dial("udp4", "89.169.16.6:10002"); derr == nil {
		if ua, ok := c.LocalAddr().(*net.UDPAddr); ok {
			localIP = ua.IP
		}
		_ = c.Close()
	}
	if localIP == nil {
		localIP = net.IPv4(127, 0, 0, 1)
	}
	ti := transport.NewInterface(net.Interface{
		Index: 1,
		MTU:   1500,
		Name:  "wlan0",
		Flags: net.FlagUp | net.FlagRunning,
	})
	ti.AddAddress(&net.IPNet{IP: localIP, Mask: net.CIDRMask(24, 32)})
	return []*transport.Interface{ti}, nil
}

func (n *androidSafeNet) InterfaceByIndex(index int) (*transport.Interface, error) {
	ifaces, err := n.Interfaces()
	if err != nil {
		return nil, err
	}
	for _, ifc := range ifaces {
		if ifc.Index == index {
			return ifc, nil
		}
	}
	return ifaces[0], nil
}

func (n *androidSafeNet) InterfaceByName(name string) (*transport.Interface, error) {
	ifaces, err := n.Interfaces()
	if err != nil {
		return nil, err
	}
	for _, ifc := range ifaces {
		if ifc.Name == name {
			return ifc, nil
		}
	}
	return ifaces[0], nil
}

func (n *androidSafeNet) CreateDialer(dialer *net.Dialer) transport.Dialer {
	return &stdDialerAdapter{d: dialer}
}

func (n *androidSafeNet) CreateListenConfig(lc *net.ListenConfig) transport.ListenConfig {
	return &stdListenConfigAdapter{lc: lc}
}

type stdDialerAdapter struct{ d *net.Dialer }

func (a *stdDialerAdapter) Dial(network, address string) (net.Conn, error) {
	return a.d.Dial(network, address)
}
func (a *stdDialerAdapter) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	return a.d.DialContext(ctx, network, address)
}

type stdListenConfigAdapter struct{ lc *net.ListenConfig }

func (a *stdListenConfigAdapter) Listen(ctx context.Context, network, address string) (net.Listener, error) {
	return a.lc.Listen(ctx, network, address)
}
func (a *stdListenConfigAdapter) ListenPacket(ctx context.Context, network, address string) (net.PacketConn, error) {
	return a.lc.ListenPacket(ctx, network, address)
}
