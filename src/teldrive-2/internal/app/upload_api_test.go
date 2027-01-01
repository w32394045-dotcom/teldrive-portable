package app

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/tgdrive/teldrive/v2/internal/desktop"
)

func TestPreparePickedPathsSummarizesAndDeduplicates(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	folder := filepath.Join(root, "照片 2026")
	if err := os.MkdirAll(filepath.Join(folder, "nested"), 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(folder, "nested", "a.jpg")
	if err := os.WriteFile(file, []byte("12345"), 0o600); err != nil {
		t.Fatal(err)
	}
	paths, summaries, err := preparePickedPaths([]string{folder, folder, file})
	if err != nil {
		t.Fatalf("preparePickedPaths: %v", err)
	}
	if len(paths) != 2 || paths[0] != folder || paths[1] != file {
		t.Fatalf("paths = %#v", paths)
	}
	if summaries[0].Kind != "folder" || summaries[0].Name != "照片 2026" {
		t.Fatalf("folder summary = %+v", summaries[0])
	}
	if summaries[1].Kind != "file" || summaries[1].Name != "a.jpg" || summaries[1].Size != 5 {
		t.Fatalf("file summary = %+v", summaries[1])
	}
	if _, _, err := preparePickedPaths([]string{filepath.Join(root, "missing.bin")}); err == nil {
		t.Fatal("a vanished selection must be rejected")
	}
}

func TestIsLocalMachineRequest(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name       string
		remoteAddr string
		host       string
		want       bool
	}{
		{"ipv4 loopback", "127.0.0.1:50000", "127.0.0.1:18787", true},
		{"localhost name", "127.0.0.1:50000", "localhost:18787", true},
		{"ipv6 loopback", "[::1]:50000", "[::1]:18787", true},
		{"lan client", "192.168.1.30:50000", "192.168.1.8:18787", false},
		{"proxied lan host", "127.0.0.1:50000", "192.168.1.8:18787", false},
	}
	for _, test := range cases {
		request := &http.Request{RemoteAddr: test.remoteAddr, Host: test.host}
		if got := isLocalMachineRequest(request); got != test.want {
			t.Errorf("%s: isLocalMachineRequest = %v, want %v", test.name, got, test.want)
		}
	}
}

func TestDesktopSettingsExposeBackendDefault(t *testing.T) {
	dir := t.TempDir()
	store := desktop.NewSettingsStore(dir)
	if err := store.Load(); err != nil {
		t.Fatal(err)
	}
	handler := &desktopHandler{store: store}
	response := handler.settingsResponse()
	if response.UploadMode != desktop.UploadModeBackend {
		t.Fatalf("uploadMode = %q, want backend", response.UploadMode)
	}
}

func TestNormalizePickedRandomChunkRange(t *testing.T) {
	minSize, maxSize, err := normalizePickedRandomChunkRange(0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if minSize != 512<<20 || maxSize != 1024<<20 {
		t.Fatalf("default range = %d..%d, want 512..1024 MiB", minSize, maxSize)
	}
	minSize, maxSize, err = normalizePickedRandomChunkRange(256<<20, 768<<20)
	if err != nil || minSize != 256<<20 || maxSize != 768<<20 {
		t.Fatalf("explicit range = %d..%d, %v", minSize, maxSize, err)
	}
	for _, bad := range [][2]int64{
		{63 << 20, 512 << 20},
		{512 << 20, 2001 << 20},
		{1024 << 20, 512 << 20},
	} {
		if _, _, err := normalizePickedRandomChunkRange(bad[0], bad[1]); err == nil {
			t.Fatalf("normalizePickedRandomChunkRange(%d, %d) succeeded", bad[0], bad[1])
		}
	}
}
