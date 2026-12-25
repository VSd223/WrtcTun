package providers

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"wrtctun/pkg/config"
)

const (
	dionWebOrigin = "https://dion.vc"
	dionAPIBase   = "https://api.dion.vc"
)

// DionIceServer represents an ICE/STUN/TURN server entry from DION server:you_joined.
type DionIceServer struct {
	URLs       []string `json:"urls"`
	Username   string   `json:"username"`
	Credential string   `json:"credential"`
}

// DionJoinInfo holds the resolved DION guest credentials and ICE/TURN servers.
type DionJoinInfo struct {
	EventID    string
	Slug       string
	Token      string
	SessionID  string
	WssURL     string
	IceServers []DionIceServer
}

func applyDionHeaders(h http.Header) {
	headers := [][2]string{
		{"User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/147.0.0.0 Safari/537.36"},
		{"Accept", "*/*"},
		{"Accept-Language", "en"},
		{"Origin", dionWebOrigin},
		{"Referer", dionWebOrigin + "/"},
		{"Sec-Fetch-Dest", "empty"},
		{"Sec-Fetch-Mode", "cors"},
		{"Sec-Fetch-Site", "same-site"},
		{"d-platform", "web"},
		{"d-browser-type", "Chrome"},
		{"d-browser-version", "147.0.0.0"},
		{"d-device-type", "pc"},
		{"d-device-brand", "Dell"},
		{"d-device-model", "PC"},
		{"d-os", "Windows"},
		{"d-os-version", "10"},
		{"d-screen-width", "1920"},
		{"d-screen-height", "1080"},
	}
	for _, kv := range headers {
		h.Set(kv[0], kv[1])
	}
	h.Set("X-Request-ID", uuid.NewString())
}

func dionAPICall(ctx context.Context, client *http.Client, method, endpoint string, body any, bearer string, out any) error {
	var rd io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, rd)
	if err != nil {
		return err
	}
	applyDionHeaders(req.Header)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	rawResp, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		msg := strings.TrimSpace(string(rawResp))
		if len(msg) > 160 {
			msg = msg[:160]
		}
		return fmt.Errorf("dion HTTP %d: %s", resp.StatusCode, msg)
	}
	if out != nil {
		if err := json.Unmarshal(rawResp, out); err != nil {
			return fmt.Errorf("dion json: %w", err)
		}
	}
	return nil
}

// DionFetchIceServers joins a DION event room as a guest, connects signalling WSS,
// subscribes to the conference, and returns the live ICE/TURN servers from server:you_joined.
func DionFetchIceServers(ctx context.Context, slug string, cfg config.WrtcConfig) (*DionJoinInfo, error) {
	slug = strings.TrimSpace(slug)
	slug = strings.TrimPrefix(slug, "event/")
	if slug == "" {
		return nil, fmt.Errorf("dion: empty room slug")
	}
	profile, err := NewBrowserProfile()
	if err != nil {
		return nil, err
	}
	client := newPortHopHTTPClient(profile, cfg)
	defer client.CloseIdleConnections()

	// 1. Lookup event by slug
	var ev struct {
		ID   string `json:"id"`
		Slug string `json:"slug"`
	}
	if err := dionAPICall(ctx, client, http.MethodGet, dionAPIBase+"/conference/v1/events/slug/"+url.PathEscape(slug), nil, "", &ev); err != nil {
		return nil, fmt.Errorf("dion lookup: %w", err)
	}
	if ev.ID == "" {
		return nil, fmt.Errorf("dion lookup: empty event id")
	}

	// 2. Register anonymous guest
	var guest struct {
		AccessToken string `json:"access_token"`
	}
	if err := dionAPICall(ctx, client, http.MethodPost, dionAPIBase+"/platform/v1/users/register/guest", map[string]string{
		"event_id": ev.ID,
		"name":     profile.DisplayName,
	}, "", &guest); err != nil {
		return nil, fmt.Errorf("dion register guest: %w", err)
	}
	if guest.AccessToken == "" {
		return nil, fmt.Errorf("dion register guest: empty access token")
	}

	// 3. Request WSS signalling URL
	sessionID := uuid.NewString()
	var wssResp struct {
		URL string `json:"url"`
	}
	if err := dionAPICall(ctx, client, http.MethodPost, dionAPIBase+"/conference/v1/connect/wss", map[string]string{
		"session_id": sessionID,
	}, guest.AccessToken, &wssResp); err != nil {
		return nil, fmt.Errorf("dion connect/wss: %w", err)
	}
	if wssResp.URL == "" {
		return nil, fmt.Errorf("dion connect/wss: empty url")
	}

	wssURL := wssResp.URL
	if !strings.Contains(wssURL, "socket_version=") {
		sep := "&"
		if !strings.Contains(wssURL, "?") {
			sep = "?"
		}
		wssURL += sep + "socket_version=2.0"
	}

	// 4. Dial WSS and wait for server:notify:main:connected + server:you_joined
	dialer := websocket.Dialer{
		HandshakeTimeout: 10 * time.Second,
		TLSClientConfig: &tls.Config{
			InsecureSkipVerify: cfg.InsecureTLS,
		},
	}
	hdr := http.Header{}
	applyDionHeaders(hdr)
	wsConn, _, err := dialer.DialContext(ctx, wssURL, hdr)
	if err != nil {
		return nil, fmt.Errorf("dion wss dial: %w", err)
	}
	defer wsConn.Close()

	if dl, ok := ctx.Deadline(); ok {
		_ = wsConn.SetReadDeadline(dl)
	} else {
		_ = wsConn.SetReadDeadline(time.Now().Add(10 * time.Second))
	}

	subscribed := false
	for {
		_, data, err := wsConn.ReadMessage()
		if err != nil {
			return nil, fmt.Errorf("dion wss read: %w", err)
		}
		var fr struct {
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
			Error  *struct {
				Code    int    `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(data, &fr) != nil {
			continue
		}
		if fr.Error != nil {
			return nil, fmt.Errorf("dion rpc error %d: %s", fr.Error.Code, fr.Error.Message)
		}
		if fr.Method == "server:notify:main:connected" && !subscribed {
			subscribed = true
			sub := map[string]any{
				"jsonrpc": "2.0",
				"method":  "client:main:request:subscribe:conference",
				"params": map[string]any{
					"event_id":             ev.ID,
					"conf_user_session_id": sessionID,
					"main_user_session_id": nil,
					"product_version":      "6.14.0",
					"subscription_version": "2.0",
				},
			}
			if err := wsConn.WriteJSON(sub); err != nil {
				return nil, fmt.Errorf("dion subscribe: %w", err)
			}
		} else if fr.Method == "server:you_joined" {
			var joined struct {
				IceServers []DionIceServer `json:"ice_servers"`
			}
			_ = json.Unmarshal(fr.Params, &joined)
			return &DionJoinInfo{
				EventID:    ev.ID,
				Slug:       slug,
				Token:      guest.AccessToken,
				SessionID:  sessionID,
				WssURL:     wssURL,
				IceServers: joined.IceServers,
			}, nil
		}
	}
}

var defaultDionSlugs = []string{
	"demo", "test", "test-room", "open", "guest", "meet", "call", "talk",
	"room", "conf", "conference", "webinar", "stream", "support", "info",
	"help", "public", "live", "video", "edu", "school", "dev", "sandbox",
	"welcome", "dion", "team", "work", "office", "club", "chat", "voice",
	"123", "1234", "111", "000", "abc", "aaa", "main", "general", "free",
	"room1", "room2", "room3", "room4", "room5",
	"test1", "test2", "test3", "meet1", "meet2", "conf1", "conf2",
	"standup", "daily", "sync", "qa", "hr", "sales", "hello", "start",
	"msk", "spb", "rus", "it", "support1", "event", "meeting", "online",
}

func generateDionTripleSlugs(count int) []string {
	const letters = "abcdefghijklmnopqrstuvwxyz"
	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	out := make([]string, 0, count)
	for i := 0; i < count; i++ {
		var b [11]byte
		for j := 0; j < 11; j++ {
			if j == 3 || j == 7 {
				b[j] = '-'
			} else {
				b[j] = letters[rng.Intn(len(letters))]
			}
		}
		out = append(out, string(b[:]))
	}
	return out
}

// DiscoverDionRooms probes user-supplied, triple-letter (xxx-yyy-zzz), and common public DION event slugs
// and reports rooms that allow anonymous guest join and pass optional TURN relay verification.
func DiscoverDionRooms(
	ctx context.Context,
	extra []string,
	cfg config.WrtcConfig,
	onFound func(roomURL string, turnCount int, ms int64),
	onProgress func(checked, total int),
	verifyTurn func(ctx context.Context, info *DionJoinInfo) bool,
) int {
	seen := make(map[string]struct{})
	var slugs []string
	addSlug := func(raw string) {
		s := strings.TrimSpace(raw)
		if idx := strings.IndexByte(s, '?'); idx >= 0 {
			s = s[:idx]
		}
		if idx := strings.IndexByte(s, '#'); idx >= 0 {
			s = s[:idx]
		}
		s = strings.TrimPrefix(s, "https://")
		s = strings.TrimPrefix(s, "http://")
		s = strings.TrimPrefix(s, "dion://")
		s = strings.TrimPrefix(s, "wrtc://")
		s = strings.TrimPrefix(s, "dion.vc/event/")
		s = strings.TrimPrefix(s, "dion.vc/")
		s = strings.TrimPrefix(s, "event/")
		s = strings.Trim(s, "/")
		if s == "" || strings.ContainsAny(s, "./ ") {
			return
		}
		if _, ok := seen[s]; !ok {
			seen[s] = struct{}{}
			slugs = append(slugs, s)
		}
	}
	for _, e := range extra {
		if strings.Contains(strings.ToLower(e), "dion") || !strings.Contains(e, ".") {
			addSlug(e)
		}
	}
	for _, s := range defaultDionSlugs {
		addSlug(s)
	}
	for _, s := range generateDionTripleSlugs(24) {
		addSlug(s)
	}
	total := len(slugs)
	if total == 0 {
		return 0
	}
	if onProgress != nil {
		onProgress(0, total)
	}
	ch := make(chan string, total)
	for _, s := range slugs {
		ch <- s
	}
	close(ch)

	var checked atomic.Int32
	var found atomic.Int32
	var mu sync.Mutex
	var wg sync.WaitGroup
	workers := 10
	if total < workers {
		workers = total
	}
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for slug := range ch {
				if ctx.Err() != nil {
					return
				}
				t0 := time.Now()
				pCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
				info, err := DionFetchIceServers(pCtx, slug, cfg)
				cancel()
				ms := time.Since(t0).Milliseconds()
				if err == nil && info != nil {
					turnCnt := 0
					for _, ice := range info.IceServers {
						for _, u := range ice.URLs {
							if strings.HasPrefix(u, "turn:") || strings.HasPrefix(u, "turns:") {
								turnCnt++
							}
						}
					}
					if turnCnt > 0 {
						vCtx, vCancel := context.WithTimeout(ctx, 5*time.Second)
						ok := verifyTurn == nil || verifyTurn(vCtx, info)
						vCancel()
						if ok {
							found.Add(1)
							if onFound != nil {
								mu.Lock()
								onFound("https://dion.vc/event/"+slug, turnCnt, ms)
								mu.Unlock()
							}
						}
					}
				}
				cur := int(checked.Add(1))
				if onProgress != nil {
					mu.Lock()
					onProgress(cur, total)
					mu.Unlock()
				}
			}
		}()
	}
	wg.Wait()
	return int(found.Load())
}
