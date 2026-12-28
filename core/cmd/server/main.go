package main

import (
	"context"
	"flag"
	"io"
	"log"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"wrtctun/pkg/config"
	"wrtctun/pkg/tunnel"
)

func main() {
	log.SetFlags(log.Ldate | log.Ltime | log.Lmicroseconds)
	panelLogBuf := tunnel.NewPanelLogBuffer(80)
	log.SetOutput(io.MultiWriter(os.Stderr, panelLogBuf))

	roomURL := flag.String("room", "", "WebRTC room URL (e.g. wrtc://example.ktalk.ru/my-room)")
	password := flag.String("password", "", "Tunnel password / PSK")
	srvMode := flag.String("mode", "all", "Server mode: all | turn_direct | turn_postgres | tcp_direct | sfu")
	profile := flag.String("profile", "direct", "Network profile: direct | warp")
	netMTU := flag.Int("mtu", 1400, "Base network MTU")
	tunName := flag.String("tun", "wrtctun-srv", "Server TUN interface name (Linux)")
	tunCIDR := flag.String("self-ip", "172.112.224.2/24", "Server TUN IP/CIDR")
	udpListen := flag.String("udp-listen", ":51821", "Direct UDP listen addr for turn_direct mode")
	jitsiListen := flag.String("jitsi-udp-listen", ":51823", "Direct UDP listen addr for turn_postgres (Jitsi) mode")
	tcpListen := flag.String("tcp-listen", ":51822", "Direct TCP listen addr for tcp_direct mode")
	webListen := flag.String("web-listen", ":8088", "Web dashboard & forwarding panel listen addr")
	panelUser := flag.String("panel-user", "", "Web panel login username")
	panelPass := flag.String("panel-pass", "", "Web panel login password (defaults to -password if empty)")
	panelPath := flag.String("panel-path", "", "Secret URL base path for web panel (e.g. wt_8a4f2c91)")
	webCert := flag.String("web-cert", "", "TLS certificate PEM path for HTTPS web panel")
	webKey := flag.String("web-key", "", "TLS private key PEM path for HTTPS web panel")
	flag.Parse()

	mode := strings.ToLower(strings.TrimSpace(*srvMode))
	if mode == "" {
		mode = "all"
	}
	if *password == "" {
		log.Fatal("[SERVER] -password is required")
	}
	if mode == "sfu" && *roomURL == "" {
		log.Fatal("[SERVER] -room is required for -mode=sfu")
	}

	cfg := config.DirectProfile()
	if strings.EqualFold(*profile, "warp") {
		cfg = config.WarpProfile()
	}

	tunDev, err := tunnel.OpenLinuxTun(*tunName, *tunCIDR, *netMTU)
	if err != nil {
		log.Printf("[SERVER] Warning: TUN not opened (%v), running without kernel TUN", err)
	} else {
		defer tunDev.Close()
		log.Printf("[SERVER] Opened TUN %s (%s, mtu=%d)", *tunName, *tunCIDR, *netMTU)
	}

	var srvs []*tunnel.ServerEngine
	if (mode == "all" && strings.TrimSpace(*roomURL) != "") || mode == "sfu" {
		targets, tErr := config.ParseRoomURLs(*roomURL)
		if tErr != nil {
			log.Fatalf("[SERVER] invalid room url: %v", tErr)
		}
		for _, tgt := range targets {
			eng, err := tunnel.NewServerEngine(tgt.RawURL, *password, *netMTU, cfg, func(pkt []byte) {
				if tunDev != nil {
					_ = tunDev.WritePacket(pkt)
				}
			})
			if err != nil {
				log.Printf("[SERVER] init warning (%s): %v", tgt.RawURL, err)
				continue
			}
			srvs = append(srvs, eng)
		}
		if len(srvs) == 0 {
			if mode == "sfu" {
				log.Fatalf("[SERVER] no SFU rooms initialized from %q", *roomURL)
			}
			log.Printf("[SERVER] Warning: SFU rooms failed (%q), continuing with TURN + Web Panel", *roomURL)
		}
		log.Printf("[SERVER] Initialized %d SFU room(s)", len(srvs))
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var udpSrv *tunnel.DirectUDPServer
	if (mode == "all" || mode == "turn_direct") && *udpListen != "" {
		udpSrv, err = tunnel.NewDirectUDPServer(*udpListen, *password, *netMTU, func(pkt []byte) {
			if tunDev != nil {
				_ = tunDev.WritePacket(pkt)
			}
		})
		if err != nil {
			log.Printf("[SERVER] Warning: direct UDP listen %s failed: %v", *udpListen, err)
		} else {
			udpSrv.SetHostRange(100, 179)
			log.Printf("[SERVER] Direct UDP listener active on %s (mode=%s)", *udpListen, mode)
		}
	}

	var jitsiUdpSrv *tunnel.DirectUDPServer
	if (mode == "all" || mode == "turn_postgres") && *jitsiListen != "" {
		jitsiUdpSrv, err = tunnel.NewDirectUDPServer(*jitsiListen, *password, *netMTU, func(pkt []byte) {
			if tunDev != nil {
				_ = tunDev.WritePacket(pkt)
			}
		})
		if err != nil {
			log.Printf("[SERVER] Warning: Jitsi UDP listen %s failed: %v", *jitsiListen, err)
		} else {
			jitsiUdpSrv.SetHostRange(180, 250)
			log.Printf("[SERVER] Jitsi UDP listener active on %s (mode=%s)", *jitsiListen, mode)
		}
	}

	var tcpSrv *tunnel.DirectTCPServer
	if (mode == "all" || mode == "tcp_direct") && *tcpListen != "" {
		tcpSrv, err = tunnel.NewDirectTCPServer(*tcpListen, *password, *netMTU, func(pkt []byte) {
			if tunDev != nil {
				_ = tunDev.WritePacket(pkt)
			}
		})
		if err != nil {
			log.Printf("[SERVER] Warning: direct TCP listen %s failed: %v", *tcpListen, err)
		} else {
			log.Printf("[SERVER] Direct TCP listener active on %s (mode=%s)", *tcpListen, mode)
		}
	}

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigCh
		cancel()
	}()

	if tunDev != nil {
		go func() {
			buf := make([]byte, 2048)
			srvRR := 0
			for {
				n, err := tunDev.ReadPacket(buf)
				if err != nil {
					return
				}
				pkt := make([]byte, n)
				copy(pkt, buf[:n])
				if udpSrv != nil && udpSrv.SendToClient(pkt) {
					continue
				}
				if jitsiUdpSrv != nil && jitsiUdpSrv.SendToClient(pkt) {
					continue
				}
				if tcpSrv != nil && tcpSrv.SendToClient(pkt) {
					continue
				}
				if len(srvs) > 0 {
					startIdx := srvRR % len(srvs)
					srvRR = (srvRR + 1) % len(srvs)
					for k := 0; k < len(srvs); k++ {
						sent, err := srvs[(startIdx+k)%len(srvs)].TrySendToClient(pkt)
						if sent || err != nil {
							break
						}
					}
				}
			}
		}()
	}

	if *webListen != "" {
		pPass := *panelPass
		if pPass == "" {
			pPass = *password
		}
		var installedRooms []string
		for _, part := range strings.Split(*roomURL, ",") {
			if t := strings.TrimSpace(part); t != "" {
				installedRooms = append(installedRooms, t)
			}
		}
		tunnel.StartWebPanel(ctx, *webListen, *panelUser, pPass, *panelPath, *password, mode, *profile, installedRooms, *tunName, *udpListen, *jitsiListen, udpSrv, jitsiUdpSrv, *webCert, *webKey, panelLogBuf)
	}

	if mode == "turn_direct" {
		if udpSrv == nil {
			log.Fatal("[SERVER] turn_direct mode requires direct UDP listener")
		}
		udpSrv.Run(ctx)
		return
	}
	if mode == "turn_postgres" {
		if jitsiUdpSrv == nil {
			log.Fatal("[SERVER] turn_postgres mode requires Jitsi UDP listener")
		}
		jitsiUdpSrv.Run(ctx)
		return
	}
	if mode == "tcp_direct" {
		if tcpSrv == nil {
			log.Fatal("[SERVER] tcp_direct mode requires direct TCP listener")
		}
		tcpSrv.Run(ctx)
		return
	}
	if udpSrv != nil {
		go udpSrv.Run(ctx)
	}
	if jitsiUdpSrv != nil {
		go jitsiUdpSrv.Run(ctx)
	}
	if tcpSrv != nil {
		go tcpSrv.Run(ctx)
	}
	var srvWg sync.WaitGroup
	for _, s := range srvs {
		srvWg.Add(1)
		go func(eng *tunnel.ServerEngine) {
			defer srvWg.Done()
			for ctx.Err() == nil {
				if err := eng.Run(ctx); err != nil && ctx.Err() == nil {
					log.Printf("[SERVER] room exited with error: %v (retrying in 3s)", err)
					select {
					case <-time.After(3 * time.Second):
					case <-ctx.Done():
						return
					}
					continue
				}
				return
			}
		}(s)
	}
	if len(srvs) > 0 {
		srvWg.Wait()
	} else {
		<-ctx.Done()
	}
}
