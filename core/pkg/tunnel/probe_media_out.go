package tunnel

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"wrtctun/pkg/config"
	"wrtctun/pkg/providers"
)

// ProbeMediaOut inspects a room/domain for external media egress capabilities:
// RTMP/Jibri live streaming, SIP/Jigasi dial-out, and WHIP endpoints.
func ProbeMediaOut(ctx context.Context, rawRoomURL string, cfg config.WrtcConfig) (string, error) {
	t0 := time.Now()
	target, err := config.ParseRoomURL(rawRoomURL)
	if err != nil {
		return "", err
	}

	prof, _ := providers.NewBrowserProfile()
	ua := prof.UserAgent
	if ua == "" {
		ua = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/131.0.0.0 Safari/537.36"
	}
	httpClient := &http.Client{
		Timeout: 6 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: cfg.InsecureTLS},
		},
	}

	fetchText := func(u string) (int, string, error) {
		req, rErr := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if rErr != nil {
			return 0, "", rErr
		}
		req.Header.Set("User-Agent", ua)
		resp, dErr := httpClient.Do(req)
		if dErr != nil {
			return 0, "", dErr
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
		return resp.StatusCode, string(b), nil
	}

	boot, bootErr := providers.BootstrapRoom(ctx, target, cfg)
	kind := "unknown"
	if bootErr == nil && boot != nil {
		kind = string(boot.Kind)
	}

	// 1. Inspect Jitsi/Ktalk config.js for liveStreaming (RTMP/Jibri) and SIP/Jigasi flags.
	cfgStatus, cfgBody, cfgErr := fetchText(fmt.Sprintf("https://%s/config.js", target.Domain))
	rtmpFlag := "Не обнаружено"
	sipFlag := "Не обнаружено"
	recFlag := "Нет"

	if cfgErr == nil && cfgStatus == 200 && len(cfgBody) > 0 {
		if matchJSBool(cfgBody, "liveStreamingEnabled") || matchJSObjectEnabled(cfgBody, "liveStreaming") {
			rtmpFlag = "Включено в config.js (Jibri/RTMP)"
		} else if strings.Contains(cfgBody, "liveStreaming") {
			rtmpFlag = "Упоминается в config.js (отключено/ограничено)"
		}
		if matchJSBool(cfgBody, "fileRecordingsEnabled") {
			recFlag = "Да (Jibri)"
		}
		if matchJSBool(cfgBody, "sipGatewayEnabled") ||
			hasNonEmptyJSString(cfgBody, "dialOutAuthUrl") ||
			hasNonEmptyJSString(cfgBody, "dialOutCodesUrl") {
			sipFlag = "Включено в config.js (Jigasi/SIP)"
		}
	} else if boot != nil && boot.Kind == providers.ProviderDion {
		rtmpFlag = "Требует проверки через API DION (не Jitsi)"
		sipFlag = "Только корпоративный шлюз DION"
	}

	// 2. Check common WHIP egress endpoint (/whip).
	whipStatus := "Нет"
	whipReq, wErr := http.NewRequestWithContext(ctx, http.MethodOptions, fmt.Sprintf("https://%s/whip", target.Domain), nil)
	if wErr == nil {
		whipReq.Header.Set("User-Agent", ua)
		if wResp, doErr := httpClient.Do(whipReq); doErr == nil {
			_ = wResp.Body.Close()
			if wResp.StatusCode == 200 || wResp.StatusCode == 204 || wResp.StatusCode == 401 || wResp.StatusCode == 405 {
				whipStatus = fmt.Sprintf("Отвечает (HTTP %d)", wResp.StatusCode)
			}
		}
	}

	ms := time.Since(t0).Milliseconds()
	if bootErr != nil && cfgErr != nil {
		return "", fmt.Errorf("%s: %v", target.Domain, bootErr)
	}

	var b strings.Builder
	fmt.Fprintf(&b, "✓ %s (%s) • %dms\n", target.Domain, kind, ms)
	fmt.Fprintf(&b, "  RTMP / Jibri (трансляция): %s\n", rtmpFlag)
	fmt.Fprintf(&b, "  SIP / Jigasi (исх. звонок): %s\n", sipFlag)
	fmt.Fprintf(&b, "  Запись (Jibri): %s\n", recFlag)
	fmt.Fprintf(&b, "  WHIP endpoint (/whip): %s", whipStatus)
	return b.String(), nil
}

func matchJSBool(src, key string) bool {
	re := regexp.MustCompile(`(?m)\b` + regexp.QuoteMeta(key) + `\s*:\s*true\b`)
	return re.MatchString(src)
}

func matchJSObjectEnabled(src, key string) bool {
	re := regexp.MustCompile(`(?s)\b` + regexp.QuoteMeta(key) + `\s*:\s*\{[^}]*\benabled\s*:\s*true\b`)
	return re.MatchString(src)
}

func hasNonEmptyJSString(src, key string) bool {
	re := regexp.MustCompile(`\b` + regexp.QuoteMeta(key) + `\s*:\s*['"]([^'"]+)['"]`)
	return re.MatchString(src)
}
