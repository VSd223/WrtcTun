package tunnel

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"wrtctun/pkg/proto"
)

// ManagedClient represents a 3x-ui style client/device entry with quota & expiry.
type ManagedClient struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	TunIP      string  `json:"tun_ip"`
	RoomURL    string  `json:"room_url"`
	Mode       string  `json:"mode"`
	Workers    int     `json:"workers"`
	LimitGB    float64 `json:"limit_gb"`
	UsedBytes  uint64  `json:"used_bytes"`
	ExpiryDays int     `json:"expiry_days"`
	MaxDevices  int     `json:"max_devices"`
	SubHash     string  `json:"sub_hash"`
	Pass        string  `json:"pass,omitempty"`
	ResetPeriod string   `json:"reset_period"`
	NextResetAt int64    `json:"next_reset_at"`
	Logs        []string `json:"logs,omitempty"`
	ExpiresAt  int64   `json:"expires_at"`
	Enabled    bool    `json:"enabled"`
	CreatedAt  int64   `json:"created_at"`
	LastSeen   int64   `json:"last_seen"`
	Status     string  `json:"status"`
}

func (c *ManagedClient) computeStatus(now int64) string {
	if !c.Enabled {
		return "disabled"
	}
	if c.ExpiresAt > 0 && now >= c.ExpiresAt {
		return "expired"
	}
	if c.LimitGB > 0 && float64(c.UsedBytes) >= c.LimitGB*1024*1024*1024 {
		return "limit_reached"
	}
	return "active"
}

type ClientStore struct {
	mu          sync.RWMutex
	path        string
	clients     map[string]*ManagedClient
	lastSnap    map[string]uint64 // key: clientID|tag -> last total bytes seen from DirectUDPServer
	passCiphers map[string]*proto.ASTPCipher
}

func NewClientStore() *ClientStore {
	path := "/etc/wrtctun/clients.json"
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		path = "wrtctun_clients.json"
	}
	s := &ClientStore{
		path:        path,
		clients:     make(map[string]*ManagedClient),
		lastSnap:    make(map[string]uint64),
		passCiphers: make(map[string]*proto.ASTPCipher),
	}
	s.load()
	return s
}

func (s *ClientStore) cipherForPassLocked(pass string) *proto.ASTPCipher {
	if pass == "" {
		return nil
	}
	if s.passCiphers == nil {
		s.passCiphers = make(map[string]*proto.ASTPCipher)
	}
	if c, ok := s.passCiphers[pass]; ok {
		return c
	}
	c, err := proto.NewASTPCipher(pass)
	if err != nil {
		return nil
	}
	s.passCiphers[pass] = c
	return c
}

func (s *ClientStore) load() {
	b, err := os.ReadFile(s.path)
	if err != nil {
		return
	}
	var list []*ManagedClient
	if err := json.Unmarshal(b, &list); err != nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	dirty := false
	for _, c := range list {
		if c != nil && c.ID != "" {
			if c.SubHash == "" {
				c.SubHash = newSubHash()
				dirty = true
			}
			if c.Pass == "" {
				c.Pass = newDevicePass()
				dirty = true
			}
			s.clients[c.ID] = c
		}
	}
	if dirty {
		s.saveLocked()
	}
}

func (s *ClientStore) saveLocked() {
	list := make([]*ManagedClient, 0, len(s.clients))
	for _, c := range s.clients {
		list = append(list, c)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].CreatedAt < list[j].CreatedAt })
	if b, err := json.MarshalIndent(list, "", "  "); err == nil {
		_ = os.WriteFile(s.path, b, 0600)
	}
}

func newRandomClientID() string {
	var b [3]byte
	_, _ = rand.Read(b[:])
	return "dev_" + hex.EncodeToString(b[:])
}

func newDevicePass() string {
	const alpha = "abcdefghjkmnpqrstuvwxyzABCDEFGHJKMNPQRSTUVWXYZ23456789"
	var lenB [1]byte
	_, _ = rand.Read(lenB[:])
	n := 8 + int(lenB[0])%9 // 8..16 chars
	var b [16]byte
	_, _ = rand.Read(b[:n])
	out := make([]byte, n)
	for i := 0; i < n; i++ {
		out[i] = alpha[int(b[i])%len(alpha)]
	}
	return string(out)
}

func newSubHash() string {
	var b [32]byte
	_, _ = rand.Read(b[:])
	return base64.RawURLEncoding.EncodeToString(b[:])
}

func nextResetTimestamp(period string, now int64) int64 {
	switch strings.ToLower(strings.TrimSpace(period)) {
	case "daily":
		return now + 86400
	case "weekly":
		return now + 7*86400
	case "monthly":
		return now + 30*86400
	default:
		return 0
	}
}

func (s *ClientStore) addLogLocked(c *ManagedClient, msg string) {
	if c == nil || msg == "" {
		return
	}
	entry := fmt.Sprintf("[%s] %s", time.Now().Format("02.01 15:04:05"), msg)
	c.Logs = append(c.Logs, entry)
	if len(c.Logs) > 40 {
		c.Logs = c.Logs[len(c.Logs)-40:]
	}
}

func (s *ClientStore) Create(name, roomURL, mode string, workers int, limitGB float64, expiryDays int, expiresAt int64, maxDevices int, resetPeriod, pass string) ManagedClient {
	now := time.Now().Unix()
	if workers < 1 {
		workers = 4
	}
	if workers > 36 {
		workers = 36
	}
	if mode == "" {
		mode = "turn_direct"
	}
	expAt := expiresAt
	if expAt <= 0 && expiryDays > 0 {
		expAt = now + int64(expiryDays)*86400
	}
	resetPeriod = strings.ToLower(strings.TrimSpace(resetPeriod))
	if resetPeriod == "" {
		resetPeriod = "never"
	}
	c := &ManagedClient{
		ID:          newRandomClientID(),
		Name:        name,
		RoomURL:     roomURL,
		Mode:        mode,
		Workers:     workers,
		LimitGB:     limitGB,
		ExpiryDays:  expiryDays,
		MaxDevices:  maxDevices,
		SubHash:     newSubHash(),
		Pass:        func() string { if pp := strings.TrimSpace(pass); pp != "" { return pp }; return newDevicePass() }(),
		ResetPeriod: resetPeriod,
		NextResetAt: nextResetTimestamp(resetPeriod, now),
		ExpiresAt:   expAt,
		Enabled:    true,
		CreatedAt:  now,
	}
	if c.Name == "" {
		c.Name = c.ID
	}
	c.Status = c.computeStatus(now)

	s.mu.Lock()
	devLabel := "безлимит"
	if maxDevices > 0 {
		devLabel = fmt.Sprintf("%d", maxDevices)
	}
	s.addLogLocked(c, fmt.Sprintf("Создан (%s, %d ворк., лимит %.1f GB, макс. устр: %s)", mode, workers, limitGB, devLabel))
	s.clients[c.ID] = c
	s.saveLocked()
	s.mu.Unlock()
	return *c
}


func (s *ClientStore) Update(id, name, roomURL, mode string, workers int, limitGB float64, expiresAt int64, maxDevices int, resetPeriod, pass string) (ManagedClient, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.clients[id]
	if !ok {
		return ManagedClient{}, false
	}
	if strings.TrimSpace(name) != "" {
		c.Name = strings.TrimSpace(name)
	}
	if strings.TrimSpace(pass) != "" {
		c.Pass = strings.TrimSpace(pass)
	}
	c.RoomURL = roomURL
	if mode != "" {
		c.Mode = mode
	}
	if workers >= 1 && workers <= 36 {
		c.Workers = workers
	}
	if limitGB >= 0 {
		c.LimitGB = limitGB
	}
	if maxDevices >= 0 {
		c.MaxDevices = maxDevices
	}
	c.ExpiresAt = expiresAt
	resetPeriod = strings.ToLower(strings.TrimSpace(resetPeriod))
	if resetPeriod == "" {
		resetPeriod = "never"
	}
	if c.ResetPeriod != resetPeriod {
		c.ResetPeriod = resetPeriod
		c.NextResetAt = nextResetTimestamp(resetPeriod, time.Now().Unix())
	}
	c.Status = c.computeStatus(time.Now().Unix())
	devLabel := "безлимит"
	if c.MaxDevices > 0 {
		devLabel = fmt.Sprintf("%d", c.MaxDevices)
	}
	s.addLogLocked(c, fmt.Sprintf("Обновлён (%s, %d ворк., лимит %.1f GB, макс. устр: %s)", c.Mode, c.Workers, c.LimitGB, devLabel))
	s.saveLocked()
	return *c, true
}

func (s *ClientStore) RegenerateSubHash(id string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.clients[id]
	if !ok {
		return "", false
	}
	c.SubHash = newSubHash()
	s.addLogLocked(c, "Перевыпущена ссылка подписки (новый хэш)")
	s.saveLocked()
	return c.SubHash, true
}

func (s *ClientStore) Delete(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.clients[id]; !ok {
		return false
	}
	delete(s.clients, id)
	s.saveLocked()
	return true
}

func (s *ClientStore) Toggle(id string) (bool, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.clients[id]
	if !ok {
		return false, false
	}
	c.Enabled = !c.Enabled
	c.Status = c.computeStatus(time.Now().Unix())
	if c.Enabled {
		s.addLogLocked(c, "Включён администратором")
	} else {
		s.addLogLocked(c, "Отключён администратором")
	}
	s.saveLocked()
	return true, c.Enabled
}

func (s *ClientStore) ResetTraffic(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.clients[id]
	if !ok {
		return false
	}
	c.UsedBytes = 0
	c.Status = c.computeStatus(time.Now().Unix())
	s.addLogLocked(c, "Трафик сброшен вручную")
	s.saveLocked()
	return true
}

func (s *ClientStore) List() []ManagedClient {
	now := time.Now().Unix()
	s.mu.RLock()
	out := make([]ManagedClient, 0, len(s.clients))
	for _, c := range s.clients {
		cp := *c
		cp.Status = cp.computeStatus(now)
		out = append(out, cp)
	}
	s.mu.RUnlock()
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt > out[j].CreatedAt })
	return out
}

func (s *ClientStore) Get(id string) (ManagedClient, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	c, ok := s.clients[id]
	if !ok {
		return ManagedClient{}, false
	}
	cp := *c
	cp.Status = cp.computeStatus(time.Now().Unix())
	return cp, true
}

func (s *ClientStore) FindBySubHash(hash string) (ManagedClient, bool) {
	hash = strings.TrimSpace(hash)
	if hash == "" {
		return ManagedClient{}, false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, c := range s.clients {
		if c.SubHash == hash {
			cp := *c
			cp.Status = cp.computeStatus(time.Now().Unix())
			return cp, true
		}
	}
	return ManagedClient{}, false
}

// SyncFromPeers updates per-device byte counters and returns tags to kick if quota/expiry exceeded.
func (s *ClientStore) SyncFromPeers(peers []DirectPeerSnapshot) (kickTags []string) {
	now := time.Now().Unix()
	s.mu.Lock()
	defer s.mu.Unlock()
	dirty := false
	for _, c := range s.clients {
		if c.NextResetAt > 0 && now >= c.NextResetAt {
			c.UsedBytes = 0
			c.NextResetAt = nextResetTimestamp(c.ResetPeriod, now)
			c.Status = c.computeStatus(now)
			s.addLogLocked(c, "Трафик сброшен по расписанию ("+c.ResetPeriod+")")
			dirty = true
		}
	}
	for _, p := range peers {
		total := p.TxBytes + p.RxBytes
		key := p.ClientID + "|" + p.Tag
		prev := s.lastSnap[key]
		if total >= prev {
			delta := total - prev
			s.lastSnap[key] = total
			c, ok := s.clients[p.ManagedID]
			if !ok {
				c, ok = s.clients[p.ClientID]
			}
			if ok {
				if delta > 0 {
					c.UsedBytes += delta
					dirty = true
				}
				if p.TunIP != "" && c.TunIP != p.TunIP {
					c.TunIP = p.TunIP
					dirty = true
				}
				if c.LastSeen == 0 || now-c.LastSeen > 60 {
					s.addLogLocked(c, fmt.Sprintf("Подключился: IP=%s (%d ворк.)", p.TunIP, p.Relays))
					dirty = true
				}
				c.LastSeen = now
				st := c.computeStatus(now)
				c.Status = st
				if st != "active" {
					s.addLogLocked(c, "ОШИБКА/БЛОК: статус="+st+" — сессия сброшена")
					dirty = true
					kickTags = append(kickTags, p.Tag)
				}
			}
		} else {
			s.lastSnap[key] = total
		}
	}
	if dirty {
		s.saveLocked()
	}
	return kickTags
}

// SyncInstalledProtocols ensures default device/inbound entries exist for every protocol configured at server install/update.
func (s *ClientStore) SyncInstalledProtocols(mode string, rooms []string) {
	m := strings.ToLower(strings.TrimSpace(mode))
	if m == "" {
		m = "all"
	}
	var cleanRooms []string
	for _, r := range rooms {
		r = strings.TrimSpace(r)
		if r != "" {
			cleanRooms = append(cleanRooms, r)
		}
	}
	joinedRooms := strings.Join(cleanRooms, ",")

	type protoSpec struct {
		id      string
		name    string
		mode    string
		workers int
	}
	var specs []protoSpec
	if m == "all" || m == "turn_direct" {
		specs = append(specs, protoSpec{"inst_turn_direct", "Основной TURN (:51821)", "turn_direct", 4})
	}
	if m == "all" || m == "turn_postgres" {
		specs = append(specs, protoSpec{"inst_turn_postgres", "Основной Jitsi TURN (:51823)", "turn_postgres", 4})
	}
	if m == "sfu" || m == "media_video" || (m == "all" && len(cleanRooms) > 0) {
		specs = append(specs, protoSpec{"inst_sfu", "Основной SFU (Видео / WS)", "media_video", 2})
	}

	now := time.Now().Unix()
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.clients, "inst_tcp_direct")
	for _, sp := range specs {
		if existing, ok := s.clients[sp.id]; ok {
			if joinedRooms != "" && existing.RoomURL != joinedRooms {
				existing.RoomURL = joinedRooms
			}
			existing.Status = existing.computeStatus(now)
			continue
		}
		s.clients[sp.id] = &ManagedClient{
			ID:        sp.id,
			Name:      sp.name,
			RoomURL:   joinedRooms,
			Mode:      sp.mode,
			Workers:   sp.workers,
			SubHash:   newSubHash(),
			Pass:      newDevicePass(),
			Enabled:   true,
			CreatedAt: now,
			Status:    "active",
		}
	}
	s.saveLocked()
}


func (s *ClientStore) ValidateDevicePass(devicePass string) (ManagedClient, bool, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().Unix()
	if len(s.clients) == 0 {
		return ManagedClient{}, false, "в панели не создано ни одного устройства"
	}
	dp := strings.TrimSpace(devicePass)
	if dp == "" {
		return ManagedClient{}, false, "требуется пароль устройства"
	}
	for _, c := range s.clients {
		if c.Pass != "" && subtle.ConstantTimeCompare([]byte(c.Pass), []byte(dp)) == 1 {
			c.Status = c.computeStatus(now)
			if !c.Enabled {
				s.addLogLocked(c, "Вход отклонён: устройство отключено")
				s.saveLocked()
				return *c, false, "устройство отключено"
			}
			if c.Status == "expired" {
				s.addLogLocked(c, "Вход отклонён: срок действия истёк")
				s.saveLocked()
				return *c, false, "срок действия истёк"
			}
			if c.Status == "limit_reached" {
				s.addLogLocked(c, "Вход отклонён: исчерпан лимит ГБ")
				s.saveLocked()
				return *c, false, "исчерпан лимит трафика"
			}
			c.LastSeen = now
			s.addLogLocked(c, "Успешная авторизация по паролю устройства")
			s.saveLocked()
			return *c, true, ""
		}
	}
	return ManagedClient{}, false, "неверный пароль устройства"
}

// AuthenticateDirectPacket decrypts a TagUntagged AuthRequest packet using per-client passwords.
// It returns the matching client cipher, managed client ID, parsed AuthRequest, whether any client
// password matched, whether the client is allowed to connect, and a rejection reason if not.
func (s *ClientStore) AuthenticateDirectPacket(pkt []byte) (*proto.ASTPCipher, string, proto.AuthRequest, bool, bool, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().Unix()
	if len(s.clients) == 0 {
		return nil, "", proto.AuthRequest{}, false, false, "в панели не создано ни одного устройства"
	}
	for _, c := range s.clients {
		if c.Pass == "" {
			continue
		}
		cCipher := s.cipherForPassLocked(c.Pass)
		if cCipher == nil {
			continue
		}
		_, plain, err := openRTPDirect(cCipher, pkt, proto.TagUntagged, true)
		if err != nil {
			continue
		}
		var req proto.AuthRequest
		if json.Unmarshal(plain, &req) != nil || req.ClientID == "" {
			continue
		}
		c.Status = c.computeStatus(now)
		if !c.Enabled {
			s.addLogLocked(c, "Вход отклонён: устройство отключено")
			s.saveLocked()
			return cCipher, c.ID, req, true, false, "устройство отключено"
		}
		if c.Status == "expired" {
			s.addLogLocked(c, "Вход отклонён: срок действия истёк")
			s.saveLocked()
			return cCipher, c.ID, req, true, false, "срок действия истёк"
		}
		if c.Status == "limit_reached" {
			s.addLogLocked(c, "Вход отклонён: исчерпан лимит ГБ")
			s.saveLocked()
			return cCipher, c.ID, req, true, false, "исчерпан лимит трафика"
		}
		c.LastSeen = now
		s.addLogLocked(c, "Успешная авторизация")
		s.saveLocked()
		return cCipher, c.ID, req, true, true, ""
	}
	return nil, "", proto.AuthRequest{}, false, false, "неверный пароль"
}
