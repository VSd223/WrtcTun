package tunnel

import (
	"encoding/binary"
	"net"
	"testing"
)

func TestIsAdDomain(t *testing.T) {
	blocked := []string{
		"pagead2.googlesyndication.com",
		"an.yandex.ru",
		"ads.example.org",
		"telemetry.app.com",
		"doubleclick.net",
	}
	for _, d := range blocked {
		if !isAdDomain(d) {
			t.Fatalf("expected %q to be blocked", d)
		}
	}

	allowed := []string{
		"www.google.com",
		"youtube.com",
		"yandex.ru",
		"vk.com",
		"github.com",
	}
	for _, d := range allowed {
		if isAdDomain(d) {
			t.Fatalf("expected %q to be allowed", d)
		}
	}
}

func TestBuildBlockedDNSReply(t *testing.T) {
	dnsQ := buildDNSQueryA(0x1337, "ads.yandex.ru")
	req := buildUDPPacket(net.IPv4(172, 112, 224, 10), net.IPv4(77, 88, 8, 8), 51234, 53, dnsQ)

	reply, qname, ok := buildBlockedDNSReply(req)
	if !ok {
		t.Fatal("expected ads.yandex.ru DNS query to be intercepted")
	}
	if qname != "ads.yandex.ru" {
		t.Fatalf("qname = %q, want ads.yandex.ru", qname)
	}
	if len(reply) < 28+12 {
		t.Fatalf("reply too short: %d", len(reply))
	}
	// Verify swapped src/dst IP and DNS answer 0.0.0.0
	if !net.IP(reply[12:16]).Equal(net.IPv4(77, 88, 8, 8)) {
		t.Fatalf("unexpected src IP: %v", net.IP(reply[12:16]))
	}
	if binary.BigEndian.Uint16(reply[20:22]) != 53 || binary.BigEndian.Uint16(reply[22:24]) != 51234 {
		t.Fatalf("unexpected ports in reply")
	}
	gotIP := parseDNSResponseA(reply[28:], 0x1337)
	if !gotIP.Equal(net.IPv4(0, 0, 0, 0)) {
		t.Fatalf("blocked DNS IP = %v, want 0.0.0.0", gotIP)
	}
}
