package tunnel

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"wrtctun/pkg/config"
	"wrtctun/pkg/providers"
)

// PanelLogBuffer keeps the last N log lines in memory for the web dashboard.
type PanelLogBuffer struct {
	mu    sync.Mutex
	lines []string
	max   int
	buf   bytes.Buffer
}

func NewPanelLogBuffer(max int) *PanelLogBuffer {
	if max <= 0 {
		max = 80
	}
	return &PanelLogBuffer{max: max}
}

func (b *PanelLogBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.buf.Write(p)
	for {
		line, err := b.buf.ReadString('\n')
		if err != nil {
			if line != "" {
				b.buf.WriteString(line)
			}
			break
		}
		line = strings.TrimSpace(line)
		if line != "" {
			b.lines = append(b.lines, line)
			if len(b.lines) > b.max {
				b.lines = b.lines[len(b.lines)-b.max:]
			}
		}
	}
	return len(p), nil
}

func (b *PanelLogBuffer) Lines() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]string, len(b.lines))
	copy(out, b.lines)
	return out
}

// StartWebPanel launches a responsive HTTP dashboard & forwarding control panel on listenAddr.
func StartWebPanel(ctx context.Context, listenAddr, panelUser, panelPass, panelPath, tunnelPass, mode, profile string, rooms []string, tunName string, udpSrv *DirectUDPServer, logBuf *PanelLogBuffer) {
	if strings.TrimSpace(listenAddr) == "" {
		return
	}
	basePath := strings.Trim(strings.TrimSpace(panelPath), "/")
	if strings.TrimSpace(profile) == "" {
		profile = "direct"
	}
	startedAt := time.Now()
	mux := http.NewServeMux()
	clientStore := NewClientStore()
	clientStore.SyncInstalledProtocols(mode, rooms)

	// Periodically sync per-peer traffic & enforce device expiry/GB quotas
	go func() {
		t := time.NewTicker(5 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if udpSrv != nil {
					snap := udpSrv.Snapshot()
					for _, tag := range clientStore.SyncFromPeers(snap.Peers) {
						udpSrv.KickPeer(tag)
					}
				}
			}
		}
	}()

	var cpuMu sync.Mutex
	var prevCPUTotal, prevCPUIdle uint64
	readCPUUsagePct := func() float64 {
		b, err := os.ReadFile("/proc/stat")
		if err != nil {
			return 0
		}
		for _, line := range strings.Split(string(b), "\n") {
			if strings.HasPrefix(line, "cpu ") {
				fields := strings.Fields(line)
				if len(fields) < 5 {
					break
				}
				var total, idle uint64
				for i, f := range fields[1:] {
					v, _ := strconv.ParseUint(f, 10, 64)
					total += v
					if i == 3 || i == 4 { // idle + iowait
						idle += v
					}
				}
				cpuMu.Lock()
				dt := total - prevCPUTotal
				di := idle - prevCPUIdle
				prevCPUTotal = total
				prevCPUIdle = idle
				cpuMu.Unlock()
				if dt == 0 {
					return 0
				}
				pct := float64(dt-di) * 100.0 / float64(dt)
				if pct < 0 {
					pct = 0
				}
				if pct > 100 {
					pct = 100
				}
				return pct
			}
		}
		return 0
	}

	readSysMem := func() (usedMB, totalMB, pct float64) {
		b, err := os.ReadFile("/proc/meminfo")
		if err != nil {
			return 0, 0, 0
		}
		var totalKB, availKB uint64
		for _, line := range strings.Split(string(b), "\n") {
			if strings.HasPrefix(line, "MemTotal:") {
				fields := strings.Fields(line)
				if len(fields) >= 2 {
					totalKB, _ = strconv.ParseUint(fields[1], 10, 64)
				}
			} else if strings.HasPrefix(line, "MemAvailable:") {
				fields := strings.Fields(line)
				if len(fields) >= 2 {
					availKB, _ = strconv.ParseUint(fields[1], 10, 64)
				}
			}
		}
		if totalKB == 0 {
			return 0, 0, 0
		}
		usedKB := totalKB - availKB
		totalMB = float64(totalKB) / 1024.0
		usedMB = float64(usedKB) / 1024.0
		pct = float64(usedKB) * 100.0 / float64(totalKB)
		return usedMB, totalMB, pct
	}

	readLoadAvg := func() string {
		b, err := os.ReadFile("/proc/loadavg")
		if err != nil {
			return "0.00"
		}
		fields := strings.Fields(string(b))
		if len(fields) > 0 {
			return fields[0]
		}
		return "0.00"
	}

	var authMu sync.RWMutex
	var authToken string
	recomputeAuth := func() {
		if panelPass != "" || panelUser != "" {
			sum := sha256.Sum256([]byte("wrtctun-panel:" + panelUser + ":" + panelPass))
			authToken = hex.EncodeToString(sum[:16])
		} else {
			authToken = ""
		}
	}
	recomputeAuth()

	var upstreamMu sync.Mutex
	upstreamMode := "direct"
	upstreamStatus := "Прямой выход VPS (без перенаправления)"
	upstreamJSON := ""

	checkCreds := func(u, p string) bool {
		authMu.RLock()
		pu, pp := panelUser, panelPass
		authMu.RUnlock()
		userOK := pu == "" || subtle.ConstantTimeCompare([]byte(u), []byte(pu)) == 1
		passOK := pp == "" || subtle.ConstantTimeCompare([]byte(p), []byte(pp)) == 1
		return userOK && passOK
	}

	isAuthed := func(r *http.Request) bool {
		authMu.RLock()
		pu, pp, tokVal := panelUser, panelPass, authToken
		authMu.RUnlock()
		if pp == "" && pu == "" {
			return true
		}
		if tok := r.URL.Query().Get("token"); tok != "" && pp != "" && subtle.ConstantTimeCompare([]byte(tok), []byte(pp)) == 1 {
			return true
		}
		if c, err := r.Cookie("wt_auth"); err == nil && subtle.ConstantTimeCompare([]byte(c.Value), []byte(tokVal)) == 1 {
			return true
		}
		user, pass, ok := r.BasicAuth()
		if ok && checkCreds(user, pass) {
			return true
		}
		return false
	}

	requireAuth := func(w http.ResponseWriter, r *http.Request) bool {
		if isAuthed(r) {
			return true
		}
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return false
	}

	mux.HandleFunc("/api/login", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			Username string `json:"username"`
			Password string `json:"password"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 1024)).Decode(&req); err != nil {
			http.Error(w, "Bad request", http.StatusBadRequest)
			return
		}
		if !checkCreds(strings.TrimSpace(req.Username), req.Password) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = fmt.Fprint(w, `{"ok":false,"error":"Неверный логин или пароль"}`)
			return
		}
		http.SetCookie(w, &http.Cookie{
			Name:     "wt_auth",
			Value:    authToken,
			Path:     "/",
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
			MaxAge:   86400 * 30,
		})
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"ok":true}`)
	})

	mux.HandleFunc("/api/stats", func(w http.ResponseWriter, r *http.Request) {
		if !requireAuth(w, r) {
			return
		}
		var snap DirectServerSnapshot
		if udpSrv != nil {
			snap = udpSrv.Snapshot()
		}
		var ms runtime.MemStats
		runtime.ReadMemStats(&ms)
		var logs []string
		if logBuf != nil {
			logs = logBuf.Lines()
		}
		upstreamMu.Lock()
		uMode, uStat, uJSON := upstreamMode, upstreamStatus, upstreamJSON
		upstreamMu.Unlock()

		workersActive := 0
		for _, p := range snap.Peers {
			workersActive += p.Relays
		}
		totalPkts := snap.UplinkPkts + snap.DownlinkPkts
		totalErrs := snap.DecryptErr + snap.UnpackErr + snap.NoPeerErr + snap.WriteErr
		stabilityPct := 100.0
		if totalPkts > 0 && totalErrs > 0 {
			stabilityPct = 100.0 - (float64(totalErrs)*100.0)/float64(totalPkts+totalErrs)
			if stabilityPct < 0 {
				stabilityPct = 0
			}
		}
		cpuPct := readCPUUsagePct()
		sysUsedMB, sysTotalMB, sysMemPct := readSysMem()

		resp := map[string]any{
			"mode":             mode,
			"tun":              tunName,
			"uptime_sec":       int64(time.Since(startedAt).Seconds()),
			"goroutines":       runtime.NumGoroutine(),
			"mem_mb":           fmt.Sprintf("%.1f", float64(ms.Alloc)/(1024*1024)),
			"cpu_pct":          cpuPct,
			"sys_ram_used_mb":  sysUsedMB,
			"sys_ram_total_mb": sysTotalMB,
			"sys_ram_pct":      sysMemPct,
			"load_avg":         readLoadAvg(),
			"users_online":     len(snap.Peers),
			"workers_active":   workersActive,
			"stability_pct":    stabilityPct,
			"vpn_paused":       udpSrv != nil && udpSrv.IsPaused(),
			"panel_user":       func() string { authMu.RLock(); defer authMu.RUnlock(); return panelUser }(),
			"profile":          profile,
			"installed_rooms":  rooms,
			"direct_udp":       snap,
			"nat_rules":        listNatPreroutingRules(),
			"logs":             logs,
			"upstream_mode":    uMode,
			"upstream_status":  uStat,
			"upstream_json":    uJSON,
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(resp)
	})

	mux.HandleFunc("/api/kick", func(w http.ResponseWriter, r *http.Request) {
		if !requireAuth(w, r) {
			return
		}
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		tag := r.URL.Query().Get("tag")
		ok := udpSrv != nil && udpSrv.KickPeer(tag)
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"ok":%v}`, ok)
	})

	mux.HandleFunc("/api/clients", func(w http.ResponseWriter, r *http.Request) {
		if !requireAuth(w, r) {
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		if r.Method == http.MethodGet {
			if udpSrv != nil {
				clientStore.SyncFromPeers(udpSrv.Snapshot().Peers)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ok":      true,
				"clients": clientStore.List(),
			})
			return
		}
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			Action     string  `json:"action"`
			ID         string  `json:"id"`
			Name       string  `json:"name"`
			RoomURL    string  `json:"room_url"`
			Mode       string  `json:"mode"`
			Workers    int     `json:"workers"`
			LimitGB    float64 `json:"limit_gb"`
			ExpiryDays int     `json:"expiry_days"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 16384)).Decode(&req); err != nil {
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": err.Error()})
			return
		}
		switch req.Action {
		case "create":
			c := clientStore.Create(req.Name, req.RoomURL, req.Mode, req.Workers, req.LimitGB, req.ExpiryDays)
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "client": c})
		case "delete":
			ok := clientStore.Delete(req.ID)
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": ok})
		case "toggle":
			ok, enabled := clientStore.Toggle(req.ID)
			if ok && !enabled && udpSrv != nil {
				for _, p := range udpSrv.Snapshot().Peers {
					if p.ClientID == req.ID {
						udpSrv.KickPeer(p.Tag)
					}
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": ok, "enabled": enabled})
		case "reset_traffic":
			ok := clientStore.ResetTraffic(req.ID)
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": ok})
		case "config":
			c, ok := clientStore.Get(req.ID)
			if !ok {
				_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": "Устройство не найдено"})
				return
			}
			host := r.Host
			if h, _, err := net.SplitHostPort(host); err == nil {
				host = h
			}
			port := "51821"
			cfgObj := map[string]any{
				"v":        3,
				"name":     c.Name,
				"room":     c.RoomURL,
				"pass":     tunnelPass,
				"mode":     c.Mode,
				"profile":  profile,
				"bwe":      "off",
				"workers":  c.Workers,
				"turn":     false,
				"tproto":   "auto",
				"insecure": true,
				"ex_ru":    true,
				"turn_bal": true,
				"host":     host,
				"udp":      host + ":" + port,
			}
			b, _ := json.MarshalIndent(cfgObj, "", "  ")
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "config": string(b), "client": c})
		default:
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": "unknown action"})
		}
	})

	mux.HandleFunc("/api/gen_calls", func(w http.ResponseWriter, r *http.Request) {
		if !requireAuth(w, r) {
			return
		}
		var req struct {
			Provider string `json:"provider"`
			Count    int    `json:"count"`
		}
		_ = json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req)
		if req.Count < 1 {
			req.Count = 1
		}
		if req.Count > 3 {
			req.Count = 3
		}
		gCtx, gCancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer gCancel()
		cfg := config.DirectProfile()
		cfg.InsecureTLS = true

		var rooms []string
		var roomsMu sync.Mutex
		if strings.EqualFold(req.Provider, "dion") {
			providers.DiscoverDionRooms(gCtx, nil, cfg, func(roomURL string, turnCount int, ms int64) {
				roomsMu.Lock()
				if len(rooms) < req.Count && roomURL != "" {
					rooms = append(rooms, roomURL)
					if len(rooms) >= req.Count {
						gCancel()
					}
				}
				roomsMu.Unlock()
			}, nil, func(vCtx context.Context, info *providers.DionJoinInfo) bool {
				return VerifyDionTurn(vCtx, info, cfg.InsecureTLS)
			})
		} else {
			domains := []string{"n4h2vol5.ktalk.ru", "talk.ktalk.ru", "meet.ktalk.ru", "demo.ktalk.ru", "open.ktalk.ru"}
			for i := 0; i < req.Count*2 && len(rooms) < req.Count; i++ {
				dom := domains[i%len(domains)]
				if u, err := providers.CreateKonturTalkRoom(gCtx, dom, cfg); err == nil && u != "" {
					rooms = append(rooms, u)
				}
			}
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":    len(rooms) > 0,
			"rooms": rooms,
			"error": func() string { if len(rooms) == 0 { return "Не удалось сгенерировать звонки" }; return "" }(),
		})
	})

	mux.HandleFunc("/api/forward", func(w http.ResponseWriter, r *http.Request) {
		if !requireAuth(w, r) {
			return
		}
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			Action   string `json:"action"`
			Proto    string `json:"proto"`
			ExtPort  int    `json:"ext_port"`
			DestIP   string `json:"dest_ip"`
			DestPort int    `json:"dest_port"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
			http.Error(w, "Invalid JSON", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if runtime.GOOS != "linux" {
			_, _ = fmt.Fprint(w, `{"ok":false,"error":"iptables работает только на Linux VPS"}`)
			return
		}
		if err := applyForwardRule(req.Action, req.Proto, req.ExtPort, req.DestIP, req.DestPort); err != nil {
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": err.Error()})
			return
		}
		_, _ = fmt.Fprint(w, `{"ok":true}`)
	})

	mux.HandleFunc("/api/upstream", func(w http.ResponseWriter, r *http.Request) {
		if !requireAuth(w, r) {
			return
		}
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			Action string `json:"action"` // convert | apply_direct | apply_warp | apply_xray
			Input  string `json:"input"`  // vless://, vmess://, trojan://, ss:// or raw JSON
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32768)).Decode(&req); err != nil {
			http.Error(w, "Invalid JSON", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if req.Action == "convert" {
			cfgJSON, err := convertLinkOrJSONToXray(req.Input)
			if err != nil {
				_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": err.Error()})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "json": cfgJSON})
			return
		}
		upstreamMu.Lock()
		defer upstreamMu.Unlock()
		switch req.Action {
		case "apply_direct":
			clearUpstreamRedirect(tunName)
			upstreamMode = "direct"
			upstreamStatus = "Прямой выход VPS (без перенаправления)"
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "status": upstreamStatus})
		case "apply_warp":
			if err := applyWarpUpstream(tunName); err != nil {
				_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": err.Error()})
				return
			}
			upstreamMode = "warp"
			upstreamStatus = "WARP перенаправление активно (повышенная нагрузка на VPS)"
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "status": upstreamStatus})
		case "apply_xray":
			cfgJSON, err := convertLinkOrJSONToXray(req.Input)
			if err != nil {
				_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": err.Error()})
				return
			}
			upstreamJSON = cfgJSON
			if err := applyXrayUpstream(tunName, cfgJSON); err != nil {
				_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": err.Error(), "json": cfgJSON})
				return
			}
			upstreamMode = "xray"
			upstreamStatus = "Xray перенаправление активно (:12345, повышенная нагрузка на VPS)"
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "status": upstreamStatus, "json": cfgJSON})
		default:
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": "unknown action"})
		}
	})

	mux.HandleFunc("/api/panel_auth", func(w http.ResponseWriter, r *http.Request) {
		if !requireAuth(w, r) {
			return
		}
		var req struct {
			Username string `json:"username"`
			Password string `json:"password"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 2048)).Decode(&req); err != nil {
			http.Error(w, "Bad request", http.StatusBadRequest)
			return
		}
		newUser := strings.TrimSpace(req.Username)
		newPass := strings.TrimSpace(req.Password)
		if newPass == "" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprint(w, `{"ok":false,"error":"Пароль не может быть пустым"}`)
			return
		}
		authMu.Lock()
		if newUser != "" {
			panelUser = newUser
		}
		panelPass = newPass
		recomputeAuth()
		tokVal := authToken
		curUser := panelUser
		authMu.Unlock()

		// Persist in systemd unit if present
		const unitPath = "/etc/systemd/system/wrtctun-server.service"
		if raw, err := os.ReadFile(unitPath); err == nil {
			s := string(raw)
			lines := strings.Split(s, "\n")
			for i, ln := range lines {
				if strings.HasPrefix(ln, "ExecStart=") {
					// Strip previous -panel-user / -panel-pass / -panel-path if any and append updated ones
					if idx := strings.Index(ln, " -panel-user "); idx > 0 {
						ln = ln[:idx]
					}
					pathFlag := ""
					if basePath != "" {
						pathFlag = fmt.Sprintf(` -panel-path %q`, basePath)
					}
					lines[i] = fmt.Sprintf(`%s -panel-user %q -panel-pass %q%s`, ln, curUser, newPass, pathFlag)
				}
			}
			_ = os.WriteFile(unitPath, []byte(strings.Join(lines, "\n")), 0644)
			_ = exec.Command("systemctl", "daemon-reload").Run()
		}

		http.SetCookie(w, &http.Cookie{
			Name:     "wt_auth",
			Value:    tokVal,
			Path:     "/",
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
			MaxAge:   86400 * 30,
		})
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"ok":true}`)
	})

	mux.HandleFunc("/api/vpn_control", func(w http.ResponseWriter, r *http.Request) {
		if !requireAuth(w, r) {
			return
		}
		var req struct {
			Paused bool `json:"paused"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 512)).Decode(&req); err != nil {
			http.Error(w, "Bad request", http.StatusBadRequest)
			return
		}
		if udpSrv != nil {
			udpSrv.SetPaused(req.Paused)
		}
		log.Printf("[PANEL] VPN paused=%v", req.Paused)
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"ok":true,"vpn_paused":%v}`, req.Paused)
	})

	mux.HandleFunc("/api/uninstall_self", func(w http.ResponseWriter, r *http.Request) {
		if !requireAuth(w, r) {
			return
		}
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"ok":true}`)
		go func() {
			time.Sleep(600 * time.Millisecond)
			_ = exec.Command("sh", "-c", "systemctl disable wrtctun-server 2>/dev/null || true; rm -f /etc/systemd/system/wrtctun-server.service /usr/local/bin/wrtctun-server; rm -rf /etc/wrtctun; systemctl daemon-reload; systemctl stop wrtctun-server").Run()
			os.Exit(0)
		}()
	})

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if tok := r.URL.Query().Get("token"); tok != "" && panelPass != "" && subtle.ConstantTimeCompare([]byte(tok), []byte(panelPass)) == 1 {
			http.SetCookie(w, &http.Cookie{
				Name:     "wt_auth",
				Value:    authToken,
				Path:     "/",
				HttpOnly: true,
				SameSite: http.SameSiteLaxMode,
				MaxAge:   86400 * 30,
			})
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if !isAuthed(r) {
			_, _ = fmt.Fprint(w, webLoginHTML)
			return
		}
		_, _ = fmt.Fprint(w, webPanelHTML)
	})

	var handler http.Handler = mux
	if basePath != "" {
		prefix := "/" + basePath
		stripped := http.StripPrefix(prefix, mux)
		handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == prefix {
				http.Redirect(w, r, prefix+"/", http.StatusFound)
				return
			}
			if !strings.HasPrefix(r.URL.Path, prefix+"/") {
				http.NotFound(w, r)
				return
			}
			stripped.ServeHTTP(w, r)
		})
	}

	srv := &http.Server{
		Addr:              listenAddr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		<-ctx.Done()
		sCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(sCtx)
	}()
	go func() {
		if basePath != "" {
			log.Printf("[PANEL] Web dashboard listening on %s/%s/", listenAddr, basePath)
		} else {
			log.Printf("[PANEL] Web dashboard listening on %s", listenAddr)
		}
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Printf("[PANEL] Web dashboard error: %v", err)
		}
	}()
}

func clearUpstreamRedirect(tunName string) {
	if runtime.GOOS != "linux" {
		return
	}
	_ = exec.Command("iptables", "-t", "nat", "-D", "PREROUTING", "-i", tunName, "-p", "tcp", "-j", "REDIRECT", "--to-ports", "12345").Run()
	_ = exec.Command("ip", "rule", "del", "fwmark", "51820", "table", "51820").Run()
	_ = exec.Command("pkill", "-f", "/etc/wrtctun-xray.json").Run()
}

func applyWarpUpstream(tunName string) error {
	if runtime.GOOS != "linux" {
		return fmt.Errorf("WARP маршрутизация поддерживается только на Linux VPS")
	}
	clearUpstreamRedirect(tunName)
	// Check if warp interface (wgcf / warp) exists
	if exec.Command("ip", "link", "show", "wgcf").Run() == nil {
		_ = exec.Command("ip", "route", "replace", "default", "dev", "wgcf", "table", "51820").Run()
		_ = exec.Command("iptables", "-t", "mangle", "-A", "PREROUTING", "-i", tunName, "-j", "MARK", "--set-mark", "51820").Run()
		return exec.Command("ip", "rule", "add", "fwmark", "51820", "table", "51820").Run()
	}
	if exec.Command("ip", "link", "show", "warp").Run() == nil {
		_ = exec.Command("ip", "route", "replace", "default", "dev", "warp", "table", "51820").Run()
		_ = exec.Command("iptables", "-t", "mangle", "-A", "PREROUTING", "-i", tunName, "-j", "MARK", "--set-mark", "51820").Run()
		return exec.Command("ip", "rule", "add", "fwmark", "51820", "table", "51820").Run()
	}
	return fmt.Errorf("Интерфейс wgcf/warp не найден на VPS. Установите wgcf или используйте Xray")
}

func applyXrayUpstream(tunName, cfgJSON string) error {
	if runtime.GOOS != "linux" {
		return fmt.Errorf("Xray перенаправление поддерживается только на Linux VPS")
	}
	xrayBin, err := exec.LookPath("xray")
	if err != nil {
		xrayBin, err = exec.LookPath("sing-box")
		if err != nil {
			return fmt.Errorf("На VPS не найден бинарник xray (/usr/local/bin/xray). JSON сгенерирован — установите xray на сервер")
		}
	}
	clearUpstreamRedirect(tunName)
	if err := os.WriteFile("/etc/wrtctun-xray.json", []byte(cfgJSON), 0o600); err != nil {
		return err
	}
	cmd := exec.Command(xrayBin, "run", "-c", "/etc/wrtctun-xray.json")
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("ошибка запуска xray: %w", err)
	}
	go func() { _ = cmd.Wait() }()
	_ = exec.Command("iptables", "-t", "nat", "-C", "PREROUTING", "-i", tunName, "-p", "tcp", "-j", "REDIRECT", "--to-ports", "12345").Run()
	return exec.Command("iptables", "-t", "nat", "-A", "PREROUTING", "-i", tunName, "-p", "tcp", "-j", "REDIRECT", "--to-ports", "12345").Run()
}

func convertLinkOrJSONToXray(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", fmt.Errorf("вставьте ссылку vless://, trojan://, vmess://, ss:// или готовый JSON")
	}
	if strings.HasPrefix(s, "{") {
		var tmp any
		if err := json.Unmarshal([]byte(s), &tmp); err != nil {
			return "", fmt.Errorf("некорректный JSON: %w", err)
		}
		pretty, _ := json.MarshalIndent(tmp, "", "  ")
		return string(pretty), nil
	}

	var outbound map[string]any
	switch {
	case strings.HasPrefix(s, "vless://"):
		u, err := url.Parse(s)
		if err != nil {
			return "", err
		}
		port, _ := strconv.Atoi(u.Port())
		if port == 0 {
			port = 443
		}
		q := u.Query()
		netType := q.Get("type")
		if netType == "" {
			netType = "tcp"
		}
		sec := q.Get("security")
		stream := map[string]any{"network": netType}
		if sec == "tls" || sec == "reality" {
			stream["security"] = sec
			sni := q.Get("sni")
			if sni == "" {
				sni = u.Hostname()
			}
			if sec == "reality" {
				stream["realitySettings"] = map[string]any{
					"serverName":  sni,
					"fingerprint": q.Get("fp"),
					"publicKey":   q.Get("pbk"),
					"shortId":     q.Get("sid"),
				}
			} else {
				stream["tlsSettings"] = map[string]any{"serverName": sni}
			}
		}
		if netType == "ws" {
			stream["wsSettings"] = map[string]any{"path": q.Get("path")}
		} else if netType == "grpc" {
			stream["grpcSettings"] = map[string]any{"serviceName": q.Get("serviceName")}
		}
		userObj := map[string]any{
			"id":         u.User.Username(),
			"encryption": "none",
		}
		if fl := q.Get("flow"); fl != "" {
			userObj["flow"] = fl
		}
		outbound = map[string]any{
			"tag":      "proxy",
			"protocol": "vless",
			"settings": map[string]any{
				"vnext": []any{
					map[string]any{
						"address": u.Hostname(),
						"port":    port,
						"users":   []any{userObj},
					},
				},
			},
			"streamSettings": stream,
		}
	case strings.HasPrefix(s, "trojan://"):
		u, err := url.Parse(s)
		if err != nil {
			return "", err
		}
		port, _ := strconv.Atoi(u.Port())
		if port == 0 {
			port = 443
		}
		q := u.Query()
		sni := q.Get("sni")
		if sni == "" {
			sni = u.Hostname()
		}
		outbound = map[string]any{
			"tag":      "proxy",
			"protocol": "trojan",
			"settings": map[string]any{
				"servers": []any{
					map[string]any{
						"address":  u.Hostname(),
						"port":     port,
						"password": u.User.Username(),
					},
				},
			},
			"streamSettings": map[string]any{
				"network":     "tcp",
				"security":    "tls",
				"tlsSettings": map[string]any{"serverName": sni},
			},
		}
	case strings.HasPrefix(s, "vmess://"):
		b64 := strings.TrimPrefix(s, "vmess://")
		rawJSON, err := base64.StdEncoding.DecodeString(b64)
		if err != nil {
			rawJSON, err = base64.RawStdEncoding.DecodeString(b64)
			if err != nil {
				return "", fmt.Errorf("некорректный base64 vmess://")
			}
		}
		var vm map[string]any
		if err := json.Unmarshal(rawJSON, &vm); err != nil {
			return "", err
		}
		port := 443
		switch pv := vm["port"].(type) {
		case float64:
			port = int(pv)
		case string:
			port, _ = strconv.Atoi(pv)
		}
		netType, _ := vm["net"].(string)
		if netType == "" {
			netType = "tcp"
		}
		tlsMode, _ := vm["tls"].(string)
		stream := map[string]any{"network": netType}
		if tlsMode == "tls" {
			stream["security"] = "tls"
		}
		outbound = map[string]any{
			"tag":      "proxy",
			"protocol": "vmess",
			"settings": map[string]any{
				"vnext": []any{
					map[string]any{
						"address": vm["add"],
						"port":    port,
						"users": []any{
							map[string]any{"id": vm["id"], "alterId": 0},
						},
					},
				},
			},
			"streamSettings": stream,
		}
	default:
		return "", fmt.Errorf("поддерживаются vless://, trojan://, vmess:// или JSON")
	}

	full := map[string]any{
		"log": map[string]any{"loglevel": "warning"},
		"inbounds": []any{
			map[string]any{
				"tag":      "dokodemo-in",
				"port":     12345,
				"listen":   "0.0.0.0",
				"protocol": "dokodemo-door",
				"settings": map[string]any{"network": "tcp", "followRedirect": true},
				"sniffing": map[string]any{"enabled": true, "destOverride": []string{"http", "tls"}},
			},
		},
		"outbounds": []any{
			outbound,
			map[string]any{"tag": "direct", "protocol": "freedom"},
		},
	}
	b, err := json.MarshalIndent(full, "", "  ")
	return string(b), err
}

func listNatPreroutingRules() []string {
	if runtime.GOOS != "linux" {
		return nil
	}
	out, err := exec.Command("iptables", "-t", "nat", "-S", "PREROUTING").CombinedOutput()
	if err != nil {
		return nil
	}
	var rules []string
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "-A PREROUTING") {
			rules = append(rules, line)
		}
	}
	return rules
}

func applyForwardRule(action, proto string, extPort int, destIP string, destPort int) error {
	proto = strings.ToLower(strings.TrimSpace(proto))
	if proto != "udp" && proto != "tcp" {
		proto = "udp"
	}
	switch action {
	case "add_hop":
		_ = exec.Command("iptables", "-t", "nat", "-C", "PREROUTING", "-p", "udp", "--dport", "51820:51840", "-j", "REDIRECT", "--to-ports", "51821").Run()
		return exec.Command("iptables", "-t", "nat", "-A", "PREROUTING", "-p", "udp", "--dport", "51820:51840", "-j", "REDIRECT", "--to-ports", "51821").Run()
	case "del_hop":
		return exec.Command("iptables", "-t", "nat", "-D", "PREROUTING", "-p", "udp", "--dport", "51820:51840", "-j", "REDIRECT", "--to-ports", "51821").Run()
	case "add_dnat", "del_dnat":
		if extPort < 1024 || extPort > 65535 || destPort < 1 || destPort > 65535 {
			return fmt.Errorf("invalid port range")
		}
		ip := net.ParseIP(strings.TrimSpace(destIP)).To4()
		if ip == nil || ip[0] != 172 || ip[1] != 112 || ip[2] != 224 {
			return fmt.Errorf("dest_ip must be inside 172.112.224.0/24")
		}
		op := "-A"
		if action == "del_dnat" {
			op = "-D"
		}
		dest := fmt.Sprintf("%s:%d", ip.String(), destPort)
		return exec.Command("iptables", "-t", "nat", op, "PREROUTING", "-p", proto, "--dport", strconv.Itoa(extPort), "-j", "DNAT", "--to-destination", dest).Run()
	default:
		return fmt.Errorf("unknown action")
	}
}

//go:embed web/login.html
var webLoginHTML string

//go:embed web/panel.html
var webPanelHTML string
