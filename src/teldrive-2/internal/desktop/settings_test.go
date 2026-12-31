package desktop

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUploadModeDefaultsToBackendAndPersists(t *testing.T) {
	dir := t.TempDir()
	store := NewSettingsStore(dir)
	if err := store.Load(); err != nil {
		t.Fatalf("load default settings: %v", err)
	}
	if got := store.Get().UploadMode; got != UploadModeBackend {
		t.Fatalf("default upload mode = %q, want backend", got)
	}

	// A gui.json written by an older version has no uploadMode and must not
	// silently keep the browser path as the default.
	legacy := `{"downloadDir":"` + filepath.ToSlash(dir) + `","askEveryTime":false}`
	if err := os.WriteFile(store.Path(), []byte(legacy), 0o600); err != nil {
		t.Fatalf("write legacy settings: %v", err)
	}
	legacyStore := NewSettingsStore(dir)
	if err := legacyStore.Load(); err != nil {
		t.Fatalf("load legacy settings: %v", err)
	}
	if got := legacyStore.Get().UploadMode; got != UploadModeBackend {
		t.Fatalf("legacy upload mode = %q, want backend", got)
	}

	settings := legacyStore.Get()
	settings.UploadMode = UploadModeBrowser
	if err := legacyStore.Set(settings); err != nil {
		t.Fatalf("set browser mode: %v", err)
	}
	reloaded := NewSettingsStore(dir)
	if err := reloaded.Load(); err != nil {
		t.Fatalf("reload settings: %v", err)
	}
	if got := reloaded.Get().UploadMode; got != UploadModeBrowser {
		t.Fatalf("persisted upload mode = %q, want browser", got)
	}
	if got := NormalizeUploadMode("something-else"); got != UploadModeBackend {
		t.Fatalf("unknown upload mode normalized to %q, want backend", got)
	}
}
