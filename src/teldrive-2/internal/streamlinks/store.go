// Package streamlinks owns the short-lived external-player channels.
//
// A channel is deliberately server-side state rather than a self-contained
// token. That lets the owner extend or end it immediately, and lets an expired
// channel stop even a stream that is already being read.
package streamlinks

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	ProtocolHTTP  = "http"
	ProtocolHTTPS = "https"

	UnlimitedSeconds       int64 = -1
	MinFiniteSeconds       int64 = 60
	MaxFiniteSeconds       int64 = 365 * 24 * 60 * 60
	DefaultDurationSeconds int64 = 6 * 60 * 60

	codeLength = 6
	// No 0/o, 1/i/l: short links are meant to be typed by hand.
	codeAlphabet = "23456789abcdefghjkmnpqrstuvwxyz"
)

var (
	ErrInvalid        = errors.New("invalid external playback settings")
	ErrNotFound       = errors.New("external playback channel not found")
	ErrUnlimited      = errors.New("external playback channel never expires")
	ErrInvalidSeconds = errors.New("invalid external playback duration")
)

type Settings struct {
	DefaultDurationSeconds int64  `json:"defaultDurationSeconds"`
	Protocol               string `json:"protocol"`
}

type Grant struct {
	FileID    string     `json:"fileId"`
	UserID    int64      `json:"userId"`
	Code      string     `json:"code"`
	Protocol  string     `json:"protocol"`
	CreatedAt time.Time  `json:"createdAt"`
	ExpiresAt *time.Time `json:"expiresAt,omitempty"`
}

func (g Grant) Unlimited() bool { return g.ExpiresAt == nil }

func (g Grant) Active(now time.Time) bool {
	return g.ExpiresAt == nil || now.Before(*g.ExpiresAt)
}

func NormalizeSettings(settings Settings) Settings {
	switch strings.ToLower(strings.TrimSpace(settings.Protocol)) {
	case ProtocolHTTPS:
		settings.Protocol = ProtocolHTTPS
	default:
		settings.Protocol = ProtocolHTTP
	}
	if settings.DefaultDurationSeconds != UnlimitedSeconds &&
		(settings.DefaultDurationSeconds < MinFiniteSeconds || settings.DefaultDurationSeconds > MaxFiniteSeconds) {
		settings.DefaultDurationSeconds = DefaultDurationSeconds
	}
	return settings
}

func DefaultSettings() Settings {
	return Settings{DefaultDurationSeconds: DefaultDurationSeconds, Protocol: ProtocolHTTP}
}

type fileFormat struct {
	Settings Settings          `json:"settings"`
	Codes    map[string]string `json:"codes"`
	Grants   map[string]*Grant `json:"grants"`
}

type Store struct {
	path string

	mu     sync.Mutex
	loaded bool
	data   fileFormat
}

func DefaultPath(dataDir string) string {
	return filepath.Join(dataDir, "external-playback.json")
}

func NewStore(path string) *Store {
	return &Store{
		path: path,
		data: fileFormat{
			Settings: DefaultSettings(),
			Codes:    map[string]string{},
			Grants:   map[string]*Grant{},
		},
	}
}

func (s *Store) Load() error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data = fileFormat{
		Settings: DefaultSettings(),
		Codes:    map[string]string{},
		Grants:   map[string]*Grant{},
	}
	raw, err := os.ReadFile(s.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			s.loaded = true
			return nil
		}
		return err
	}
	var stored fileFormat
	if err := json.Unmarshal(raw, &stored); err != nil {
		s.loaded = true
		return fmt.Errorf("parse %s: %w", filepath.Base(s.path), err)
	}
	s.data.Settings = NormalizeSettings(stored.Settings)
	if stored.Codes != nil {
		s.data.Codes = stored.Codes
	}
	if stored.Grants != nil {
		s.data.Grants = stored.Grants
	}
	s.pruneLocked(time.Now().UTC())
	s.loaded = true
	return nil
}

func (s *Store) ensureLoadedLocked() {
	if !s.loaded {
		// A store constructed without Load is treated like a fresh file. The
		// production path always calls Load first.
		s.loaded = true
	}
	if s.data.Codes == nil {
		s.data.Codes = map[string]string{}
	}
	if s.data.Grants == nil {
		s.data.Grants = map[string]*Grant{}
	}
}

func (s *Store) Settings() Settings {
	if s == nil {
		return DefaultSettings()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureLoadedLocked()
	return s.data.Settings
}

func (s *Store) SetSettings(settings Settings) error {
	if s == nil {
		return ErrInvalid
	}
	settings = NormalizeSettings(settings)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureLoadedLocked()
	s.data.Settings = settings
	return s.writeLocked()
}

// Open returns the existing live channel for a file or creates one. Re-opening
// a file never changes the URL, protocol or expiry of a channel already on air.
func (s *Store) Open(fileID string, userID int64, ttlSeconds int64, protocol string, now time.Time) (Grant, error) {
	if s == nil || strings.TrimSpace(fileID) == "" || userID <= 0 {
		return Grant{}, ErrInvalid
	}
	if ttlSeconds == 0 || ttlSeconds < UnlimitedSeconds || ttlSeconds > MaxFiniteSeconds ||
		(ttlSeconds > 0 && ttlSeconds < MinFiniteSeconds) {
		return Grant{}, ErrInvalidSeconds
	}
	protocol = NormalizeSettings(Settings{Protocol: protocol}).Protocol
	now = now.UTC()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureLoadedLocked()
	if existing := s.data.Grants[fileID]; existing != nil && existing.Active(now) {
		return *existing, nil
	}
	code, err := s.codeForLocked(fileID)
	if err != nil {
		return Grant{}, err
	}
	grant := &Grant{
		FileID: fileID, UserID: userID, Code: code, Protocol: protocol, CreatedAt: now,
	}
	if ttlSeconds != UnlimitedSeconds {
		expires := now.Add(time.Duration(ttlSeconds) * time.Second)
		grant.ExpiresAt = &expires
	}
	s.data.Grants[fileID] = grant
	if err := s.writeLocked(); err != nil {
		delete(s.data.Grants, fileID)
		return Grant{}, err
	}
	return *grant, nil
}

func (s *Store) codeForLocked(fileID string) (string, error) {
	if code := s.data.Codes[fileID]; code != "" {
		return code, nil
	}
	used := make(map[string]struct{}, len(s.data.Codes))
	for _, code := range s.data.Codes {
		used[code] = struct{}{}
	}
	for range 32 {
		code, err := generateCode()
		if err != nil {
			return "", err
		}
		if _, exists := used[code]; exists {
			continue
		}
		s.data.Codes[fileID] = code
		return code, nil
	}
	return "", errors.New("could not allocate a unique external playback code")
}

func generateCode() (string, error) {
	var out strings.Builder
	out.Grow(codeLength)
	limit := big.NewInt(int64(len(codeAlphabet)))
	for range codeLength {
		index, err := rand.Int(rand.Reader, limit)
		if err != nil {
			return "", fmt.Errorf("generate external playback code: %w", err)
		}
		out.WriteByte(codeAlphabet[index.Int64()])
	}
	return out.String(), nil
}

func (s *Store) List(now time.Time) []Grant {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureLoadedLocked()
	now = now.UTC()
	changed := s.pruneLocked(now)
	items := make([]Grant, 0, len(s.data.Grants))
	for _, grant := range s.data.Grants {
		if grant != nil && grant.Active(now) {
			items = append(items, *grant)
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].CreatedAt.After(items[j].CreatedAt) })
	if changed {
		_ = s.writeLocked()
	}
	return items
}

func (s *Store) Get(fileID string, now time.Time) (Grant, bool) {
	if s == nil {
		return Grant{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureLoadedLocked()
	now = now.UTC()
	grant := s.data.Grants[fileID]
	if grant == nil {
		return Grant{}, false
	}
	if !grant.Active(now) {
		delete(s.data.Grants, fileID)
		_ = s.writeLocked()
		return Grant{}, false
	}
	return *grant, true
}

func (s *Store) Resolve(code string, now time.Time) (Grant, bool) {
	if s == nil || strings.TrimSpace(code) == "" {
		return Grant{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureLoadedLocked()
	now = now.UTC()
	changed := false
	for fileID, grant := range s.data.Grants {
		if grant == nil || grant.Code != code {
			continue
		}
		if !grant.Active(now) {
			delete(s.data.Grants, fileID)
			changed = true
			break
		}
		result := *grant
		if changed {
			_ = s.writeLocked()
		}
		return result, true
	}
	if changed {
		_ = s.writeLocked()
	}
	return Grant{}, false
}

func (s *Store) Extend(fileID string, seconds int64, unlimited bool, now time.Time) (Grant, error) {
	if s == nil {
		return Grant{}, ErrInvalid
	}
	if !unlimited && (seconds < MinFiniteSeconds || seconds > MaxFiniteSeconds) {
		return Grant{}, ErrInvalidSeconds
	}
	now = now.UTC()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureLoadedLocked()
	grant := s.data.Grants[fileID]
	if grant == nil || !grant.Active(now) {
		if grant != nil {
			delete(s.data.Grants, fileID)
			_ = s.writeLocked()
		}
		return Grant{}, ErrNotFound
	}
	if unlimited {
		grant.ExpiresAt = nil
	} else {
		if grant.ExpiresAt == nil {
			return Grant{}, ErrUnlimited
		}
		base := now
		if grant.ExpiresAt.After(now) {
			base = *grant.ExpiresAt
		}
		expires := base.Add(time.Duration(seconds) * time.Second)
		grant.ExpiresAt = &expires
	}
	if err := s.writeLocked(); err != nil {
		return Grant{}, err
	}
	return *grant, nil
}

func (s *Store) Revoke(fileID string) (bool, error) {
	if s == nil {
		return false, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureLoadedLocked()
	if s.data.Grants[fileID] == nil {
		return false, nil
	}
	delete(s.data.Grants, fileID)
	if err := s.writeLocked(); err != nil {
		return false, err
	}
	return true, nil
}

func (s *Store) RevokeAll() (int, error) {
	if s == nil {
		return 0, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureLoadedLocked()
	count := len(s.data.Grants)
	s.data.Grants = map[string]*Grant{}
	if err := s.writeLocked(); err != nil {
		return 0, err
	}
	return count, nil
}

func (s *Store) pruneLocked(now time.Time) bool {
	changed := false
	for fileID, grant := range s.data.Grants {
		if grant == nil || !grant.Active(now) {
			delete(s.data.Grants, fileID)
			changed = true
		}
	}
	return changed
}

func (s *Store) writeLocked() error {
	if s.path == "" {
		return nil
	}
	payload, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	temporary := s.path + ".tmp"
	if err := os.WriteFile(temporary, payload, 0o600); err != nil {
		return err
	}
	if err := os.Rename(temporary, s.path); err != nil {
		_ = os.Remove(temporary)
		return err
	}
	return nil
}
