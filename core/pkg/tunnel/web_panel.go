package tunnel

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"html"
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

// ServerVersion is the current wrtctun-server version (can be overridden via -ldflags).
var ServerVersion = "1.2.1"

const autoUpdateFlagPath = "/etc/wrtctun/autoupdate"

func isAutoUpdateEnabled() bool {
	b, err := os.ReadFile(autoUpdateFlagPath)
	if err != nil {
		return false
	}
	return strings.TrimSpace(string(b)) == "1"
}

func setAutoUpdateEnabled(on bool) error {
	_ = os.MkdirAll("/etc/wrtctun", 0755)
	val := "0"
	if on {
		val = "1"
	}
	return os.WriteFile(autoUpdateFlagPath, []byte(val), 0644)
}

func compareSemver(a, b string) int {
	parse := func(v string) [3]int {
		v = strings.TrimPrefix(strings.TrimSpace(v), "v")
		parts := strings.Split(v, ".")
		var out [3]int
		for i := 0; i < 3 && i < len(parts); i++ {
			n, _ := strconv.Atoi(strings.TrimFunc(parts[i], func(r rune) bool { return r < '0' || r > '9' }))
			out[i] = n
		}
		return out
	}
	va, vb := parse(a), parse(b)
	for i := 0; i < 3; i++ {
		if va[i] > vb[i] {
			return 1
		}
		if va[i] < vb[i] {
			return -1
		}
	}
	return 0
}

func checkLatestServerRelease(ctx context.Context) (latest string, hasUpdate bool, downloadURL string, htmlURL string, err error) {
	arch := runtime.GOARCH
	if arch != "arm64" {
		arch = "amd64"
	}
	assetName := "wrtctun-server-linux-" + arch
	downloadURL = "https://github.com/VSd223/WrtcTun/releases/latest/download/" + assetName
	htmlURL = "https://github.com/VSd223/WrtcTun/releases/latest"

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.github.com/repos/VSd223/WrtcTun/releases/latest", nil)
	if err != nil {
		return "", false, downloadURL, htmlURL, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "WrtcTun-Server/"+ServerVersion)

	cli := &http.Client{Timeout: 12 * time.Second}
	resp, err := cli.Do(req)
	if err != nil {
		return "", false, downloadURL, htmlURL, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", false, downloadURL, htmlURL, fmt.Errorf("GitHub API HTTP %d", resp.StatusCode)
	}
	var rel struct {
		TagName string `json:"tag_name"`
		HTMLURL string `json:"html_url"`
		Assets  []struct {
			Name               string `json:"name"`
			BrowserDownloadURL string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 256*1024)).Decode(&rel); err != nil {
		return "", false, downloadURL, htmlURL, err
	}
	latest = strings.TrimPrefix(strings.TrimSpace(rel.TagName), "v")
	if rel.HTMLURL != "" {
		htmlURL = rel.HTMLURL
	}
	for _, a := range rel.Assets {
		if a.Name == assetName && a.BrowserDownloadURL != "" {
			downloadURL = a.BrowserDownloadURL
			break
		}
	}
	hasUpdate = latest != "" && compareSemver(latest, ServerVersion) > 0
	return latest, hasUpdate, downloadURL, htmlURL, nil
}

func applyServerSelfUpdate(ctx context.Context, downloadURL string) error {
	if runtime.GOOS != "linux" {
		return fmt.Errorf("автообновление бинарника поддерживается только на Linux VPS")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, downloadURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "WrtcTun-Server/"+ServerVersion)
	cli := &http.Client{Timeout: 90 * time.Second}
	resp, err := cli.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download HTTP %d", resp.StatusCode)
	}
	const binPath = "/usr/local/bin/wrtctun-server"
	tmpPath := binPath + ".new"
	f, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0755)
	if err != nil {
		return err
	}
	n, copyErr := io.Copy(f, io.LimitReader(resp.Body, 128*1024*1024))
	_ = f.Close()
	if copyErr != nil || n < 1024*1024 {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("неполная загрузка бинарника (%d байт): %v", n, copyErr)
	}
	if err := os.Chmod(tmpPath, 0755); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, binPath); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}


func generateRoomsForMode(parentCtx context.Context, modeOrProv string, count int) []string {
	if count < 1 {
		count = 1
	}
	if count > 10 {
		count = 10
	}
	m := strings.ToLower(strings.TrimSpace(modeOrProv))
	prov := "dion"
	if m == "jitsi" || m == "turn_postgres" {
		prov = "jitsi"
	} else if m == "ktalk" || m == "sfu" || m == "media_video" || m == "ws" || m == "ws_turbo" || m == "split_ws" {
		prov = "ktalk"
	}
	gCtx, gCancel := context.WithTimeout(parentCtx, 10*time.Second)
	defer gCancel()
	cfg := config.DirectProfile()
	cfg.InsecureTLS = true
	var rooms []string
	var roomsMu sync.Mutex
	if prov == "jitsi" {
		jitsiHosts := []string{"jitsi.postgrespro.ru", "meet.pesochnitsa.net", "jitsi.4lapy.ru", "jitsi.crpt.ru", "meetings.iitrust.ru", "jitsi.ntv.ru", "jitsi.bcs.ru", "meet.adengi.tech", "conf2.boomstream.com", "meet.fst.sh"}
		for i := 0; i < count; i++ {
			var rb [4]byte
			_, _ = rand.Read(rb[:])
			host := jitsiHosts[i%len(jitsiHosts)]
			rooms = append(rooms, "wrtc://"+host+"/wt-"+hex.EncodeToString(rb[:]))
		}
	} else if prov == "dion" {
		providers.DiscoverDionRooms(gCtx, nil, cfg, func(roomURL string, turnCount int, ms int64) {
			roomsMu.Lock()
			if len(rooms) < count && roomURL != "" {
				rooms = append(rooms, roomURL)
				if len(rooms) >= count {
					gCancel()
				}
			}
			roomsMu.Unlock()
		}, nil, func(vCtx context.Context, info *providers.DionJoinInfo) bool {
			return VerifyDionTurn(vCtx, info, cfg.InsecureTLS)
		})
	} else {
		domains := []string{"n4h2vol5.ktalk.ru", "talk.ktalk.ru", "meet.ktalk.ru", "demo.ktalk.ru", "open.ktalk.ru"}
		for i := 0; i < count*2 && len(rooms) < count; i++ {
			dom := domains[i%len(domains)]
			if u, err := providers.CreateKonturTalkRoom(gCtx, dom, cfg); err == nil && u != "" {
				rooms = append(rooms, u)
			}
		}
	}
	return rooms
}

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
func extractPort(listen, def string) string {
	listen = strings.TrimSpace(listen)
	if _, p, err := net.SplitHostPort(listen); err == nil && p != "" {
		return p
	}
	if strings.HasPrefix(listen, ":") && len(listen) > 1 {
		return strings.TrimPrefix(listen, ":")
	}
	return def
}

func StartWebPanel(ctx context.Context, listenAddr, panelUser, panelPass, panelPath, tunnelPass, mode, profile string, rooms []string, tunName, udpListen, jitsiListen string, udpSrv, jitsiUdpSrv *DirectUDPServer, webCert, webKey string, logBuf *PanelLogBuffer) {
	dionPort := extractPort(udpListen, "51821")
	jitsiPort := extractPort(jitsiListen, "51823")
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
	if udpSrv != nil {
		udpSrv.SetPassAuth(clientStore.AuthenticateDirectPacket)
	}
	if jitsiUdpSrv != nil {
		jitsiUdpSrv.SetPassAuth(clientStore.AuthenticateDirectPacket)
	}
	clientStore.SyncInstalledProtocols(mode, rooms)

	combinedSnapshot := func() DirectServerSnapshot {
		var out DirectServerSnapshot
		if udpSrv != nil {
			s1 := udpSrv.Snapshot()
			out.UplinkPkts += s1.UplinkPkts
			out.UplinkBytes += s1.UplinkBytes
			out.DownlinkPkts += s1.DownlinkPkts
			out.DownlinkBytes += s1.DownlinkBytes
			out.DecryptErr += s1.DecryptErr
			out.UnpackErr += s1.UnpackErr
			out.NoPeerErr += s1.NoPeerErr
			out.WriteErr += s1.WriteErr
			out.Peers = append(out.Peers, s1.Peers...)
		}
		if jitsiUdpSrv != nil {
			s2 := jitsiUdpSrv.Snapshot()
			out.UplinkPkts += s2.UplinkPkts
			out.UplinkBytes += s2.UplinkBytes
			out.DownlinkPkts += s2.DownlinkPkts
			out.DownlinkBytes += s2.DownlinkBytes
			out.DecryptErr += s2.DecryptErr
			out.UnpackErr += s2.UnpackErr
			out.NoPeerErr += s2.NoPeerErr
			out.WriteErr += s2.WriteErr
			out.Peers = append(out.Peers, s2.Peers...)
		}
		return out
	}
	kickAny := func(tag string) bool {
		k1 := udpSrv != nil && udpSrv.KickPeer(tag)
		k2 := jitsiUdpSrv != nil && jitsiUdpSrv.KickPeer(tag)
		return k1 || k2
	}
	buildClientConfig := func(reqHost string, c ManagedClient) (string, string) {
		host := reqHost
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		port := dionPort
		if strings.EqualFold(c.Mode, "turn_postgres") {
			port = jitsiPort
		}
		passVal := c.Pass
		if c.Mode == "media_video" || c.Mode == "ws" || c.Mode == "ws_turbo" || c.Mode == "split_ws" {
			passVal = tunnelPass
		}
		cfgObj := map[string]any{
			"v":        3,
			"name":     c.Name,
			"room":     c.RoomURL,
			"pass":     passVal,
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
		compact, _ := json.Marshal(cfgObj)
		uri := "wrtctun://" + base64.RawURLEncoding.EncodeToString(compact)
		return string(b), uri
	}

	// Periodically sync per-peer traffic & enforce device expiry/GB quotas
	go func() {
		t := time.NewTicker(5 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				snap := combinedSnapshot()
				for _, tag := range clientStore.SyncFromPeers(snap.Peers) {
					kickAny(tag)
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
		snap := combinedSnapshot()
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
			"dion_port":        dionPort,
			"jitsi_port":       jitsiPort,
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
			"vpn_paused":       (udpSrv != nil && udpSrv.IsPaused()) || (jitsiUdpSrv != nil && jitsiUdpSrv.IsPaused()),
			"panel_user":       func() string { authMu.RLock(); defer authMu.RUnlock(); return panelUser }(),
			"tunnel_pass":      tunnelPass,
			"server_version":   ServerVersion,
			"auto_update":      isAutoUpdateEnabled(),
			"tls_enabled":      webCert != "" && webKey != "",
			"panel_domain":     func() string {
				if strings.Contains(webCert, "/letsencrypt/live/") {
					parts := strings.Split(webCert, "/letsencrypt/live/")
					if len(parts) > 1 {
						return strings.Split(parts[1], "/")[0]
					}
				}
				return ""
			}(),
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
		ok := kickAny(tag)
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"ok":%v}`, ok)
	})

	mux.HandleFunc("/api/clients", func(w http.ResponseWriter, r *http.Request) {
		if !requireAuth(w, r) {
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		if r.Method == http.MethodGet {
			snap := combinedSnapshot()
			clientStore.SyncFromPeers(snap.Peers)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ok":           true,
				"clients":      clientStore.List(),
				"online_peers": len(snap.Peers),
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
			ExpiryDays  int     `json:"expiry_days"`
			ExpiresAt   int64   `json:"expires_at"`
			MaxDevices  int     `json:"max_devices"`
			ResetPeriod string  `json:"reset_period"`
			Pass        string  `json:"pass"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 16384)).Decode(&req); err != nil {
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": err.Error()})
			return
		}
		switch req.Action {
		case "create":
			roomVal := strings.TrimSpace(req.RoomURL)
			if roomVal == "" {
				if autoRooms := generateRoomsForMode(r.Context(), req.Mode, 2); len(autoRooms) > 0 {
					roomVal = strings.Join(autoRooms, ", ")
				}
			}
			c := clientStore.Create(req.Name, roomVal, req.Mode, req.Workers, req.LimitGB, req.ExpiryDays, req.ExpiresAt, req.MaxDevices, req.ResetPeriod, req.Pass)
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "client": c})
		case "edit":
			c, ok := clientStore.Update(req.ID, req.Name, req.RoomURL, req.Mode, req.Workers, req.LimitGB, req.ExpiresAt, req.MaxDevices, req.ResetPeriod, req.Pass)
			if !ok {
				_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": "Устройство не найдено"})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "client": c})
		case "regen_hash":
			hash, ok := clientStore.RegenerateSubHash(req.ID)
			if !ok {
				_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": "Устройство не найдено"})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "sub_hash": hash})
		case "delete":
			ok := clientStore.Delete(req.ID)
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": ok})
		case "toggle":
			ok, enabled := clientStore.Toggle(req.ID)
			if ok && !enabled {
				for _, p := range combinedSnapshot().Peers {
					if p.ManagedID == req.ID || p.ClientID == req.ID {
						kickAny(p.Tag)
					}
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": ok, "enabled": enabled})
		case "reset_traffic":
			ok := clientStore.ResetTraffic(req.ID)
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": ok})
		case "logs":
			c, ok := clientStore.Get(req.ID)
			if !ok {
				_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": "Устройство не найдено"})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "logs": c.Logs, "client": c})
		case "config":
			c, ok := clientStore.Get(req.ID)
			if !ok {
				_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": "Устройство не найдено"})
				return
			}
			cfgStr, uriStr := buildClientConfig(r.Host, c)
			scheme := "http"
			if r.TLS != nil || webCert != "" {
				scheme = "https"
			}
			prefix := ""
			if basePath != "" {
				prefix = "/" + basePath
			}
			subURL := fmt.Sprintf("%s://%s%s/sub/%s", scheme, r.Host, prefix, c.SubHash)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ok":       true,
				"config":   cfgStr,
				"uri":      uriStr,
				"sub_hash": c.SubHash,
				"sub_url":  subURL,
				"client":   c,
			})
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
		if req.Count > 10 {
			req.Count = 10
		}
		gCtx, gCancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer gCancel()
		cfg := config.DirectProfile()
		cfg.InsecureTLS = true

		var rooms []string
		var roomsMu sync.Mutex
		if strings.EqualFold(req.Provider, "jitsi") {
			jitsiHosts := []string{"jitsi.postgrespro.ru", "meet.pesochnitsa.net", "jitsi.4lapy.ru", "jitsi.crpt.ru", "meetings.iitrust.ru", "jitsi.ntv.ru", "jitsi.bcs.ru", "meet.adengi.tech", "conf2.boomstream.com", "meet.fst.sh"}
			for i := 0; i < req.Count; i++ {
				var rb [4]byte
				_, _ = rand.Read(rb[:])
				host := jitsiHosts[i%len(jitsiHosts)]
				rooms = append(rooms, "wrtc://"+host+"/wt-"+hex.EncodeToString(rb[:]))
			}
		} else if strings.EqualFold(req.Provider, "dion") {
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
			OldUsername string `json:"old_username"`
			OldPassword string `json:"old_password"`
			Username    string `json:"username"`
			Password    string `json:"password"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 2048)).Decode(&req); err != nil {
			http.Error(w, "Bad request", http.StatusBadRequest)
			return
		}
		newUser := strings.TrimSpace(req.Username)
		newPass := strings.TrimSpace(req.Password)
		if newPass == "" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprint(w, `{"ok":false,"error":"Новый пароль не может быть пустым"}`)
			return
		}
		authMu.Lock()
		if subtle.ConstantTimeCompare([]byte(strings.TrimSpace(req.OldUsername)), []byte(panelUser)) != 1 ||
			subtle.ConstantTimeCompare([]byte(strings.TrimSpace(req.OldPassword)), []byte(panelPass)) != 1 {
			authMu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprint(w, `{"ok":false,"error":"Неверный старый логин или пароль"}`)
			return
		}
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

	mux.HandleFunc("/api/panel_tls", func(w http.ResponseWriter, r *http.Request) {
		if !requireAuth(w, r) {
			return
		}
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		var req struct {
			Domain string `json:"domain"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 1024)).Decode(&req); err != nil {
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": "Неверный JSON"})
			return
		}
		dom := strings.ToLower(strings.TrimSpace(req.Domain))
		dom = strings.TrimPrefix(dom, "https://")
		dom = strings.TrimPrefix(dom, "http://")
		dom = strings.Split(dom, "/")[0]
		dom = strings.Split(dom, ":")[0]
		if dom == "" || !strings.Contains(dom, ".") {
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": "Укажите корректный домен (например vpn.example.com)"})
			return
		}
		for _, ch := range dom {
			if !((ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') || ch == '.' || ch == '-') {
				_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": "Недопустимые символы в домене"})
				return
			}
		}
		if runtime.GOOS != "linux" {
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": "Выпуск SSL (Certbot) работает только на Linux VPS"})
			return
		}
		shCmd := fmt.Sprintf("if ! command -v certbot >/dev/null 2>&1; then DEBIAN_FRONTEND=noninteractive apt-get update -qq && apt-get install -y -qq certbot; fi && certbot certonly --standalone --non-interactive --agree-tos --register-unsafely-without-email -d %s", dom)
		out, err := exec.Command("sh", "-c", shCmd).CombinedOutput()
		certFile := fmt.Sprintf("/etc/letsencrypt/live/%s/fullchain.pem", dom)
		keyFile := fmt.Sprintf("/etc/letsencrypt/live/%s/privkey.pem", dom)
		if err != nil {
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": fmt.Sprintf("Certbot не смог выпустить сертификат (проверьте A-запись и порт 80): %v | %s", err, strings.TrimSpace(string(out)))})
			return
		}
		if _, statErr := os.Stat(certFile); statErr != nil {
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": "Сертификат не найден после certbot"})
			return
		}
		const unitPath = "/etc/systemd/system/wrtctun-server.service"
		if raw, err := os.ReadFile(unitPath); err == nil {
			lines := strings.Split(string(raw), "\n")
			for i, ln := range lines {
				if strings.HasPrefix(ln, "ExecStart=") {
					// Remove existing -web-cert / -web-key if present
					for _, fl := range []string{" -web-cert ", " -web-key "} {
						if idx := strings.Index(ln, fl); idx > 0 {
							rest := ln[idx+len(fl):]
							if strings.HasPrefix(rest, "\"") {
								if endQ := strings.Index(rest[1:], "\""); endQ >= 0 {
									ln = ln[:idx] + rest[endQ+2:]
								}
							} else if sp := strings.Index(rest, " "); sp >= 0 {
								ln = ln[:idx] + rest[sp:]
							} else {
								ln = ln[:idx]
							}
						}
					}
					lines[i] = fmt.Sprintf(`%s -web-cert %q -web-key %q`, strings.TrimSpace(ln), certFile, keyFile)
				}
			}
			_ = os.WriteFile(unitPath, []byte(strings.Join(lines, "\n")), 0644)
		}
		prefix := ""
		if basePath != "" {
			prefix = "/" + basePath
		}
		httpsURL := fmt.Sprintf("https://%s:8088%s/", dom, prefix)
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "domain": dom, "url": httpsURL})
		go func() {
			time.Sleep(500 * time.Millisecond)
			_ = exec.Command("systemctl", "daemon-reload").Run()
			_ = exec.Command("systemctl", "restart", "wrtctun-server").Run()
		}()
	})

	mux.HandleFunc("/api/server_update", func(w http.ResponseWriter, r *http.Request) {
		if !requireAuth(w, r) {
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		if r.Method == http.MethodGet {
			ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
			defer cancel()
			latest, hasUpd, dlURL, relURL, err := checkLatestServerRelease(ctx)
			if err != nil {
				_ = json.NewEncoder(w).Encode(map[string]any{
					"ok":              false,
					"current_version": ServerVersion,
					"auto_update":     isAutoUpdateEnabled(),
					"error":           err.Error(),
				})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ok":              true,
				"current_version": ServerVersion,
				"latest_version":  latest,
				"has_update":      hasUpd,
				"download_url":    dlURL,
				"release_url":     relURL,
				"auto_update":     isAutoUpdateEnabled(),
			})
			return
		}
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			Action     string `json:"action"`
			AutoUpdate bool   `json:"auto_update"`
		}
		_ = json.NewDecoder(io.LimitReader(r.Body, 1024)).Decode(&req)
		if req.Action == "set_auto" {
			if err := setAutoUpdateEnabled(req.AutoUpdate); err != nil {
				_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": err.Error()})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "auto_update": req.AutoUpdate})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 95*time.Second)
		defer cancel()
		latest, _, dlURL, _, err := checkLatestServerRelease(ctx)
		if err != nil {
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": "Проверка релиза: " + err.Error()})
			return
		}
		if err := applyServerSelfUpdate(ctx, dlURL); err != nil {
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": err.Error()})
			return
		}
		log.Printf("[UPDATE] Сервер обновлён до v%s, перезапуск wrtctun-server...", latest)
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "version": latest})
		go func() {
			time.Sleep(500 * time.Millisecond)
			_ = exec.Command("systemctl", "restart", "wrtctun-server").Run()
		}()
	})

	if runtime.GOOS == "linux" {
		go func() {
			ticker := time.NewTicker(6 * time.Hour)
			defer ticker.Stop()
			for range ticker.C {
				if !isAutoUpdateEnabled() {
					continue
				}
				ctx, cancel := context.WithTimeout(context.Background(), 95*time.Second)
				latest, hasUpd, dlURL, _, err := checkLatestServerRelease(ctx)
				if err == nil && hasUpd {
					if uErr := applyServerSelfUpdate(ctx, dlURL); uErr == nil {
						log.Printf("[AUTO-UPDATE] Обновлено до v%s, перезапуск...", latest)
						cancel()
						_ = exec.Command("systemctl", "restart", "wrtctun-server").Run()
						return
					}
				}
				cancel()
			}
		}()
	}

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
		if jitsiUdpSrv != nil {
			jitsiUdpSrv.SetPaused(req.Paused)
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

	mux.HandleFunc("/sub/", func(w http.ResponseWriter, r *http.Request) {
		hash := strings.Trim(strings.TrimPrefix(r.URL.Path, "/sub/"), "/")
		c, ok := clientStore.FindBySubHash(hash)
		if !ok {
			http.Error(w, "Подписка не найдена", http.StatusNotFound)
			return
		}
		cfgStr, uriStr := buildClientConfig(r.Host, c)
		fmtParam := strings.ToLower(r.URL.Query().Get("format"))
		ua := strings.ToLower(r.Header.Get("User-Agent"))
		if r.URL.Query().Get("raw") == "1" || fmtParam == "json" || strings.Contains(ua, "curl") || strings.Contains(ua, "wrtctun") {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			_, _ = fmt.Fprint(w, cfgStr)
			return
		}
		if fmtParam == "uri" {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			_, _ = fmt.Fprint(w, uriStr)
			return
		}
		lim := "Безлимит"
		if c.LimitGB > 0 {
			lim = fmt.Sprintf("%.1f GB", c.LimitGB)
		}
		maxDev := "Безлимит"
		if c.MaxDevices > 0 {
			maxDev = fmt.Sprintf("%d шт.", c.MaxDevices)
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")
		_, _ = fmt.Fprintf(w, `<!doctype html><html lang="ru"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>WrtcTun — Подписка %s</title><style>body{margin:0;min-height:100vh;display:grid;place-items:center;background:#090d16;color:#e6edf3;font-family:system-ui,sans-serif;padding:16px}.card{max-width:460px;width:100%%;background:#131a29;border:1px solid #26334d;border-radius:20px;padding:22px;display:grid;gap:14px;box-shadow:0 14px 38px rgba(0,0,0,.45)}.btn{display:block;text-align:center;text-decoration:none;padding:13px;border-radius:12px;font-weight:700;cursor:pointer;border:none;font-size:14px}.pri{background:linear-gradient(135deg,#06b6d4,#10b981);color:#04131a}.sec{background:#1e293b;color:#e6edf3;border:1px solid #334155}textarea{width:100%%;min-height:130px;background:#0a0f1a;color:#93c5fd;border:1px solid #26334d;border-radius:12px;padding:10px;font-family:monospace;font-size:12px}</style></head><body><div class="card"><h2 style="margin:0;color:#38bdf8">WrtcTun Подписка</h2><div><b>Устройство:</b> %s<br><b>Режим:</b> %s (%d ворк.)<br><b>Трафик:</b> %.2f MB / %s<br><b>Лимит устройств:</b> %s<br><b>Хэш:</b> <code>%s</code></div><a class="btn pri" href="%s">Открыть в WrtcTun</a><textarea id="c" readonly>%s</textarea><button class="btn sec" onclick="navigator.clipboard.writeText(c.value);this.textContent='Скопировано!'">Скопировать JSON-конфиг</button></div></body></html>`,
			html.EscapeString(c.Name), html.EscapeString(c.Name), html.EscapeString(c.Mode), c.Workers,
			float64(c.UsedBytes)/(1024*1024), lim, maxDev, html.EscapeString(c.SubHash),
			html.EscapeString(uriStr), html.EscapeString(cfgStr))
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
		w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")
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
		var serveErr error
		if webCert != "" && webKey != "" {
			log.Printf("[PANEL] HTTPS TLS enabled (cert=%s)", webCert)
			serveErr = srv.ListenAndServeTLS(webCert, webKey)
		} else {
			serveErr = srv.ListenAndServe()
		}
		if serveErr != nil && serveErr != http.ErrServerClosed {
			log.Printf("[PANEL] Web dashboard error: %v", serveErr)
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
