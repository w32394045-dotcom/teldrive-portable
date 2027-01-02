// Package streambuffer owns the persisted read-ahead budget for playback
// streams. Telegram returns at most 1 MiB per getFile call, so the UI exposes a
// byte budget that is rounded up to whole chunks before it reaches the reader.
package streambuffer

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

const (
	ChunkBytes   int64 = 1 << 20
	MinBytes     int64 = 1 << 20
	MaxBytes     int64 = 4 << 30
	DefaultBytes int64 = 128 << 20
)

var ErrInvalidBytes = errors.New("stream buffer must be between 1 MiB and 4 GiB")

type Settings struct {
	BufferBytes int64 `json:"bufferBytes"`
}

type Store struct {
	path string

	mu          sync.Mutex
	loaded      bool
	bufferBytes int64
}

func NewStore(path string) *Store {
	return &Store{path: path, bufferBytes: DefaultBytes}
}

func NormalizeBytes(bytes int64) (int64, error) {
	if bytes < MinBytes || bytes > MaxBytes {
		return 0, ErrInvalidBytes
	}
	return ((bytes + ChunkBytes - 1) / ChunkBytes) * ChunkBytes, nil
}

func (s *Store) Load() error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loaded = true
	s.bufferBytes = DefaultBytes
	raw, err := os.ReadFile(s.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	var stored Settings
	if err := json.Unmarshal(raw, &stored); err != nil {
		return fmt.Errorf("parse %s: %w", filepath.Base(s.path), err)
	}
	bufferBytes, err := NormalizeBytes(stored.BufferBytes)
	if err != nil {
		return fmt.Errorf("parse %s: %w", filepath.Base(s.path), err)
	}
	s.bufferBytes = bufferBytes
	return nil
}

func (s *Store) Settings() Settings {
	if s == nil {
		return Settings{BufferBytes: DefaultBytes}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.bufferBytes < MinBytes || s.bufferBytes > MaxBytes {
		return Settings{BufferBytes: DefaultBytes}
	}
	return Settings{BufferBytes: s.bufferBytes}
}

func (s *Store) SetBufferBytes(bytes int64) error {
	if s == nil {
		return ErrInvalidBytes
	}
	normalized, err := NormalizeBytes(bytes)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	previous := s.bufferBytes
	s.bufferBytes = normalized
	if err := s.writeLocked(); err != nil {
		s.bufferBytes = previous
		return err
	}
	return nil
}

// BufferChunks is the channel capacity for a new range reader. Existing
// readers keep the capacity they started with.
func (s *Store) BufferChunks() int {
	if s == nil {
		return int(DefaultBytes / ChunkBytes)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	bytes := s.bufferBytes
	if bytes < MinBytes || bytes > MaxBytes {
		bytes = DefaultBytes
	}
	return int(bytes / ChunkBytes)
}

func (s *Store) writeLocked() error {
	if s.path == "" {
		return nil
	}
	payload, err := json.MarshalIndent(Settings{BufferBytes: s.bufferBytes}, "", "  ")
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
