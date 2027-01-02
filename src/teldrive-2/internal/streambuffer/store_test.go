package streambuffer

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestStoreDefaultsTo128MiBAndRoundsUp(t *testing.T) {
	store := NewStore(filepath.Join(t.TempDir(), "stream-buffer.json"))
	if err := store.Load(); err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if got, want := store.Settings().BufferBytes, int64(128<<20); got != want {
		t.Fatalf("default buffer = %d, want %d", got, want)
	}
	if got := store.BufferChunks(); got != 128 {
		t.Fatalf("default chunks = %d, want 128", got)
	}

	if err := store.SetBufferBytes(1536 << 10); err != nil {
		t.Fatalf("SetBufferBytes() error = %v", err)
	}
	if got, want := store.Settings().BufferBytes, int64(2<<20); got != want {
		t.Fatalf("rounded buffer = %d, want %d", got, want)
	}
	if got := store.BufferChunks(); got != 2 {
		t.Fatalf("chunks = %d, want 2", got)
	}
}

func TestStoreRejectsOutOfRangeWithoutChangingValue(t *testing.T) {
	store := NewStore(filepath.Join(t.TempDir(), "stream-buffer.json"))
	for _, bytes := range []int64{0, MinBytes - 1, MaxBytes + 1} {
		err := store.SetBufferBytes(bytes)
		if !errors.Is(err, ErrInvalidBytes) {
			t.Fatalf("SetBufferBytes(%d) error = %v, want ErrInvalidBytes", bytes, err)
		}
	}
	if got, want := store.Settings().BufferBytes, DefaultBytes; got != want {
		t.Fatalf("buffer after rejected writes = %d, want %d", got, want)
	}
	if err := store.SetBufferBytes(MaxBytes); err != nil {
		t.Fatalf("SetBufferBytes(max) error = %v", err)
	}
	if got := store.BufferChunks(); got != int(MaxBytes/ChunkBytes) {
		t.Fatalf("chunks at max = %d, want %d", got, MaxBytes/ChunkBytes)
	}
}

func TestStorePersistsAndReloads(t *testing.T) {
	path := filepath.Join(t.TempDir(), "stream-buffer.json")
	store := NewStore(path)
	if err := store.SetBufferBytes(256 << 20); err != nil {
		t.Fatalf("SetBufferBytes() error = %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat saved settings: %v", err)
	}
	if info.Size() == 0 {
		t.Fatal("saved settings file is empty")
	}
	reloaded := NewStore(path)
	if err := reloaded.Load(); err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if got := reloaded.BufferChunks(); got != 256 {
		t.Fatalf("reloaded chunks = %d, want 256", got)
	}
}

func TestStoreRejectsMalformedFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "stream-buffer.json")
	if err := os.WriteFile(path, []byte(`{"bufferBytes": 512}`), 0o600); err != nil {
		t.Fatal(err)
	}
	store := NewStore(path)
	if err := store.Load(); !errors.Is(err, ErrInvalidBytes) {
		t.Fatalf("Load() error = %v, want ErrInvalidBytes", err)
	}
}
