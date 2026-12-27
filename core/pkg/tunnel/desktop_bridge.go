//go:build !android

package tunnel

import (
	"bufio"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/netip"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.zx2c4.com/wireguard/tun"
	"golang.zx2c4.com/wireguard/tun/netstack"
)

type wgTunAdapter struct {
	dev     tun.Device
	mu      sync.Mutex
	pending [][]byte
	onClose func()
}

func WrapWGDevice(dev tun.Device) TunIO {
	return &wgTunAdapter{dev: dev}
}

func (a *wgTunAdapter) ReadPacket(buf []byte) (int, error) {
	a.mu.Lock()
	if len(a.pending) > 0 {
		pkt := a.pending[0]
		a.pending = a.pending[1:]
		a.mu.Unlock()
		n := copy(buf, pkt)
		return n, nil
	}
	a.mu.Unlock()

	bs := a.dev.BatchSize()
	if bs < 1 {
		bs = 1
	}
	if bs == 1 {
		sizes := []int{0}
		n, err := a.dev.Read([][]byte{buf}, sizes, 0)
		if err != nil || n == 0 {
			return 0, err
		}
		return sizes[0], nil
	}

	bufs := make([][]byte, bs)
	sizes := make([]int, bs)
	bufs[0] = buf
	for i := 1; i < bs; i++ {
		bufs[i] = make([]byte, len(buf))
	}
	n, err := a.dev.Read(bufs, sizes, 0)
	if err != nil || n == 0 {
		return 0, err
	}
	if n > 1 {
		a.mu.Lock()
		for i := 1; i < n; i++ {
			cp := make([]byte, sizes[i])
			copy(cp, bufs[i][:sizes[i]])
			a.pending = append(a.pending, cp)
		}
		a.mu.Unlock()
	}
	return sizes[0], nil
}

func (a *wgTunAdapter) WritePacket(pkt []byte) error {
	_, err := a.dev.Write([][]byte{pkt}, 0)
	return err
}

func (a *wgTunAdapter) Close() error {
	if a.onClose != nil {
		a.onClose()
	}
	return a.dev.Close()
}

// StartDesktopProxy creates an in-memory user-space TCP/IP stack (netstack) backed by TunIO
// and exposes local SOCKS5 and HTTP CONNECT proxies without requiring administrator privileges.
func StartDesktopProxy(ctx context.Context, ipStr, dnsStr string, mtu int, socksAddr, httpAddr string) (TunIO, error) {
	cleanIP := strings.Split(strings.TrimSpace(ipStr), "/")[0]
	localAddr, err := netip.ParseAddr(cleanIP)
	if err != nil {
		localAddr = netip.MustParseAddr("172.112.224.10")
	}
	var dnsAddrs []netip.Addr
	for _, d := range strings.Split(dnsStr, ",") {
		d = strings.TrimSpace(d)
		if a, e := netip.ParseAddr(d); e == nil {
			dnsAddrs = append(dnsAddrs, a)
		}
	}
	if len(dnsAddrs) == 0 {
		dnsAddrs = []netip.Addr{netip.MustParseAddr("77.88.8.8"), netip.MustParseAddr("1.1.1.1")}
	}
	if mtu <= 0 {
		mtu = 1260
	}

	dev, tnet, err := netstack.CreateNetTUN([]netip.Addr{localAddr}, dnsAddrs, mtu)
	if err != nil {
		return nil, fmt.Errorf("create netstack tun: %w", err)
	}

	if socksAddr != "" {
		ln, err := net.Listen("tcp", socksAddr)
		if err != nil {
			_ = dev.Close()
			return nil, fmt.Errorf("socks5 listen %s: %w", socksAddr, err)
		}
		go func() {
			<-ctx.Done()
			_ = ln.Close()
		}()
		go serveSocks5(ctx, ln, tnet)
	}

	if httpAddr != "" {
		hLn, err := net.Listen("tcp", httpAddr)
		if err != nil {
			_ = dev.Close()
			return nil, fmt.Errorf("http proxy listen %s: %w", httpAddr, err)
		}
		srv := &http.Server{
			Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				handleHTTPProxy(ctx, w, r, tnet)
			}),
		}
		go func() {
			<-ctx.Done()
			_ = srv.Close()
		}()
		go func() { _ = srv.Serve(hLn) }()
	}

	log.Printf("[PROXY] Локальный прокси запущен: SOCKS5=%s | HTTP=%s", socksAddr, httpAddr)
	return WrapWGDevice(dev), nil
}

func serveSocks5(ctx context.Context, ln net.Listener, tnet *netstack.Net) {
	for {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		go handleSocks5Conn(ctx, c, tnet)
	}
}

func handleSocks5Conn(ctx context.Context, c net.Conn, tnet *netstack.Net) {
	defer c.Close()
	hdr := make([]byte, 2)
	if _, err := io.ReadFull(c, hdr); err != nil || hdr[0] != 0x05 {
		return
	}
	nMethods := int(hdr[1])
	methods := make([]byte, nMethods)
	if _, err := io.ReadFull(c, methods); err != nil {
		return
	}
	_, _ = c.Write([]byte{0x05, 0x00}) // No auth

	req := make([]byte, 4)
	if _, err := io.ReadFull(c, req); err != nil || req[0] != 0x05 || req[1] != 0x01 {
		_, _ = c.Write([]byte{0x05, 0x07, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
		return
	}
	var host string
	switch req[3] {
	case 0x01: // IPv4
		ip := make([]byte, 4)
		if _, err := io.ReadFull(c, ip); err != nil {
			return
		}
		host = net.IP(ip).String()
	case 0x03: // Domain
		lb := make([]byte, 1)
		if _, err := io.ReadFull(c, lb); err != nil {
			return
		}
		dom := make([]byte, int(lb[0]))
		if _, err := io.ReadFull(c, dom); err != nil {
			return
		}
		host = string(dom)
	case 0x04: // IPv6
		ip := make([]byte, 16)
		if _, err := io.ReadFull(c, ip); err != nil {
			return
		}
		host = net.IP(ip).String()
	default:
		return
	}
	pb := make([]byte, 2)
	if _, err := io.ReadFull(c, pb); err != nil {
		return
	}
	port := binary.BigEndian.Uint16(pb)
	target := net.JoinHostPort(host, strconv.Itoa(int(port)))

	remote, err := tnet.DialContext(ctx, "tcp", target)
	if err != nil {
		_, _ = c.Write([]byte{0x05, 0x05, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
		return
	}
	defer remote.Close()
	_, _ = c.Write([]byte{0x05, 0x00, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
	pipeConns(c, remote)
}

func handleHTTPProxy(ctx context.Context, w http.ResponseWriter, r *http.Request, tnet *netstack.Net) {
	if r.Method == http.MethodConnect {
		remote, err := tnet.DialContext(ctx, "tcp", r.Host)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		hj, ok := w.(http.Hijacker)
		if !ok {
			_ = remote.Close()
			http.Error(w, "hijack unsupported", http.StatusInternalServerError)
			return
		}
		clientConn, _, err := hj.Hijack()
		if err != nil {
			_ = remote.Close()
			return
		}
		_, _ = clientConn.Write([]byte("HTTP/1.1 200 Connection Established\r\n\r\n"))
		go func() {
			defer clientConn.Close()
			defer remote.Close()
			pipeConns(clientConn, remote)
		}()
		return
	}

	target := r.URL.Host
	if target == "" {
		target = r.Host
	}
	if !strings.Contains(target, ":") {
		target += ":80"
	}
	remote, err := tnet.DialContext(ctx, "tcp", target)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	defer remote.Close()
	r.RequestURI = ""
	if err := r.Write(remote); err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	resp, err := http.ReadResponse(bufio.NewReader(remote), r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	for k, vv := range resp.Header {
		for _, v := range vv {
			w.Header().Add(k, v)
		}
	}
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}

func pipeConns(a, b net.Conn) {
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, _ = io.Copy(a, b)
		if tc, ok := a.(*net.TCPConn); ok {
			_ = tc.CloseWrite()
		}
	}()
	go func() {
		defer wg.Done()
		_, _ = io.Copy(b, a)
		if tc, ok := b.(*net.TCPConn); ok {
			_ = tc.CloseWrite()
		}
	}()
	wg.Wait()
}

// OpenDesktopTun opens a native OS TUN interface (Wintun on Windows, /dev/net/tun on Linux).
func OpenDesktopTun(ipStr, dnsStr string, mtu int, serverHost string) (TunIO, error) {
	if mtu <= 0 {
		mtu = 1260
	}
	dev, err := tun.CreateTUN("WrtcTun", mtu)
	if err != nil {
		return nil, fmt.Errorf("create OS TUN failed (нужны права администратора / wintun.dll): %w", err)
	}
	cleanIP := strings.Split(strings.TrimSpace(ipStr), "/")[0]
	if cleanIP == "" {
		cleanIP = "172.112.224.10"
	}
	firstDNS := "77.88.8.8"
	for _, d := range strings.Split(dnsStr, ",") {
		d = strings.TrimSpace(d)
		if d != "" {
			firstDNS = d
			break
		}
	}
	var onCloseFn func()
	if runtime.GOOS == "windows" {
		ifName, _ := dev.Name()
		if ifName == "" {
			ifName = "WrtcTun"
		}
		_ = exec.Command("netsh", "interface", "ip", "set", "address", "name="+ifName, "static", cleanIP, "255.255.255.0", "gateway=172.112.224.2", "gwmetric=5").Run()
		_ = exec.Command("netsh", "interface", "ip", "set", "dns", "name="+ifName, "static", firstDNS).Run()
		_ = exec.Command("netsh", "interface", "ip", "set", "interface", ifName, "mtu="+strconv.Itoa(mtu)).Run()

		ifIdx := 0
		for retry := 0; retry < 10; retry++ {
			if iface, iErr := net.InterfaceByName(ifName); iErr == nil && iface.Index > 0 {
				ifIdx = iface.Index
				break
			}
			time.Sleep(100 * time.Millisecond)
		}

		var bypassHosts []string
		if gwOut, err := exec.Command("powershell", "-NoProfile", "-Command", "(Get-NetRoute -DestinationPrefix '0.0.0.0/0' | Where-Object {$_.NextHop -ne '0.0.0.0' -and $_.NextHop -ne '172.112.224.2'} | Sort-Object RouteMetric | Select-Object -First 1).NextHop").Output(); err == nil {
			gw := strings.TrimSpace(string(gwOut))
			if gw != "" {
				addBypass := func(targetIP, mask string) {
					_ = exec.Command("route", "add", targetIP, "mask", mask, gw, "metric", "1").Run()
					bypassHosts = append(bypassHosts, targetIP)
				}
				for _, cidr := range []struct{ net, mask string }{
					{"185.228.50.0", "255.255.255.0"},
					{"185.228.51.0", "255.255.255.0"},
					{"213.79.64.138", "255.255.255.255"},
				} {
					addBypass(cidr.net, cidr.mask)
				}
				lookupList := []string{"api.dion.vc", "sockets-pool.dion.vc", "dion.vc", "jitsi.postgrespro.ru"}
				if serverHost != "" {
					if hostOnly, _, err := net.SplitHostPort(serverHost); err == nil {
						serverHost = hostOnly
					}
					lookupList = append(lookupList, serverHost)
				}
				seen := map[string]bool{}
				for _, h := range lookupList {
					if ips, err := net.LookupIP(h); err == nil {
						for _, ip := range ips {
							if v4 := ip.To4(); v4 != nil {
								sIP := v4.String()
								if !seen[sIP] {
									seen[sIP] = true
									addBypass(sIP, "255.255.255.255")
								}
							}
						}
					}
				}
			}
		}

		_ = exec.Command("route", "delete", "0.0.0.0", "mask", "128.0.0.0").Run()
		_ = exec.Command("route", "delete", "128.0.0.0", "mask", "128.0.0.0").Run()
		addSplitRoute := func(prefix string) {
			args := []string{"add", prefix, "mask", "128.0.0.0", "172.112.224.2", "metric", "5"}
			if ifIdx > 0 {
				args = append(args, "IF", strconv.Itoa(ifIdx))
			}
			for attempt := 0; attempt < 5; attempt++ {
				out, rErr := exec.Command("route", args...).CombinedOutput()
				if rErr == nil {
					return
				}
				if attempt == 4 {
					log.Printf("[TUN] route add %s/1 warn: %v (%s)", prefix, rErr, strings.TrimSpace(string(out)))
				}
				time.Sleep(200 * time.Millisecond)
			}
		}
		addSplitRoute("0.0.0.0")
		addSplitRoute("128.0.0.0")
		log.Printf("[TUN] Windows interface %s (ifIdx=%d, ip=%s) routes configured", ifName, ifIdx, cleanIP)

		onCloseFn = func() {
			_ = exec.Command("route", "delete", "0.0.0.0", "mask", "128.0.0.0").Run()
			_ = exec.Command("route", "delete", "128.0.0.0", "mask", "128.0.0.0").Run()
			for _, ip := range bypassHosts {
				_ = exec.Command("route", "delete", ip).Run()
			}
		}
	} else if runtime.GOOS == "linux" {
		ifName, _ := dev.Name()
		if ifName == "" {
			ifName = "WrtcTun"
		}
		_ = exec.Command("ip", "addr", "replace", cleanIP+"/24", "dev", ifName).Run()
		_ = exec.Command("ip", "link", "set", "dev", ifName, "mtu", strconv.Itoa(mtu), "up").Run()
		_ = exec.Command("ip", "route", "replace", "0.0.0.0/1", "dev", ifName).Run()
		_ = exec.Command("ip", "route", "replace", "128.0.0.0/1", "dev", ifName).Run()
	}
	adapter := &wgTunAdapter{dev: dev, onClose: onCloseFn}
	return adapter, nil
}