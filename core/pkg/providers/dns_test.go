package providers

import (
	"context"
	"net"
	"testing"
	"time"
)

func TestYandexDoTResolver(t *testing.T) {
	SetupDefaultResolver()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, "meet.ffmuc.net")
	if err != nil {
		t.Fatalf("LookupIPAddr failed: %v", err)
	}
	if len(ips) == 0 {
		t.Fatalf("expected at least 1 IP for meet.ffmuc.net")
	}
	t.Logf("Resolved meet.ffmuc.net via Yandex DoT: %v", ips)
}
