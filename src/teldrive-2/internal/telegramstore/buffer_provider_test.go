package telegramstore

import "testing"

func TestGotdStorageReadBuffersFollowsProvider(t *testing.T) {
	buffers := 32
	storage := NewGotdStorage(nil, nil, WithDownloadReadBuffersFunc(func() int { return buffers }))
	if got := storage.readBuffers(); got != 32 {
		t.Fatalf("initial read buffers = %d, want 32", got)
	}
	buffers = 128
	if got := storage.readBuffers(); got != 128 {
		t.Fatalf("updated read buffers = %d, want 128", got)
	}
	if got := NewGotdStorage(nil, nil).readBuffers(); got != 128 {
		t.Fatalf("default read buffers = %d, want 128", got)
	}
}
