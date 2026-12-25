package tunnel

import (
	"encoding/binary"
	"log"
	"strings"
	"sync/atomic"
)

var adBlockDomains = map[string]struct{}{
	"doubleclick.net":          {},
	"googlesyndication.com":    {},
	"googleadservices.com":     {},
	"adservice.google.com":     {},
	"pagead2.googlesyndication.com": {},
	"tpc.googlesyndication.com":     {},
	"google-analytics.com":     {},
	"googletagmanager.com":     {},
	"app-measurement.com":      {},
	"firebase-settings.crashlytics.com": {},
	"crashlytics.com":          {},
	"ads.yandex.ru":            {},
	"an.yandex.ru":             {},
	"mc.yandex.ru":             {},
	"yabs.yandex.ru":           {},
	"bs.yandex.ru":             {},
	"awaps.yandex.net":         {},
	"adfox.ru":                 {},
	"ads.vk.com":               {},
	"ad.mail.ru":               {},
	"r.mail.ru":                {},
	"rs.mail.ru":               {},
	"top-fwz1.mail.ru":         {},
	"target.my.com":            {},
	"adriver.ru":               {},
	"adhigh.net":               {},
	"mgid.com":                 {},
	"begun.ru":                 {},
	"smi2.ru":                  {},
	"lentainform.com":          {},
	"directadvert.ru":          {},
	"marketgid.com":            {},
	"adjust.com":               {},
	"app.adjust.com":           {},
	"appsflyer.com":            {},
	"branch.io":                {},
	"app.link":                 {},
	"amplitude.com":            {},
	"mixpanel.com":             {},
	"segment.io":               {},
	"segment.com":              {},
	"criteo.com":               {},
	"criteo.net":               {},
	"taboola.com":              {},
	"outbrain.com":             {},
	"pubmatic.com":             {},
	"rubiconproject.com":       {},
	"openx.net":                {},
	"adnxs.com":                {},
	"moatads.com":              {},
	"scorecardresearch.com":    {},
	"quantserve.com":           {},
	"casalemedia.com":          {},
	"bidswitch.net":            {},
	"smartadserver.com":        {},
	"mediavine.com":            {},
	"adroll.com":               {},
	"amazon-adsystem.com":      {},
	"aax.amazon-adsystem.com":  {},
	"bat.bing.com":             {},
	"ads.tiktok.com":           {},
	"analytics.tiktok.com":     {},
	"ads-api.twitter.com":      {},
	"ads.twitter.com":          {},
	"an.facebook.com":          {},
	"pixel.facebook.com":       {},
	"unityads.unity3d.com":     {},
	"applovin.com":             {},
	"vungle.com":               {},
	"ironsrc.com":              {},
	"is.com":                   {},
	"chartboost.com":           {},
	"inmobi.com":               {},
	"adcolony.com":             {},
	"startappservice.com":      {},
	"flurry.com":               {},
	"hotjar.com":               {},
	"bugsnag.com":              {},
	"sentry.io":                {},
	"newrelic.com":             {},
	"demdex.net":               {},
	"omtrdc.net":               {},
	"krxd.net":                 {},
	"bluekai.com":              {},
	"mathtag.com":              {},
	"turn.com":                 {},
	"tapad.com":                {},
	"pubnative.net":            {},
	"smaato.net":               {},
	"inner-active.mobi":        {},
	"digitalturbine.com":       {},
	"chartbeat.com":            {},
	"parsely.com":              {},
	"onesignal.com":            {},
	"braze.com":                {},
	"leanplum.com":             {},
	"clevertap.com":            {},
	"mopub.com":                {},
	"fyber.com":                {},
	"betweendigital.com":       {},
	"rtbhouse.com":             {},
	"zemanta.com":              {},
	"revcontent.com":           {},
	"teads.tv":                 {},
	"spotxchange.com":          {},
	"33across.com":             {},
	"sharethrough.com":         {},
	"triplelift.com":           {},
	"indexexchange.com":        {},
	"sovrn.com":                {},
	"yieldmo.com":              {},
	"exponential.com":          {},
	"serving-sys.com":          {},
	"sizmek.com":               {},
	"flashtalking.com":         {},
	"innovid.com":              {},
	"eyeota.net":               {},
	"exelator.com":             {},
	"adsafeprotected.com":      {},
	"doubleverify.com":         {},
	"integralads.com":          {},
	"mxpnl.com":                {},
	"heapanalytics.com":        {},
	"fullstory.com":            {},
	"logrocket.com":            {},
	"mouseflow.com":            {},
	"crazyegg.com":             {},
	"optimizely.com":           {},
	"datadoghq.com":            {},
	"datadoghq-browser-agent.com": {},
	"bugfender.com":            {},
	"yandexadexchange.net":     {},
	"admitad.com":              {},
	"epn.bz":                   {},
	"propellerads.com":         {},
	"popads.net":               {},
	"popcash.net":              {},
	"juicyads.com":             {},
	"exoclick.com":             {},
	"trafficjunky.net":         {},
	"adsterra.com":             {},
	"hilltopads.net":           {},
}

var adBlockPrefixes = []string{
	"ads.",
	"ad.",
	"adservice.",
	"adserver.",
	"adsystem.",
	"analytics.",
	"telemetry.",
	"tracking.",
	"tracker.",
	"metrics.",
	"pixel.",
	"banner.",
	"banners.",
	"click.",
	"stat.",
}

func isAdDomain(domain string) bool {
	d := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(domain), "."))
	if d == "" {
		return false
	}
	for _, p := range adBlockPrefixes {
		if strings.HasPrefix(d, p) {
			return true
		}
	}
	cur := d
	for {
		if _, ok := adBlockDomains[cur]; ok {
			return true
		}
		idx := strings.IndexByte(cur, '.')
		if idx < 0 || idx+1 >= len(cur) {
			break
		}
		cur = cur[idx+1:]
	}
	return false
}

func parseDNSQueryNameAndType(dns []byte) (string, uint16, int, bool) {
	if len(dns) < 12 {
		return "", 0, 0, false
	}
	flags := binary.BigEndian.Uint16(dns[2:4])
	if flags&0x8000 != 0 { // not a query
		return "", 0, 0, false
	}
	qdCount := binary.BigEndian.Uint16(dns[4:6])
	if qdCount == 0 {
		return "", 0, 0, false
	}
	off := 12
	var labels []string
	for off < len(dns) {
		l := int(dns[off])
		if l == 0 {
			off++
			break
		}
		if l > 63 || off+1+l > len(dns) {
			return "", 0, 0, false
		}
		labels = append(labels, string(dns[off+1:off+1+l]))
		off += 1 + l
	}
	if len(labels) == 0 || off+4 > len(dns) {
		return "", 0, 0, false
	}
	qtype := binary.BigEndian.Uint16(dns[off : off+2])
	qend := off + 4
	return strings.Join(labels, "."), qtype, qend, true
}

func buildBlockedDNSReply(reqPkt []byte) ([]byte, string, bool) {
	if len(reqPkt) < 28 || reqPkt[0]>>4 != 4 || reqPkt[9] != 17 {
		return nil, "", false
	}
	ihl := int(reqPkt[0]&0x0F) * 4
	if ihl < 20 || len(reqPkt) < ihl+8 {
		return nil, "", false
	}
	dstPort := binary.BigEndian.Uint16(reqPkt[ihl+2 : ihl+4])
	if dstPort != 53 {
		return nil, "", false
	}
	dnsReq := reqPkt[ihl+8:]
	qname, qtype, qend, ok := parseDNSQueryNameAndType(dnsReq)
	if !ok || !isAdDomain(qname) {
		return nil, "", false
	}

	var dnsResp []byte
	if qtype == 1 { // A -> 0.0.0.0 (TTL=60)
		dnsResp = make([]byte, qend+16)
		copy(dnsResp, dnsReq[:qend])
		binary.BigEndian.PutUint16(dnsResp[2:4], 0x8180) // QR=1, RD=1, RA=1, NOERROR
		binary.BigEndian.PutUint16(dnsResp[4:6], 1)      // QDCOUNT=1
		binary.BigEndian.PutUint16(dnsResp[6:8], 1)      // ANCOUNT=1
		binary.BigEndian.PutUint16(dnsResp[8:10], 0)
		binary.BigEndian.PutUint16(dnsResp[10:12], 0)
		ans := dnsResp[qend:]
		binary.BigEndian.PutUint16(ans[0:2], 0xC00C) // pointer to question name
		binary.BigEndian.PutUint16(ans[2:4], 1)      // TYPE=A
		binary.BigEndian.PutUint16(ans[4:6], 1)      // CLASS=IN
		binary.BigEndian.PutUint32(ans[6:10], 60)    // TTL=60s
		binary.BigEndian.PutUint16(ans[10:12], 4)    // RDLENGTH=4
		// ans[12:16] = 0.0.0.0
	} else { // AAAA/other -> NXDOMAIN (empty answer)
		dnsResp = make([]byte, qend)
		copy(dnsResp, dnsReq[:qend])
		binary.BigEndian.PutUint16(dnsResp[2:4], 0x8183) // QR=1, RD=1, RA=1, NXDOMAIN
		binary.BigEndian.PutUint16(dnsResp[4:6], 1)
		binary.BigEndian.PutUint16(dnsResp[6:8], 0)
		binary.BigEndian.PutUint16(dnsResp[8:10], 0)
		binary.BigEndian.PutUint16(dnsResp[10:12], 0)
	}

	srcPort := binary.BigEndian.Uint16(reqPkt[ihl : ihl+2])
	udpLen := 8 + len(dnsResp)
	pkt := make([]byte, 20+udpLen)
	pkt[0] = 0x45
	binary.BigEndian.PutUint16(pkt[2:4], uint16(len(pkt)))
	binary.BigEndian.PutUint16(pkt[4:6], binary.BigEndian.Uint16(reqPkt[4:6])^0x1234)
	binary.BigEndian.PutUint16(pkt[6:8], 0x4000)
	pkt[8] = 64
	pkt[9] = 17
	copy(pkt[12:16], reqPkt[16:20]) // swap src/dst IP
	copy(pkt[16:20], reqPkt[12:16])
	binary.BigEndian.PutUint16(pkt[10:12], ipChecksum(pkt[:20]))

	binary.BigEndian.PutUint16(pkt[20:22], dstPort)
	binary.BigEndian.PutUint16(pkt[22:24], srcPort)
	binary.BigEndian.PutUint16(pkt[24:26], uint16(udpLen))
	copy(pkt[28:], dnsResp)
	cs := transportChecksum(pkt[12:16], pkt[16:20], 17, pkt[20:])
	if cs == 0 {
		cs = 0xFFFF
	}
	binary.BigEndian.PutUint16(pkt[26:28], cs)
	return pkt, qname, true
}

type adBlockTunIO struct {
	base    TunIO
	blocked atomic.Int64
}

// WrapAdBlockTunIO intercepts outgoing DNS queries on the TUN interface and
// locally blocks known ad/tracker domains without altering upstream DNS servers.
func WrapAdBlockTunIO(base TunIO) TunIO {
	return &adBlockTunIO{base: base}
}

func (a *adBlockTunIO) ReadPacket(buf []byte) (int, error) {
	for {
		n, err := a.base.ReadPacket(buf)
		if err != nil {
			return n, err
		}
		if reply, qname, ok := buildBlockedDNSReply(buf[:n]); ok {
			_ = a.base.WritePacket(reply)
			cnt := a.blocked.Add(1)
			if cnt == 1 || cnt%25 == 0 {
				log.Printf("[ADBLOCK] Заблокировано DNS-запросов: %d (последний: %s)", cnt, qname)
			}
			continue
		}
		return n, nil
	}
}

func (a *adBlockTunIO) WritePacket(pkt []byte) error {
	return a.base.WritePacket(pkt)
}

func (a *adBlockTunIO) Close() error {
	return a.base.Close()
}
