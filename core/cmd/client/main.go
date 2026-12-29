package main

import (
	"bufio"
	"context"
	crand "crypto/rand"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"log"
	"math/rand"
	"os"
	"os/signal"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"wrtctun/pkg/config"
	"wrtctun/pkg/deploy"
	"wrtctun/pkg/proto"
	"wrtctun/pkg/providers"
	"wrtctun/pkg/tunnel"
	"wrtctun/pkg/xmpp"
)

func startDirectStatsLoop(ctx context.Context, tag string, tdStats *tunnel.TurnDirectStats) {
	go func() {
		t := time.NewTicker(1 * time.Second)
		defer t.Stop()
		tick := 0
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				tick++
				txB := tdStats.TxBytes.Load()
				rxB := tdStats.RxBytes.Load()
				active := tdStats.ActiveWorkers.Load()
				total := tdStats.TotalWorkers.Load()
				fmt.Printf("STATS|%d|%d|%d|%d|true|false\n",
					txB, rxB,
					tdStats.TxPackets.Load(), tdStats.RxPackets.Load())
				if total > 0 {
					var sb strings.Builder
					n := int(total)
					if n > len(tdStats.Workers) {
						n = len(tdStats.Workers)
					}
					for i := 0; i < n; i++ {
						if i > 0 {
							sb.WriteByte(';')
						}
						act := 0
						if tdStats.Workers[i].Active.Load() {
							act = 1
						}
						fmt.Fprintf(&sb, "%d:%d:%d:%d", i, act,
							tdStats.Workers[i].TxBytes.Load(),
							tdStats.Workers[i].RxBytes.Load())
					}
					fmt.Printf("WORKERS|%d/%d|%s\n", active, total, sb.String())
				}
				if tick%5 == 0 {
					log.Printf("[%s] Активных воркеров: %d/%d | TX=%.2f MB RX=%.2f MB",
						tag, active, total,
						float64(txB)/(1024*1024), float64(rxB)/(1024*1024))
				}
			}
		}
	}()
}

type noCloseTunIO struct {
	tunnel.TunIO
}

func (n noCloseTunIO) Close() error { return nil }

func main() {
	log.SetFlags(log.Ldate | log.Ltime | log.Lmicroseconds)
	providers.SetupDefaultResolver()

	roomURL := flag.String("room", "", "WebRTC room URL (e.g. wrtc://example.ktalk.ru/my-room)")
	password := flag.String("password", "", "Tunnel password / PSK")
	connMode := flag.String("mode", "rawtun", "Client mode: rawtun | check | deploy | srv-status | srv-restart | srv-stop | srv-logs")
	wrtcMode := flag.String("wrtc-mode", "media_video", "Transport mode: media_video | ws | auto | turn_direct | tcp_direct")
	profile := flag.String("profile", "direct", "Network profile: direct | warp")
	bweMode := flag.String("bwe", "twcc", "BWE mode: twcc | rtcp_only | off")
	useTurn := flag.Bool("turn", false, "Enable TURN relay servers from XMPP extdisco")
	turnProto := flag.String("turn-proto", "auto", "TURN transport in turn_direct: auto | udp | tcp | both")
	turnBalance := flag.Bool("turn-balance", true, "Evenly distribute workers across all TURN servers")
	turnFlowPin := flag.Bool("turn-flow-pin", false, "Pin flows per worker in SharedTunMux (experimental)")
	insecureTLS := flag.Bool("insecure-tls", false, "Skip TLS certificate verification")
	serverUDP := flag.String("server-udp", "", "Server UDP ip:port for turn_direct mode")
	serverTCP := flag.String("server-tcp", "", "Server TCP ip:port for tcp_direct mode")
	tunFdSock := flag.String("tun-fd-sock", "", "Abstract unix socket for Android TUN fd (SCM_RIGHTS)")
	deviceID := flag.String("device-id", "android-client", "Unique client/device ID")
	devicePass := flag.String("device-pass", "", "Per-device tunnel password")
	workers := flag.Int("workers", 1, "Number of parallel workers (1..36)")
	sshHost := flag.String("ssh-host", "", "VPS IP/host for SSH deploy")
	sshPort := flag.String("ssh-port", "22", "VPS SSH port")
	sshUser := flag.String("ssh-user", "root", "VPS SSH user")
	sshPass := flag.String("ssh-pass", "", "VPS SSH password")
	sshKey := flag.String("ssh-key", "", "VPS SSH private key file path or PEM")
	srvBin := flag.String("srv-bin", "", "Local path to wrtctun-server-linux-amd64")
	srvMode := flag.String("srv-mode", "all", "Server mode for deploy: all | turn_direct | sfu")
	deployPanel := flag.Bool("panel", true, "Install web panel on :8088")
	panelDomain := flag.String("panel-domain", "", "Domain for Let's Encrypt HTTPS web panel during deploy")
	panelUserFlag := flag.String("panel-user", "", "Custom web panel username during deploy")
	panelPassFlag := flag.String("panel-pass", "", "Custom web panel password during deploy")
	panelPortFlag := flag.Int("panel-port", 0, "Custom web panel port during deploy (0 = random free port)")
	adBlock := flag.Bool("adblock", false, "Enable local DNS adblock on TUN")
	socksListen := flag.String("socks-listen", "127.0.0.1:10808", "Local SOCKS5 listen addr for -mode proxy")
	httpListen := flag.String("http-listen", "127.0.0.1:10809", "Local HTTP proxy listen addr for -mode proxy")
	flag.Parse()

	wrapTunIO := func(t tunnel.TunIO) tunnel.TunIO {
		if *adBlock {
			return tunnel.WrapAdBlockTunIO(t)
		}
		return t
	}
	openClientTun := func(ctx context.Context, ip, dns string, mtu int) (tunnel.TunIO, error) {
		switch strings.ToLower(strings.TrimSpace(*connMode)) {
		case "proxy":
			t, err := tunnel.StartDesktopProxy(ctx, ip, dns, mtu, *socksListen, *httpListen)
			if err != nil {
				return nil, err
			}
			return wrapTunIO(t), nil
		case "tun":
			t, err := tunnel.OpenDesktopTun(ip, dns, mtu, *serverUDP)
			if err != nil {
				return nil, err
			}
			return wrapTunIO(t), nil
		default:
			if *tunFdSock == "" {
				return nil, fmt.Errorf("-tun-fd-sock is required in rawtun mode")
			}
			f, err := tunnel.RecvTunFD(*tunFdSock)
			if err != nil {
				return nil, err
			}
			return wrapTunIO(tunnel.NewFileTunIO(f)), nil
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	resolveSSHKey := func(raw string) (string, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			return "", nil
		}
		if strings.Contains(s, "-----BEGIN") {
			return s, nil
		}
		b, rErr := os.ReadFile(s)
		if rErr != nil {
			return "", fmt.Errorf("read ssh-key %s: %w", s, rErr)
		}
		return string(b), nil
	}

	// SSH deploy & remote server management modes
	lowerMode := strings.ToLower(*connMode)
	if lowerMode == "deploy" {
		keyPEM, kErr := resolveSSHKey(*sshKey)
		if kErr != nil {
			fmt.Printf("DEPLOY|error|%v\n", kErr)
			os.Exit(1)
		}
		if *sshHost == "" || (*sshPass == "" && keyPEM == "") {
			fmt.Println("DEPLOY|error|Укажите IP сервера и SSH пароль или ключ")
			os.Exit(1)
		}
		if !*deployPanel && *srvMode != "turn_direct" && *srvMode != "turn_postgres" && *srvMode != "tcp_direct" && *roomURL == "" {
			fmt.Println("DEPLOY|error|Укажите ссылку на комнату для режима без панели")
			os.Exit(1)
		}
		deployPass := *password
		if deployPass == "" {
			var pb [12]byte
			_, _ = crand.Read(pb[:])
			deployPass = hex.EncodeToString(pb[:])
		}
		err := deploy.DeployAndStart(ctx, deploy.DeployConfig{
			Host:           *sshHost,
			Port:           *sshPort,
			User:           *sshUser,
			Password:       *sshPass,
			PrivateKey:     keyPEM,
			BinPath:        *srvBin,
			RoomURL:        *roomURL,
			TunnelPassword: deployPass,
			Profile:        *profile,
			ServerMode:     *srvMode,
			DeployPanel:    *deployPanel,
			PanelUser:      *panelUserFlag,
			PanelPass:      *panelPassFlag,
			PanelPort:      *panelPortFlag,
			PanelDomain:    *panelDomain,
			MTU:            1400,
		}, func(msg string) {
			fmt.Println("DEPLOY_LOG|" + msg)
		})
		if err != nil {
			fmt.Printf("DEPLOY|error|%v\n", err)
			os.Exit(1)
		}
		fmt.Println("DEPLOY|ok|Сервер установлен и запущен")
		return
	}
	if strings.HasPrefix(lowerMode, "srv-") {
		action := strings.TrimPrefix(lowerMode, "srv-")
		keyPEM, kErr := resolveSSHKey(*sshKey)
		if kErr != nil {
			fmt.Printf("DEPLOY|error|%v\n", kErr)
			os.Exit(1)
		}
		if *sshHost == "" || (*sshPass == "" && keyPEM == "") {
			fmt.Println("DEPLOY|error|Укажите IP и SSH пароль или ключ")
			os.Exit(1)
		}
		var err error
		logCb := func(msg string) { fmt.Println("DEPLOY_LOG|" + msg) }
		if action == "cert" {
			err = deploy.IssuePanelCert(ctx, *sshHost, *sshPort, *sshUser, *sshPass, keyPEM, *panelDomain, logCb)
		} else if action == "update" {
			err = deploy.UpdateServerBinary(ctx, *sshHost, *sshPort, *sshUser, *sshPass, keyPEM, logCb)
		} else {
			err = deploy.ServerAction(ctx, *sshHost, *sshPort, *sshUser, *sshPass, keyPEM, action, logCb)
		}
		if err != nil {
			fmt.Printf("DEPLOY|error|%v\n", err)
			os.Exit(1)
		}
		fmt.Println("DEPLOY|ok|" + action)
		return
	}

	if *srvMode != "turn_direct" && *srvMode != "turn_postgres" && *srvMode != "tcp_direct" && lowerMode != "deploy" && lowerMode != "discover-ktalk" && lowerMode != "discover-dion" && lowerMode != "discover-postgres" && !strings.EqualFold(*wrtcMode, "tcp_direct") && !strings.EqualFold(*wrtcMode, "turn_postgres") && strings.TrimSpace(*roomURL) == "" {
		fmt.Println("STATE|error|Укажите ссылку звонка")
		os.Exit(1)
	}

	cfg := config.DirectProfile()
	if strings.EqualFold(*profile, "warp") {
		cfg = config.WarpProfile()
	}
	switch strings.ToLower(*bweMode) {
	case "rtcp_only":
		cfg.BweMode = config.BweRtcpOnly
	case "off":
		cfg.BweMode = config.BweOff
	default:
		cfg.BweMode = config.BweTwcc
	}
	cfg.JvbUseTurn = *useTurn
	cfg.InsecureTLS = *insecureTLS
	cfg.DevicePass = *devicePass
	cfg.TurnProto = *turnProto
	cfg.TurnBalance = *turnBalance
	cfg.TurnFlowPin = *turnFlowPin

	if lowerMode == "ping-google" {
		ms, pErr := tunnel.ProbePingGoogle(ctx, *roomURL, *password, *deviceID, *serverUDP, *serverTCP, *wrtcMode, cfg)
		if pErr != nil {
			fmt.Printf("PING|err|%v\n", pErr)
			os.Exit(1)
		}
		fmt.Printf("PING|ok|%d\n", ms)
		return
	}

	// Check-only mode: verify room bootstrap & XMPP SASL ANONYMOUS + MUC connectivity
	if strings.EqualFold(*connMode, "check") {
		target, err := config.ParseRoomURL(*roomURL)
		if err != nil {
			log.Fatalf("[CHECK] invalid room url: %v", err)
		}
		t0 := time.Now()
		boot, err := providers.BootstrapRoom(ctx, target, cfg)
		if err != nil {
			fmt.Printf("CHECK|error|%v\n", err)
			os.Exit(1)
		}
		xs, err := xmpp.Connect(ctx, boot, cfg, xmpp.NewEndpointID(""))
		if err != nil {
			fmt.Printf("CHECK|error|%v\n", err)
			os.Exit(1)
		}
		xs.Close()
		fmt.Printf("CHECK|ok|%s|%s|%dms\n", boot.Kind, boot.ConferenceID, time.Since(t0).Milliseconds())
		return
	}

	if strings.EqualFold(*connMode, "check-protocols") {
		targets, tErr := config.ParseRoomURLs(*roomURL)
		if tErr != nil || len(targets) == 0 {
			fmt.Printf("PROTO_ERR|invalid room url: %v\n", tErr)
			os.Exit(1)
		}
		roomToTest := targets[0].RawURL
		allModes := []config.WrtcMode{
			config.ModeWs,
			config.ModeWsTurbo,
			config.ModeMediaVideo,
			config.ModeTurnVideo,
			config.ModeTurnCross,
			config.ModeTurnTLS,
			config.ModeTurnP2P,
		}
		var modesToTest []config.WrtcMode
		rawFilter := strings.TrimSpace(*wrtcMode)
		if rawFilter != "" && !strings.EqualFold(rawFilter, "all") {
			for _, part := range strings.Split(rawFilter, ",") {
				p := strings.ToLower(strings.TrimSpace(part))
				for _, am := range allModes {
					if string(am) == p {
						modesToTest = append(modesToTest, am)
					}
				}
			}
		}
		if len(modesToTest) == 0 {
			modesToTest = allModes
		}
		for _, m := range modesToTest {
			pCtx, pCancel := context.WithTimeout(ctx, 14*time.Second)
			t0 := time.Now()
			detail, pErr := tunnel.ProbeProtocol(pCtx, roomToTest, *password, *deviceID, m, cfg)
			ms := time.Since(t0).Milliseconds()
			pCancel()
			if pErr != nil {
				fmt.Printf("PROTO|%s|err|%d|%v\n", m, ms, pErr)
			} else {
				fmt.Printf("PROTO|%s|ok|%d|%s\n", m, ms, detail)
			}
		}
		fmt.Println("PROTO_DONE")
		return
	}

	if strings.EqualFold(*connMode, "discover-ktalk") {
		var extra []string
		for _, part := range strings.FieldsFunc(*roomURL, func(r rune) bool {
			return r == ',' || r == '\n' || r == '\r' || r == ' ' || r == '\t'
		}) {
			if s := strings.TrimSpace(part); s != "" {
				extra = append(extra, s)
			}
		}
		found := providers.DiscoverKtalkDomains(
			ctx, extra, cfg,
			func(domain, room string, ms int64) {
				fmt.Printf("FOUND|%s|%s|%d\n", domain, room, ms)
			},
			func(checked, total int) {
				fmt.Printf("PROGRESS|%d|%d\n", checked, total)
			},
		)
		fmt.Printf("DONE|%d\n", found)
		return
	}

	if strings.EqualFold(*connMode, "discover-postgres") {
		found := 0
		for i := 1; i <= 5; i++ {
			if ctx.Err() != nil {
				break
			}
			fmt.Printf("PROGRESS|%d|5\n", i)
			roomName := fmt.Sprintf("wt%d", 10000+time.Now().UnixNano()%89999+int64(i))
			t0 := time.Now()
			pCtx, pCancel := context.WithTimeout(ctx, 10*time.Second)
			svrs, pErr := providers.FetchBoshTurnServers(pCtx, "jitsi.postgrespro.ru", roomName, cfg)
			pCancel()
			if pErr == nil && len(svrs) > 0 {
				room := "wrtc://jitsi.postgrespro.ru/" + roomName
				fmt.Printf("FOUND|jitsi.postgrespro.ru|%s|%d\n", room, time.Since(t0).Milliseconds())
				found++
			}
		}
		fmt.Printf("DONE|%d\n", found)
		return
	}

	if strings.EqualFold(*connMode, "discover-dion") {
		var extra []string
		for _, part := range strings.FieldsFunc(*roomURL, func(r rune) bool {
			return r == ',' || r == '\n' || r == '\r' || r == ' ' || r == '\t'
		}) {
			if s := strings.TrimSpace(part); s != "" {
				extra = append(extra, s)
			}
		}
		found := providers.DiscoverDionRooms(
			ctx, extra, cfg,
			func(room string, _ int, ms int64) {
				fmt.Printf("FOUND|dion.vc|%s|%d\n", room, ms)
			},
			func(checked, total int) {
				fmt.Printf("PROGRESS|%d|%d\n", checked, total)
			},
			func(vCtx context.Context, info *providers.DionJoinInfo) bool {
				return tunnel.VerifyDionTurn(vCtx, info, cfg.InsecureTLS)
			},
		)
		fmt.Printf("DONE|%d\n", found)
		return
	}

	// Multi-domain check mode: probe each room/domain in -room for signaling + TURN relays
	if strings.EqualFold(*connMode, "check-domains") {
		targets, err := config.ParseRoomURLs(*roomURL)
		if err != nil {
			fmt.Printf("CHECK|error|%v\n", err)
			os.Exit(1)
		}
		var wg sync.WaitGroup
		var okCnt atomic.Int32
		for _, t := range targets {
			wg.Add(1)
			go func(tgt config.RoomTarget) {
				defer wg.Done()
				pCtx, pCancel := context.WithTimeout(ctx, 8*time.Second)
				defer pCancel()
				kind, uCnt, tCnt, ms, turnList, relayStatus, pErr := tunnel.ProbeRoomTurn(pCtx, tgt.RawURL, *serverUDP, cfg)
				if pErr != nil {
					fmt.Printf("DOMCHECK|%s|err|%s|0|0|%d|%v||\n", tgt.Domain, kind, ms, pErr)
					return
				}
				okCnt.Add(1)
				fmt.Printf("DOMCHECK|%s|ok|%s|%d|%d|%d|OK|%s|%s\n", tgt.Domain, kind, uCnt, tCnt, ms, strings.Join(turnList, ", "), relayStatus)
			}(t)
		}
		wg.Wait()
		fmt.Printf("CHECK|done|%d/%d\n", okCnt.Load(), len(targets))
		return
	}

	if strings.EqualFold(*connMode, "check-media-out") {
		targets, err := config.ParseRoomURLs(*roomURL)
		if err != nil || len(targets) == 0 {
			fmt.Printf("MEDIAOUT|err|invalid room url: %v\n", err)
			os.Exit(1)
		}
		for _, t := range targets {
			pCtx, pCancel := context.WithTimeout(ctx, 10*time.Second)
			rep, pErr := tunnel.ProbeMediaOut(pCtx, t.RawURL, cfg)
			pCancel()
			if pErr != nil {
				fmt.Printf("MEDIAOUT|err|✗ %s • %v\n", t.Domain, pErr)
			} else {
				for _, line := range strings.Split(rep, "\n") {
					fmt.Printf("MEDIAOUT|ok|%s\n", line)
				}
			}
		}
		return
	}

	// Generate new Kontur.Talk room from the first *.ktalk.ru domain in -room
	if strings.EqualFold(*connMode, "gen-ktalk") {
		targets, err := config.ParseRoomURLs(*roomURL)
		if err != nil {
			fmt.Printf("GEN|error|%v\n", err)
			os.Exit(1)
		}
		gCtx, gCancel := context.WithTimeout(ctx, 10*time.Second)
		defer gCancel()
		newURL, gErr := providers.CreateKonturTalkRoom(gCtx, targets[0].Domain, cfg)
		if gErr != nil {
			fmt.Printf("GEN|error|%v\n", gErr)
			os.Exit(1)
		}
		fmt.Printf("GEN|ok|%s\n", newURL)
		return
	}

	if strings.TrimSpace(*password) == "" {
		log.Fatal("[CLIENT] -password is required")
	}

	mode := config.ModeMediaVideo
	switch strings.ToLower(*wrtcMode) {
	case "turbo_video":
		mode = config.ModeTurboVideo
	case "turn_video":
		mode = config.ModeTurnVideo
	case "turn_p2p":
		mode = config.ModeTurnP2P
	case "turn_cross":
		mode = config.ModeTurnCross
	case "turn_tls":
		mode = config.ModeTurnTLS
	case "ws":
		mode = config.ModeWs
	case "ws_turbo":
		mode = config.ModeWsTurbo
	case "split_video":
		mode = config.ModeSplitVideo
	case "split_ws":
		mode = config.ModeSplitWs
	case "auto":
		mode = config.ModeAuto
	}

	numWorkers := *workers
	if numWorkers < 1 {
		numWorkers = 1
	}
	maxW := 2
	if strings.EqualFold(*wrtcMode, "turn_direct") || strings.EqualFold(*wrtcMode, "turn_postgres") || strings.EqualFold(*wrtcMode, "tcp_direct") {
		maxW = 36
	} else if mode == config.ModeTurnCross || mode == config.ModeTurnTLS || mode == config.ModeTurnP2P || mode == config.ModeWsTurbo {
		maxW = 12
	} else if mode == config.ModeTurnVideo || mode == config.ModeMediaVideo || mode == config.ModeWs || mode == config.ModeAuto {
		maxW = 4
	}
	if numWorkers > maxW {
		numWorkers = maxW
	}

	if strings.EqualFold(*wrtcMode, "tcp_direct") {
		tcpAddr := strings.TrimSpace(*serverTCP)
		if tcpAddr == "" {
			tcpAddr = strings.TrimSpace(*serverUDP)
		}
		if tcpAddr == "" {
			fmt.Println("STATE|error|-server-tcp is required for tcp_direct mode")
			os.Exit(1)
		}
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
		go func() {
			<-sigCh
			cancel()
		}()
		go func() {
			sc := bufio.NewScanner(os.Stdin)
			for sc.Scan() {
				if strings.TrimSpace(sc.Text()) == "STOP" {
					cancel()
					return
				}
			}
		}()
		var tdStats tunnel.TurnDirectStats
		startDirectStatsLoop(ctx, "TCP-DIRECT", &tdStats)
		fmt.Println("STATE|connecting")
		err := tunnel.RunTCPDirectClient(ctx, *password, tcpAddr, *deviceID, numWorkers, func(ip, dns string, mtu int) (tunnel.TunIO, error) {
			fmt.Printf("RAWCONF|%s|%s|%d\n", ip, dns, mtu)
			fmt.Println("STATE|connected")
			return openClientTun(ctx, ip, dns, mtu)
		}, &tdStats)
		if err != nil && ctx.Err() == nil {
			fmt.Printf("STATE|error|%v\n", err)
			log.Fatalf("[CLIENT] tcp_direct error: %v", err)
		}
		fmt.Println("STATE|stopped")
		return
	}

	if strings.EqualFold(*wrtcMode, "turn_direct") || strings.EqualFold(*wrtcMode, "turn_postgres") {
		if strings.TrimSpace(*serverUDP) == "" {
			fmt.Println("STATE|error|-server-udp is required for turn_direct mode")
			os.Exit(1)
		}
		effRoom := *roomURL
		if strings.EqualFold(*wrtcMode, "turn_postgres") && !strings.Contains(strings.ToLower(effRoom), "postgrespro.ru") {
			effRoom = "wrtc://jitsi.postgrespro.ru/wrtctun"
		}
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
		go func() {
			<-sigCh
			cancel()
		}()
		rebindCh := make(chan struct{}, 4)
		go func() {
			sc := bufio.NewScanner(os.Stdin)
			for sc.Scan() {
				cmd := strings.TrimSpace(sc.Text())
				if cmd == "STOP" {
					cancel()
					return
				}
				if cmd == "REBIND" {
					select {
					case rebindCh <- struct{}{}:
					default:
					}
				}
			}
		}()
		var tdStats tunnel.TurnDirectStats
		startDirectStatsLoop(ctx, "TURN-DIRECT", &tdStats)
		fmt.Println("STATE|connecting")
		err := tunnel.RunTurnDirectClient(ctx, effRoom, *password, *serverUDP, *deviceID, *turnProto, numWorkers, cfg, func(ip, dns string, mtu int) (tunnel.TunIO, error) {
			fmt.Printf("RAWCONF|%s|%s|%d\n", ip, dns, mtu)
			fmt.Println("STATE|connected")
			return openClientTun(ctx, ip, dns, mtu)
		}, &tdStats, rebindCh)
		if err != nil && ctx.Err() == nil {
			fmt.Printf("STATE|error|%v\n", err)
			log.Fatalf("[CLIENT] turn_direct error: %v", err)
		}
		fmt.Println("STATE|stopped")
		return
	}

	targets, err := config.ParseRoomURLs(*roomURL)
	if err != nil {
		log.Fatalf("[CLIENT] invalid room url: %v", err)
	}
	if mode == config.ModeSplitVideo || mode == config.ModeSplitWs {
		numWorkers = 2
	}
	if len(targets) > 1 {
		rng := rand.New(rand.NewSource(time.Now().UnixNano()))
		rng.Shuffle(len(targets), func(i, j int) {
			targets[i], targets[j] = targets[j], targets[i]
		})
	}

	engines := make([]*tunnel.ClientEngine, numWorkers)
	for i := 0; i < numWorkers; i++ {
		tgt := targets[i%len(targets)]
		if len(targets) > 1 {
			log.Printf("[CLIENT w%d] Выбрана случайная комната (%d доступно): %s", i, len(targets), tgt.RawURL)
		}
		eng, err := tunnel.NewClientEngine(tgt.RawURL, *password, *deviceID, mode, cfg)
		if err != nil {
			log.Fatalf("[CLIENT] init error (%s): %v", tgt.Domain, err)
		}
		eng.SetWorkerID(i)
		engines[i] = eng
	}

	// Signals
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigCh
		cancel()
	}()

	// Stdin control loop (PAUSE / RESUME / STOP) compatible with RTpTUN1
	go func() {
		sc := bufio.NewScanner(os.Stdin)
		for sc.Scan() {
			switch strings.TrimSpace(sc.Text()) {
			case "PAUSE":
				for _, e := range engines {
					e.SetPaused(true)
				}
			case "RESUME":
				for _, e := range engines {
					e.SetPaused(false)
				}
			case "STOP":
				cancel()
				return
			}
		}
	}()

	// Periodic aggregated telemetry emitter for Android UI
	go func() {
		t := time.NewTicker(1 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				var txB, rxB, txP, rxP uint64
				var warmed, fallback bool
				hasPeer := false
				for _, e := range engines {
					p := e.Peer()
					if p == nil {
						continue
					}
					hasPeer = true
					txB += p.Stats.TxBytes.Load()
					rxB += p.Stats.RxBytes.Load()
					txP += p.Stats.TxVideoPackets.Load()
					rxP += p.Stats.RxVideoPackets.Load()
					if p.Stats.VideoWarmedUp.Load() {
						warmed = true
					}
					if p.Stats.FallbackActive.Load() {
						fallback = true
					}
				}
				if hasPeer {
					fmt.Printf("STATS|%d|%d|%d|%d|%v|%v\n", txB, rxB, txP, rxP, warmed, fallback)
					var sb strings.Builder
					activeCnt := 0
					for idx, e := range engines {
						if idx > 0 {
							sb.WriteByte(';')
						}
						p := e.Peer()
						if p != nil {
							activeCnt++
							fmt.Fprintf(&sb, "%d:1:%d:%d", idx, p.Stats.TxBytes.Load(), p.Stats.RxBytes.Load())
						} else {
							fmt.Fprintf(&sb, "%d:0:0:0", idx)
						}
					}
					fmt.Printf("WORKERS|%d/%d|%s\n", activeCnt, len(engines), sb.String())
				}
			}
		}
	}()

	fmt.Println("STATE|connecting")
	var sharedMux *tunnel.SharedTunMux
	var directFileTun tunnel.TunIO
	var directSplitTun tunnel.TunIO
	isSplit := mode == config.ModeSplitVideo || mode == config.ModeSplitWs
	muxReady := make(chan struct{})
	var muxOnce sync.Once

	var wg sync.WaitGroup
	var primaryErr error
	for i := 0; i < numWorkers; i++ {
		idx := i
		wg.Add(1)
		go func() {
			defer wg.Done()
			if idx > 0 {
				// Stagger secondary workers slightly and wait until primary TUN is ready
				select {
				case <-muxReady:
				case <-ctx.Done():
					return
				}
				staggerMs := 350
				if isSplit {
					staggerMs = 100
				} else if mode == config.ModeWsTurbo || numWorkers > 8 {
					staggerMs = 120
				}
				time.Sleep(time.Duration(idx*staggerMs) * time.Millisecond)
			}
			for ctx.Err() == nil {
				err := engines[idx].ConnectAndRun(ctx, func(auth *proto.AuthResponse) (tunnel.TunIO, error) {
					if idx == 0 {
						if directFileTun == nil && sharedMux == nil && directSplitTun == nil {
							fmt.Println("STATE|connected")
							baseTun, err := openClientTun(ctx, auth.TunIP, auth.DNS, auth.MTU)
							if err != nil {
								return nil, err
							}
							if numWorkers == 1 {
								directFileTun = baseTun
								muxOnce.Do(func() { close(muxReady) })
								return noCloseTunIO{TunIO: directFileTun}, nil
							}
							if isSplit {
								directSplitTun = baseTun
								muxOnce.Do(func() { close(muxReady) })
								return noCloseTunIO{TunIO: directSplitTun}, nil
							}
							sharedMux = tunnel.NewSharedTunMux(baseTun, numWorkers)
							for w := 1; w < numWorkers; w++ {
								sharedMux.SetWorkerActive(w, false)
							}
							muxOnce.Do(func() { close(muxReady) })
						}
						if numWorkers == 1 {
							return noCloseTunIO{TunIO: directFileTun}, nil
						}
						if isSplit {
							return noCloseTunIO{TunIO: directSplitTun}, nil
						}
						return &tunnel.WorkerTunView{Mux: sharedMux, WorkerID: idx}, nil
					}
					if isSplit {
						return noCloseTunIO{TunIO: directSplitTun}, nil
					}
					sharedMux.SetWorkerActive(idx, true)
					return &tunnel.WorkerTunView{Mux: sharedMux, WorkerID: idx}, nil
				})
				if idx > 0 && sharedMux != nil {
					sharedMux.SetWorkerActive(idx, false)
				}
				if ctx.Err() != nil {
					break
				}
				// If primary failed before TUN was even opened, fail fast.
				if idx == 0 && directFileTun == nil && sharedMux == nil && directSplitTun == nil {
					primaryErr = err
					cancel()
					break
				}
				log.Printf("[CLIENT w%d] Disconnected (%v), reconnecting in 2s...", idx, err)
				select {
				case <-time.After(2 * time.Second):
				case <-ctx.Done():
					return
				}
			}
		}()
	}
	wg.Wait()
	if directFileTun != nil {
		_ = directFileTun.Close()
	}
	if directSplitTun != nil {
		_ = directSplitTun.Close()
	}
	if sharedMux != nil {
		_ = sharedMux.Close()
	}
	if primaryErr != nil && !errors.Is(primaryErr, context.Canceled) {
		fmt.Printf("STATE|error|%v\n", primaryErr)
		log.Fatalf("[CLIENT] exited with error: %v", primaryErr)
	}
	fmt.Println("STATE|stopped")
}
