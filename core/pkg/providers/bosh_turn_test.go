package providers

import (
	"testing"
	"wrtctun/pkg/config"
)

func TestProbeBoshTurnPostgresPro(t *testing.T) {
	svrs, err := ProbeBoshTurn("jitsi.postgrespro.ru", config.DirectProfile())
	if err != nil {
		t.Fatalf("ProbeBoshTurn failed: %v", err)
	}
	for _, s := range svrs {
		t.Logf("TURN: type=%s host=%s port=%d transport=%s ttl=%d user=%s passLen=%d",
			s.Type, s.Host, s.Port, s.Transport, s.TTL, s.Username, len(s.Password))
	}
}
