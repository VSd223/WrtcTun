package tunnel

import (
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/google/uuid"
	"wrtctun/pkg/proto"
)

// ClientSession represents an active or suspended client in the server's routing table.
type ClientSession struct {
	SessionID      string
	ClientID       string
	EndpointID     string
	EndpointIDs    []string
	rrIdx          int
	TunIP          [4]byte
	ClientTag      uint16
	VideoWarmedUp  bool
	PreferWS       bool
	RelayAddr      *net.UDPAddr
	DlStalledUntil time.Time
	LastSeen       time.Time
}

// ClientRegistry provides O(1) lookup by ClientTag and TunIP, with atomic session_id guards.
type ClientRegistry struct {
	mu           sync.RWMutex
	byTag        map[uint16]*ClientSession
	byIP         map[[4]byte]*ClientSession
	byClientID   map[string]*ClientSession
	suspended    map[string]*ClientSession // keyed by SessionID
	nextHostByte byte
	netPrefix    [3]byte
}

func NewClientRegistry(netPrefix [3]byte) *ClientRegistry {
	return &ClientRegistry{
		byTag:        make(map[uint16]*ClientSession),
		byIP:         make(map[[4]byte]*ClientSession),
		byClientID:   make(map[string]*ClientSession),
		suspended:    make(map[string]*ClientSession),
		nextHostByte: 10,
		netPrefix:    netPrefix,
	}
}

// AllocateOrResume assigns a new tunnel IP or resumes a suspended session without changing its IP.
func (r *ClientRegistry) AllocateOrResume(clientID, endpointID, resumeSessionID string) (*ClientSession, error) {
	return r.AllocateOrResumeWithOpts(clientID, endpointID, resumeSessionID, false)
}

// AllocateOrResumeWithOpts assigns or resumes a session, optionally marking the endpoint as TX-only (excluded from downlink).
func (r *ClientRegistry) AllocateOrResumeWithOpts(clientID, endpointID, resumeSessionID string, txOnly bool) (*ClientSession, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if resumeSessionID != "" {
		if old, ok := r.suspended[resumeSessionID]; ok {
			delete(r.suspended, resumeSessionID)
			old.EndpointID = endpointID
			old.LastSeen = time.Now()
			r.byTag[old.ClientTag] = old
			r.byIP[old.TunIP] = old
			r.byClientID[old.ClientID] = old
			return old, nil
		}
	}

	if existing, ok := r.byClientID[clientID]; ok {
		existing.SessionID = uuid.NewString()
		if !txOnly {
			existing.EndpointID = endpointID
			foundEP := false
			for _, e := range existing.EndpointIDs {
				if e == endpointID {
					foundEP = true
					break
				}
			}
			if !foundEP {
				existing.EndpointIDs = append(existing.EndpointIDs, endpointID)
			}
		}
		existing.LastSeen = time.Now()
		return existing, nil
	}

	// Find free host byte in 10..250
	var ip [4]byte
	found := false
	for tries := 0; tries < 240; tries++ {
		cand := [4]byte{r.netPrefix[0], r.netPrefix[1], r.netPrefix[2], r.nextHostByte}
		r.nextHostByte++
		if r.nextHostByte > 250 {
			r.nextHostByte = 10
		}
		if _, used := r.byIP[cand]; !used {
			ip = cand
			found = true
			break
		}
	}
	if !found {
		return nil, fmt.Errorf("client registry: IP pool exhausted")
	}

	sess := &ClientSession{
		SessionID:   uuid.NewString(),
		ClientID:    clientID,
		EndpointID:  endpointID,
		EndpointIDs: []string{endpointID},
		TunIP:       ip,
		ClientTag:   proto.ClientTagFromIPv4(ip),
		LastSeen:    time.Now(),
	}
	r.byTag[sess.ClientTag] = sess
	r.byIP[sess.TunIP] = sess
	r.byClientID[clientID] = sess
	return sess, nil
}

func (r *ClientRegistry) GetByTag(tag uint16) (*ClientSession, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	s, ok := r.byTag[tag]
	return s, ok
}

func (r *ClientRegistry) GetByIP(ip [4]byte) (*ClientSession, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	s, ok := r.byIP[ip]
	return s, ok
}

// NextEndpoint returns the next endpoint ID for a session in thread-safe round-robin order.
func (r *ClientRegistry) NextEndpoint(sess *ClientSession) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return sess.NextEndpointID()
}

// RemoveEndpoint prunes a dead/disconnected endpoint ID from the session.
func (r *ClientRegistry) RemoveEndpoint(sess *ClientSession, ep string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(sess.EndpointIDs) <= 1 {
		return
	}
	filtered := sess.EndpointIDs[:0]
	for _, id := range sess.EndpointIDs {
		if id != ep {
			filtered = append(filtered, id)
		}
	}
	sess.EndpointIDs = filtered
}

// Suspend moves a client session to suspended state only if sessionID still matches.
func (r *ClientRegistry) Suspend(sessionID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for tag, s := range r.byTag {
		if s.SessionID == sessionID {
			delete(r.byTag, tag)
			delete(r.byIP, s.TunIP)
			delete(r.byClientID, s.ClientID)
			r.suspended[sessionID] = s
			return
		}
	}
}

// Remove deletes a client session only if sessionID matches (prevents stale task race).
func (r *ClientRegistry) Remove(sessionID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for tag, s := range r.byTag {
		if s.SessionID == sessionID {
			delete(r.byTag, tag)
			delete(r.byIP, s.TunIP)
			delete(r.byClientID, s.ClientID)
			return
		}
	}
	delete(r.suspended, sessionID)
}

func (s *ClientSession) NextEndpointID() string {
	if len(s.EndpointIDs) == 0 {
		return s.EndpointID
	}
	ep := s.EndpointIDs[s.rrIdx%len(s.EndpointIDs)]
	s.rrIdx++
	return ep
}

func FormatIPv4(ip [4]byte) string {
	return net.IPv4(ip[0], ip[1], ip[2], ip[3]).String()
}
