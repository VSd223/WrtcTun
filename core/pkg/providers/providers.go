package providers

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"time"

	"wrtctun/pkg/config"
)

type ProviderKind string

const (
	ProviderKonturTalk    ProviderKind = "kontur_talk"
	ProviderStandardJitsi ProviderKind = "standard_jitsi"
	ProviderDion          ProviderKind = "dion"
)

// BrowserProfile emulates a standard desktop browser for REST API and WebSocket handshakes.
type BrowserProfile struct {
	UserAgent      string
	SecChUa        string
	SecChUaMobile  string
	SecChUaPlat    string
	AcceptLanguage string
	DisplayName    string
	CookieJar      http.CookieJar
}

// NewBrowserProfile creates a randomized Chrome-like browser profile with an isolated CookieJar.
func NewBrowserProfile() (*BrowserProfile, error) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, err
	}
	firstNames := []string{
		"Sanya", "Artem", "Maxon", "Diman", "Serega", "Vova", "Denchik", "Kirill",
		"Pasha", "Vlad", "Egor", "Andryuha", "Misha", "Nikita", "Alex", "Ruslan",
		"Zhenya", "Ilya", "Roma", "Kostya", "Oleg", "Anton", "Igor", "Stas",
		"Danil", "Timur", "Vadim", "Gleb", "Yura", "Slava", "Borya", "Taras",
		"Lena", "Nastya", "Dasha", "Olya", "Yulya", "Alina", "Katya", "Vika",
		"Sveta", "Tanya", "Marina", "Ksyusha", "Polina", "Anya", "Lera", "Ira",
		"Артём", "Макс", "Дима", "Саня", "Серёга", "Вова",
		"Den", "Kolyambus", "Tolyan", "Vitya", "Lesha", "Sasha", "Grisha", "Fedor",
		"Matvey", "Stepan", "Zahar", "Bogdan", "Nazar", "Arseniy", "Danya", "Semyon",
		"Rus", "Tima", "Vanya", "Makar", "Platon", "Mark", "Lev", "Gosha",
		"Kira", "Masha", "Sonya", "Milana", "Diana", "Yana", "Rita", "Vera",
		"Nika", "Ulyana", "Liza", "Zlata", "Eva", "Ksenia", "Toma", "Alisa",
		"Денис", "Кирилл", "Паша", "Егор", "Миша", "Никита", "Рома", "Антон",
		"Вадим", "Тимур", "Лена", "Настя", "Даша", "Алина", "Катя", "Вика",
	}
	suffixes := []string{
		"123", "77", "99", "007", "21", "13", "01", "777", "95", "98", "05", "44",
		"2004", "2002", "88", "66", "_k", "_m", "_pro", "_msk", "_spb", "_1", "_99", "_07",
		"", "", "", "",
	}
	fnIdx, _ := rand.Int(rand.Reader, big.NewInt(int64(len(firstNames))))
	sfIdx, _ := rand.Int(rand.Reader, big.NewInt(int64(len(suffixes))))
	base := firstNames[fnIdx.Int64()]
	suf := suffixes[sfIdx.Int64()]

	// Natural small typo / casing variations (~30% chance)
	varRand, _ := rand.Int(rand.Reader, big.NewInt(10))
	switch varRand.Int64() {
	case 0, 1:
		base = strings.ToLower(base)
	case 2:
		// Slight typo: double last character or swap o->0 / a->@ / i->1
		runes := []rune(base)
		if len(runes) >= 4 {
			base = string(runes) + string(runes[len(runes)-1])
		}
	case 3:
		// Drop one middle character as a natural quick-typing typo
		runes := []rune(base)
		if len(runes) >= 5 {
			mid := len(runes) / 2
			base = string(append(runes[:mid], runes[mid+1:]...))
		}
	}
	displayName := base + suf
	return &BrowserProfile{
		UserAgent:      "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36",
		SecChUa:        `"Chromium";v="131", "Not_A Brand";v="24", "Google Chrome";v="131"`,
		SecChUaMobile:  "?0",
		SecChUaPlat:    `"Windows"`,
		AcceptLanguage: "ru-RU,ru;q=0.9,en-US;q=0.8,en;q=0.7",
		DisplayName:    displayName,
		CookieJar:      jar,
	}, nil
}

// ApplyHTTPHeaders sets realistic browser headers on an outgoing HTTP request.
func (p *BrowserProfile) ApplyHTTPHeaders(req *http.Request, isAPI bool) {
	req.Header.Set("User-Agent", p.UserAgent)
	req.Header.Set("Accept-Language", p.AcceptLanguage)
	req.Header.Set("sec-ch-ua", p.SecChUa)
	req.Header.Set("sec-ch-ua-mobile", p.SecChUaMobile)
	req.Header.Set("sec-ch-ua-platform", p.SecChUaPlat)
	if isAPI {
		req.Header.Set("Accept", "application/json, text/plain, */*")
		req.Header.Set("Sec-Fetch-Dest", "empty")
		req.Header.Set("Sec-Fetch-Mode", "cors")
		req.Header.Set("Sec-Fetch-Site", "same-origin")
	} else {
		req.Header.Set("Sec-Fetch-Dest", "empty")
		req.Header.Set("Sec-Fetch-Mode", "websocket")
		req.Header.Set("Sec-Fetch-Site", "same-origin")
	}
}

// RoomBootstrapInfo holds the resolved signaling endpoints and session credentials.
type RoomBootstrapInfo struct {
	Kind                ProviderKind
	Domain              string
	RoomShortName       string
	ConferenceID        string
	SessionToken        string
	AnonymousID         string
	PrimaryWssURL       string
	FallbackWssURL      string
	PreAllocateBeforeMC bool
	Profile             *BrowserProfile
	ResolvedIPs         []string
}

// DetectProvider classifies a domain as KonturTalk or StandardJitsi.
func DetectProvider(domain string) ProviderKind {
	d := strings.ToLower(strings.TrimSpace(domain))
	if d == "dion.vc" || strings.HasSuffix(d, ".dion.vc") {
		return ProviderDion
	}
	if strings.HasSuffix(d, ".ktalk.ru") || d == "ktalk.ru" ||
		strings.HasSuffix(d, ".kontur.ru") || d == "kontur.ru" {
		return ProviderKonturTalk
	}
	return ProviderStandardJitsi
}

var yandexDNSResolver = &net.Resolver{
	PreferGo: true,
	Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
		d := net.Dialer{Timeout: 2 * time.Second}
		if c, err := d.DialContext(ctx, "udp", "77.88.8.8:53"); err == nil {
			return c, nil
		}
		return d.DialContext(ctx, "udp", "77.88.8.1:53")
	},
}

// DialTCPWithPortHop attempts up to `attempts` fast TCP dials so each retry gets
// a fresh ephemeral source port, avoiding degraded ECMP/LAG hash paths.
func DialTCPWithPortHop(ctx context.Context, addr string, attempts int, perAttemptTimeout time.Duration) (net.Conn, error) {
	if attempts < 1 {
		attempts = 1
	}
	if perAttemptTimeout <= 0 {
		perAttemptTimeout = time.Second
	}
	dialTarget := addr
	if host, port, err := net.SplitHostPort(addr); err == nil && net.ParseIP(host) == nil {
		rCtx, rCancel := context.WithTimeout(ctx, 2500*time.Millisecond)
		ips, rErr := net.DefaultResolver.LookupIPAddr(rCtx, host)
		rCancel()
		if rErr != nil || len(ips) == 0 {
			rCtx2, rCancel2 := context.WithTimeout(ctx, 2500*time.Millisecond)
			ips, rErr = yandexDNSResolver.LookupIPAddr(rCtx2, host)
			rCancel2()
		}
		if rErr == nil && len(ips) > 0 {
			// Prefer IPv4 when available
			chosen := ips[0].IP
			for _, ip := range ips {
				if v4 := ip.IP.To4(); v4 != nil {
					chosen = v4
					break
				}
			}
			dialTarget = net.JoinHostPort(chosen.String(), port)
		}
	}
	var lastErr error
	for i := 0; i < attempts; i++ {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		d := net.Dialer{Timeout: perAttemptTimeout, Resolver: yandexDNSResolver}
		conn, err := d.DialContext(ctx, "tcp", dialTarget)
		if err == nil {
			if tc, ok := conn.(*net.TCPConn); ok {
				_ = tc.SetNoDelay(true)
				_ = tc.SetKeepAlive(true)
				_ = tc.SetKeepAlivePeriod(15 * time.Second)
			}
			return conn, nil
		}
		lastErr = err
	}
	return nil, fmt.Errorf("tcp port-hop failed after %d attempts (%s): %w", attempts, addr, lastErr)
}

func newPortHopHTTPClient(profile *BrowserProfile, cfg config.WrtcConfig) *http.Client {
	tr := &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return DialTCPWithPortHop(ctx, addr, cfg.TCPPortHopAttempts, cfg.TCPPortHopTimeout)
		},
		TLSClientConfig: &tls.Config{
			MinVersion:         tls.VersionTLS12,
			InsecureSkipVerify: cfg.InsecureTLS,
		},
		ForceAttemptHTTP2: true,
	}
	return &http.Client{
		Transport: tr,
		Jar:       profile.CookieJar,
		Timeout:   cfg.HTTPRequestTimeout,
	}
}

func randomHex(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return strings.ToUpper(hex.EncodeToString(b))
}

// BootstrapRoom executes pre-signaling HTTP authorization and room resolution.
func BootstrapRoom(ctx context.Context, target config.RoomTarget, cfg config.WrtcConfig) (*RoomBootstrapInfo, error) {
	profile, err := NewBrowserProfile()
	if err != nil {
		return nil, err
	}
	kind := DetectProvider(target.Domain)
	client := newPortHopHTTPClient(profile, cfg)

	// Pre-resolve domain IPs for bypass_ips / DNS caching
	var resolvedIPs []string
	if ips, err := net.DefaultResolver.LookupHost(ctx, target.Domain); err == nil {
		resolvedIPs = ips
	}

	if kind == ProviderKonturTalk {
		return bootstrapKonturTalk(ctx, client, profile, target, resolvedIPs)
	}
	return bootstrapStandardJitsi(ctx, client, profile, target, resolvedIPs)
}

func bootstrapKonturTalk(
	ctx context.Context,
	client *http.Client,
	profile *BrowserProfile,
	target config.RoomTarget,
	resolvedIPs []string,
) (*RoomBootstrapInfo, error) {
	// 1. POST /api/authorize/session
	authBody, _ := json.Marshal(map[string]any{
		"name":            profile.DisplayName,
		"anonymousSecret": randomHex(8),
		"consentOnCreate": true,
	})
	authURL := fmt.Sprintf("https://%s/api/authorize/session", target.Domain)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, authURL, bytes.NewReader(authBody))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	profile.ApplyHTTPHeaders(req, true)

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("ktalk authorize/session: %w", err)
	}
	rawAuth, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("ktalk authorize/session HTTP %d: %s", resp.StatusCode, string(rawAuth))
	}
	var authResp struct {
		Token       string `json:"token"`
		AnonymousID string `json:"anonymousId"`
	}
	if err := json.Unmarshal(rawAuth, &authResp); err != nil || authResp.Token == "" {
		return nil, fmt.Errorf("ktalk authorize/session invalid json: %w", err)
	}

	// 2. GET /api/rooms/{short_name}
	roomURL := fmt.Sprintf("https://%s/api/rooms/%s", target.Domain, url.PathEscape(target.RoomName))
	req2, err := http.NewRequestWithContext(ctx, http.MethodGet, roomURL, nil)
	if err != nil {
		return nil, err
	}
	req2.Header.Set("Authorization", "Session "+authResp.Token)
	profile.ApplyHTTPHeaders(req2, true)

	resp2, err := client.Do(req2)
	if err != nil {
		return nil, fmt.Errorf("ktalk rooms/%s: %w", target.RoomName, err)
	}
	rawRoom, _ := io.ReadAll(io.LimitReader(resp2.Body, 64*1024))
	resp2.Body.Close()
	if resp2.StatusCode < 200 || resp2.StatusCode >= 300 {
		return nil, fmt.Errorf("ktalk rooms/%s HTTP %d: %s", target.RoomName, resp2.StatusCode, string(rawRoom))
	}
	var roomResp struct {
		ConferenceID string `json:"conferenceId"`
	}
	if err := json.Unmarshal(rawRoom, &roomResp); err != nil || roomResp.ConferenceID == "" {
		return nil, fmt.Errorf("ktalk rooms/%s missing conferenceId: %w", target.RoomName, err)
	}

	q1 := url.Values{}
	q1.Set("room", roomResp.ConferenceID)
	q1.Set("sessionToken", authResp.Token)

	q2 := url.Values{}
	q2.Set("room", roomResp.ConferenceID)
	q2.Set("token", authResp.Token)
	q2.Set("lists", "true")

	return &RoomBootstrapInfo{
		Kind:                ProviderKonturTalk,
		Domain:              target.Domain,
		RoomShortName:       target.RoomName,
		ConferenceID:        roomResp.ConferenceID,
		SessionToken:        authResp.Token,
		AnonymousID:         authResp.AnonymousID,
		PrimaryWssURL:       fmt.Sprintf("wss://%s/jitsi/xmpp-websocket?%s", target.Domain, q1.Encode()),
		FallbackWssURL:      fmt.Sprintf("wss://%s/xmpp-websocket?%s", target.Domain, q2.Encode()),
		PreAllocateBeforeMC: false, // Prosody/Jicofo on Ktalk requires MUC join before focus IQ
		Profile:             profile,
		ResolvedIPs:         resolvedIPs,
	}, nil
}

// CreateKonturTalkRoom attempts to create a new anonymous room on a *.ktalk.ru space.
func CreateKonturTalkRoom(ctx context.Context, domain string, cfg config.WrtcConfig) (string, error) {
	domain = strings.ToLower(strings.TrimSpace(domain))
	if domain == "" {
		return "", fmt.Errorf("empty ktalk domain")
	}
	profile, err := NewBrowserProfile()
	if err != nil {
		return "", err
	}
	client := newPortHopHTTPClient(profile, cfg)

	// 1. POST /api/authorize/session
	authBody, _ := json.Marshal(map[string]any{
		"name":            profile.DisplayName,
		"anonymousSecret": randomHex(8),
		"consentOnCreate": true,
	})
	authURL := fmt.Sprintf("https://%s/api/authorize/session", domain)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, authURL, bytes.NewReader(authBody))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	profile.ApplyHTTPHeaders(req, true)

	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("authorize/session: %w", err)
	}
	rawAuth, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("authorize/session HTTP %d: %s", resp.StatusCode, string(rawAuth))
	}
	var authResp struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(rawAuth, &authResp); err != nil || authResp.Token == "" {
		return "", fmt.Errorf("authorize/session invalid json")
	}

	// 2. Create/open room with lowercase alphanumeric name (Ktalk rejects uppercase)
	candidate := strings.ToLower(randomHex(6))
	roomURL := fmt.Sprintf("https://%s/api/rooms/%s", domain, candidate)
	req3, err := http.NewRequestWithContext(ctx, http.MethodGet, roomURL, nil)
	if err != nil {
		return "", err
	}
	req3.Header.Set("Authorization", "Session "+authResp.Token)
	profile.ApplyHTTPHeaders(req3, true)
	resp3, err := client.Do(req3)
	if err != nil {
		return "", fmt.Errorf("GET %s -> err: %w", roomURL, err)
	}
	raw3, _ := io.ReadAll(io.LimitReader(resp3.Body, 64*1024))
	resp3.Body.Close()
	if resp3.StatusCode >= 200 && resp3.StatusCode < 300 {
		var rr struct {
			ConferenceID string `json:"conferenceId"`
		}
		if json.Unmarshal(raw3, &rr) == nil && rr.ConferenceID != "" {
			return fmt.Sprintf("wrtc://%s/%s", domain, candidate), nil
		}
	}
	return "", fmt.Errorf("GET %s -> HTTP %d: %s", roomURL, resp3.StatusCode, strings.TrimSpace(string(raw3)))
}

func bootstrapStandardJitsi(
	ctx context.Context,
	client *http.Client,
	profile *BrowserProfile,
	target config.RoomTarget,
	resolvedIPs []string,
) (*RoomBootstrapInfo, error) {
	confID := strings.ToLower(strings.TrimSpace(target.RoomName))
	if confID == "" {
		return nil, fmt.Errorf("jitsi: empty room name")
	}

	// Pre-flight GET to collect load-balancer cookies (e.g. session-cookie)
	preURL := fmt.Sprintf("https://%s/xmpp-websocket?room=%s", target.Domain, url.QueryEscape(confID))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, preURL, nil)
	if err == nil {
		profile.ApplyHTTPHeaders(req, false)
		if resp, err := client.Do(req); err == nil {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
			resp.Body.Close()
		}
	}

	wssURL := fmt.Sprintf("wss://%s/xmpp-websocket?room=%s", target.Domain, url.QueryEscape(confID))
	return &RoomBootstrapInfo{
		Kind:                ProviderStandardJitsi,
		Domain:              target.Domain,
		RoomShortName:       target.RoomName,
		ConferenceID:        confID,
		PrimaryWssURL:       wssURL,
		FallbackWssURL:      wssURL,
		PreAllocateBeforeMC: true,
		Profile:             profile,
		ResolvedIPs:         resolvedIPs,
	}, nil
}
