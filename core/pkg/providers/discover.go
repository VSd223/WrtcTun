package providers

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"wrtctun/pkg/config"
)

var defaultKtalkCandidates = []string{
	"n4h2vol5.ktalk.ru",
	"talk.ktalk.ru",
	"meet.ktalk.ru",
	"demo.ktalk.ru",
	"open.ktalk.ru",
	"free.ktalk.ru",
	"edu.ktalk.ru",
	"school.ktalk.ru",
	"study.ktalk.ru",
	"class.ktalk.ru",
	"dev.ktalk.ru",
	"test.ktalk.ru",
	"app.ktalk.ru",
	"web.ktalk.ru",
	"conf.ktalk.ru",
	"call.ktalk.ru",
	"room.ktalk.ru",
	"club.ktalk.ru",
	"team.ktalk.ru",
	"work.ktalk.ru",
	"office.ktalk.ru",
	"pro.ktalk.ru",
	"start.ktalk.ru",
	"online.ktalk.ru",
	"video.ktalk.ru",
	"live.ktalk.ru",
	"guest.ktalk.ru",
	"public.ktalk.ru",
	"kontur.ktalk.ru",
	"hub.ktalk.ru",
	"uni.ktalk.ru",
	"college.ktalk.ru",
	"academy.ktalk.ru",
	"course.ktalk.ru",
	"learn.ktalk.ru",
	"student.ktalk.ru",
	"teacher.ktalk.ru",
	"tech.ktalk.ru",
	"it.ktalk.ru",
	"soft.ktalk.ru",
	"cloud.ktalk.ru",
	"lab.ktalk.ru",
	"digital.ktalk.ru",
	"media.ktalk.ru",
	"studio.ktalk.ru",
	"stream.ktalk.ru",
	"voice.ktalk.ru",
	"chat.ktalk.ru",
	"forum.ktalk.ru",
	"community.ktalk.ru",
	"group.ktalk.ru",
	"corp.ktalk.ru",
	"biz.ktalk.ru",
	"company.ktalk.ru",
	"service.ktalk.ru",
	"support.ktalk.ru",
	"help.ktalk.ru",
	"info.ktalk.ru",
	"news.ktalk.ru",
	"event.ktalk.ru",
	"events.ktalk.ru",
	"webinar.ktalk.ru",
	"seminar.ktalk.ru",
	"stage.ktalk.ru",
	"beta.ktalk.ru",
	"alpha.ktalk.ru",
	"sandbox.ktalk.ru",
	"space.ktalk.ru",
	"zone.ktalk.ru",
	"center.ktalk.ru",
	"plus.ktalk.ru",
	"vip.ktalk.ru",
	"top.ktalk.ru",
	"best.ktalk.ru",
	"main.ktalk.ru",
	"home.ktalk.ru",
	"my.ktalk.ru",
	"our.ktalk.ru",
	"ru.ktalk.ru",
	"rus.ktalk.ru",
	"msk.ktalk.ru",
	"spb.ktalk.ru",
	"ekb.ktalk.ru",
	"nsk.ktalk.ru",
	"kzn.ktalk.ru",
	"sochi.ktalk.ru",
	"ural.ktalk.ru",
	"siberia.ktalk.ru",
	"game.ktalk.ru",
	"games.ktalk.ru",
	"sport.ktalk.ru",
	"art.ktalk.ru",
	"music.ktalk.ru",
	"book.ktalk.ru",
	"shop.ktalk.ru",
	"market.ktalk.ru",
	"store.ktalk.ru",
	"sales.ktalk.ru",
	"hr.ktalk.ru",
	"med.ktalk.ru",
}

func fetchCrtShKtalkDomains(ctx context.Context) []string {
	cCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(cCtx, http.MethodGet, "https://crt.sh/?q=%25.ktalk.ru&output=json", nil)
	if err != nil {
		return nil
	}
	req.Header.Set("User-Agent", "Mozilla/5.0")
	resp, err := (&http.Client{Timeout: 6 * time.Second}).Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1024*1024))
	if err != nil {
		return nil
	}
	var entries []struct {
		NameValue string `json:"name_value"`
	}
	if err := json.Unmarshal(raw, &entries); err != nil {
		return nil
	}
	seen := make(map[string]struct{})
	var out []string
	for _, e := range entries {
		for _, line := range strings.Split(e.NameValue, "\n") {
			d := strings.ToLower(strings.TrimSpace(line))
			if d == "" || strings.HasPrefix(d, "*.") || !strings.HasSuffix(d, ".ktalk.ru") {
				continue
			}
			// Skip deep internal sub-subdomains (e.g. a.b.ktalk.ru)
			prefix := strings.TrimSuffix(d, ".ktalk.ru")
			if prefix == "" || strings.Contains(prefix, ".") {
				continue
			}
			if _, ok := seen[d]; !ok {
				seen[d] = struct{}{}
				out = append(out, d)
				if len(out) >= 200 {
					return out
				}
			}
		}
	}
	return out
}

// DiscoverKtalkDomains collects candidate *.ktalk.ru subdomains (user list + crt.sh + built-in)
// and concurrently probes which ones allow anonymous room creation (CreateKonturTalkRoom).
func DiscoverKtalkDomains(
	ctx context.Context,
	extraDomains []string,
	cfg config.WrtcConfig,
	onFound func(domain, roomURL string, ms int64),
	onProgress func(checked, total int),
) int {
	seen := make(map[string]struct{})
	var candidates []string
	addCand := func(raw string) {
		d := strings.ToLower(strings.TrimSpace(raw))
		d = strings.TrimPrefix(d, "https://")
		d = strings.TrimPrefix(d, "http://")
		d = strings.TrimPrefix(d, "wrtc://")
		if idx := strings.IndexByte(d, '/'); idx >= 0 {
			d = d[:idx]
		}
		if d == "" {
			return
		}
		if !strings.Contains(d, ".") {
			d += ".ktalk.ru"
		}
		if _, ok := seen[d]; !ok {
			seen[d] = struct{}{}
			candidates = append(candidates, d)
		}
	}

	for _, e := range extraDomains {
		addCand(e)
	}
	for _, d := range defaultKtalkCandidates {
		addCand(d)
	}
	for _, d := range fetchCrtShKtalkDomains(ctx) {
		addCand(d)
	}

	total := len(candidates)
	if total == 0 {
		return 0
	}
	if onProgress != nil {
		onProgress(0, total)
	}

	ch := make(chan string, total)
	for _, d := range candidates {
		ch <- d
	}
	close(ch)

	var checked atomic.Int32
	var foundCount atomic.Int32
	var cbMu sync.Mutex
	var wg sync.WaitGroup
	workers := 16
	if total < workers {
		workers = total
	}
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for d := range ch {
				if ctx.Err() != nil {
					return
				}
				t0 := time.Now()
				pCtx, cancel := context.WithTimeout(ctx, 4500*time.Millisecond)
				var roomURL string
				var err error
				if DetectProvider(d) == ProviderStandardJitsi {
					roomURL, err = checkJitsiDomain(pCtx, d, cfg)
				} else {
					roomURL, err = CreateKonturTalkRoom(pCtx, d, cfg)
				}
				cancel()
				ms := time.Since(t0).Milliseconds()
				if err == nil && roomURL != "" {
					foundCount.Add(1)
					if onFound != nil {
						cbMu.Lock()
						onFound(d, roomURL, ms)
						cbMu.Unlock()
					}
				}
				cur := int(checked.Add(1))
				if onProgress != nil {
					cbMu.Lock()
					onProgress(cur, total)
					cbMu.Unlock()
				}
			}
		}()
	}
	wg.Wait()
	return int(foundCount.Load())
}

func checkJitsiDomain(ctx context.Context, domain string, cfg config.WrtcConfig) (string, error) {
	profile, err := NewBrowserProfile()
	if err != nil {
		return "", err
	}
	client := newPortHopHTTPClient(profile, cfg)
	for _, scheme := range []string{"https", "http"} {
		u := fmt.Sprintf("%s://%s/config.js", scheme, domain)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			continue
		}
		profile.ApplyHTTPHeaders(req, false)
		resp, err := client.Do(req)
		if err != nil {
			continue
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 16*1024))
		resp.Body.Close()
		if resp.StatusCode >= 200 && resp.StatusCode < 300 &&
			(strings.Contains(string(body), "config") || strings.Contains(string(body), "hosts")) {
			return fmt.Sprintf("wrtc://%s/%s", domain, strings.ToLower(randomHex(6))), nil
		}
	}
	return "", fmt.Errorf("jitsi config.js not reachable on %s", domain)
}
