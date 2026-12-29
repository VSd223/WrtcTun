package providers

import (
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"math/rand"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"wrtctun/pkg/config"
)

type BoshTurnService struct {
	Type      string
	Host      string
	Port      int
	Transport string
	Username  string
	Password  string
	TTL       int
}

var (
	reConfigDomain = regexp.MustCompile(`(?m)domain\s*[:=]\s*['"]([^'"]+)['"]`)
	reConfigAnon   = regexp.MustCompile(`(?m)anonymousdomain\s*[:=]\s*['"]([^'"]+)['"]`)
	reConfigBosh   = regexp.MustCompile(`(?m)bosh\s*:\s*['"]([^'"]+)['"]`)
)

func fetchJitsiBoshConfig(ctx context.Context, client *http.Client, domain string, profile *BrowserProfile) (mainDom, anonDom, boshPath string) {
	mainDom = domain
	anonDom = "guest." + domain
	boshPath = "/http-bind"

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("https://%s/config.js", domain), nil)
	if err != nil {
		return
	}
	if profile != nil {
		profile.ApplyHTTPHeaders(req, false)
	}
	resp, err := client.Do(req)
	if err != nil {
		return
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
	s := string(raw)
	if m := reConfigDomain.FindStringSubmatch(s); len(m) == 2 && m[1] != "" {
		mainDom = m[1]
	}
	if m := reConfigAnon.FindStringSubmatch(s); len(m) == 2 && m[1] != "" {
		anonDom = m[1]
	}
	if m := reConfigBosh.FindStringSubmatch(s); len(m) == 2 && m[1] != "" {
		boshPath = m[1]
	}
	return
}

// FetchBoshTurnServers connects anonymously via XMPP BOSH (anonymousdomain) and queries
// urn:xmpp:extdisco:2 against the main Jitsi domain to obtain TURN credentials.
func FetchBoshTurnServers(ctx context.Context, domain, room string, cfg config.WrtcConfig) ([]BoshTurnService, error) {
	profile, err := NewBrowserProfile()
	if err != nil {
		return nil, err
	}
	client := newPortHopHTTPClient(profile, cfg)
	if room == "" {
		room = fmt.Sprintf("room%d", 10000+rand.Intn(89999))
	}

	mainDom, anonDom, boshPath := fetchJitsiBoshConfig(ctx, client, domain, profile)
	if strings.HasPrefix(boshPath, "//") {
		boshPath = "https:" + boshPath
	}
	if !strings.Contains(strings.ToLower(boshPath), "http-bind") {
		boshPath = "/http-bind"
	}
	boshURL := boshPath
	if !strings.HasPrefix(boshURL, "http") {
		if !strings.HasPrefix(boshURL, "/") {
			boshURL = "/" + boshURL
		}
		boshURL = fmt.Sprintf("https://%s%s", domain, boshURL)
	}
	if strings.Contains(boshURL, "?") {
		boshURL += "&room=" + url.QueryEscape(room)
	} else {
		boshURL += "?room=" + url.QueryEscape(room)
	}

	rid := uint64(1000000000 + rand.Int63n(900000000))
	postBosh := func(xmlBody string) ([]byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, boshURL, strings.NewReader(xmlBody))
		if err != nil {
			return nil, err
		}
		if profile != nil {
			profile.ApplyHTTPHeaders(req, false)
		}
		req.Header.Set("Content-Type", "text/xml; charset=utf-8")
		resp, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
		if err != nil {
			return nil, err
		}
		if resp.StatusCode >= 400 {
			return nil, fmt.Errorf("bosh HTTP %d", resp.StatusCode)
		}
		return b, nil
	}

	// 1. Open BOSH session on anonymousdomain (fallback to mainDom if guest.* is rejected)
	openBosh := func(toDom string) (string, error) {
		initXML := fmt.Sprintf(
			`<body content='text/xml; charset=utf-8' hold='1' rid='%d' to='%s' ver='1.6' wait='15' ack='1' xml:lang='en' xmlns='http://jabber.org/protocol/httpbind' xmlns:xmpp='urn:xmpp:xbosh' xmpp:version='1.0'/>`,
			rid, toDom,
		)
		raw1, err := postBosh(initXML)
		if err != nil {
			return "", fmt.Errorf("bosh init: %w", err)
		}
		var body1 struct {
			SID string `xml:"sid,attr"`
		}
		if err := xml.Unmarshal(raw1, &body1); err != nil || body1.SID == "" {
			return "", fmt.Errorf("bosh init: missing sid")
		}
		return body1.SID, nil
	}
	var sid string
	for _, cand := range []string{anonDom, mainDom, "guest.meet.jitsi", "meet.jitsi"} {
		if cand == "" {
			continue
		}
		rid++
		sid, err = openBosh(cand)
		if err == nil {
			anonDom = cand
			break
		}
	}
	if err != nil {
		return nil, err
	}

	// 2. SASL ANONYMOUS
	rid++
	authXML := fmt.Sprintf(
		`<body rid='%d' sid='%s' xmlns='http://jabber.org/protocol/httpbind'><auth xmlns='urn:ietf:params:xml:ns:xmpp-sasl' mechanism='ANONYMOUS'/></body>`,
		rid, sid,
	)
	raw2, err := postBosh(authXML)
	if err != nil {
		return nil, fmt.Errorf("bosh sasl: %w", err)
	}
	if !bytes.Contains(raw2, []byte("<success")) {
		return nil, fmt.Errorf("bosh sasl failed: %s", string(raw2))
	}

	// 3. XMPP restart on anonymousdomain
	rid++
	restartXML := fmt.Sprintf(
		`<body rid='%d' sid='%s' to='%s' xml:lang='en' xmpp:restart='true' xmlns='http://jabber.org/protocol/httpbind' xmlns:xmpp='urn:xmpp:xbosh'/>`,
		rid, sid, anonDom,
	)
	if _, err := postBosh(restartXML); err != nil {
		return nil, fmt.Errorf("bosh restart: %w", err)
	}

	// 4. Resource bind
	rid++
	bindXML := fmt.Sprintf(
		`<body rid='%d' sid='%s' xmlns='http://jabber.org/protocol/httpbind'><iq id='_bind_auth_2' type='set' xmlns='jabber:client'><bind xmlns='urn:ietf:params:xml:ns:xmpp-bind'/></iq></body>`,
		rid, sid,
	)
	raw4, err := postBosh(bindXML)
	if err != nil {
		return nil, fmt.Errorf("bosh bind: %w", err)
	}
	if !bytes.Contains(raw4, []byte("<jid")) {
		return nil, fmt.Errorf("bosh bind failed")
	}

	// 5. Query extdisco:2 against MAIN domain (not guest.*)
	rid++
	discoXML := fmt.Sprintf(
		`<body rid='%d' sid='%s' xmlns='http://jabber.org/protocol/httpbind'><iq type='get' to='%s' id='e1' xmlns='jabber:client'><services xmlns='urn:xmpp:extdisco:2'/></iq></body>`,
		rid, sid, mainDom,
	)
	raw5, err := postBosh(discoXML)
	if err != nil {
		return nil, fmt.Errorf("bosh extdisco: %w", err)
	}

	var parsed struct {
		IQ struct {
			Services struct {
				Items []struct {
					Type      string `xml:"type,attr"`
					Host      string `xml:"host,attr"`
					Port      string `xml:"port,attr"`
					Transport string `xml:"transport,attr"`
					Username  string `xml:"username,attr"`
					Password  string `xml:"password,attr"`
					TTL       string `xml:"ttl,attr"`
				} `xml:"service"`
			} `xml:"services"`
		} `xml:"iq"`
	}
	if err := xml.Unmarshal(raw5, &parsed); err != nil {
		return nil, fmt.Errorf("bosh extdisco xml: %w", err)
	}

	var out []BoshTurnService
	isPrivateHost := func(h string) bool {
		ip := net.ParseIP(strings.TrimSpace(h))
		return ip != nil && (ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast())
	}
	for _, it := range parsed.IQ.Services.Items {
		if it.Host == "" || it.Username == "" || isPrivateHost(it.Host) {
			continue
		}
		port, _ := strconv.Atoi(it.Port)
		if port <= 0 {
			if strings.EqualFold(it.Type, "turns") {
				port = 5349
			} else {
				port = 3478
			}
		}
		ttl, _ := strconv.Atoi(it.TTL)
		out = append(out, BoshTurnService{
			Type:      strings.ToLower(it.Type),
			Host:      it.Host,
			Port:      port,
			Transport: strings.ToLower(it.Transport),
			Username:  it.Username,
			Password:  it.Password,
			TTL:       ttl,
		})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("bosh extdisco: no TURN services returned by %s", mainDom)
	}
	return out, nil
}

// ProbeBoshTurn is a quick helper with a bounded timeout.
func ProbeBoshTurn(domain string, cfg config.WrtcConfig) ([]BoshTurnService, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	return FetchBoshTurnServers(ctx, domain, "", cfg)
}
