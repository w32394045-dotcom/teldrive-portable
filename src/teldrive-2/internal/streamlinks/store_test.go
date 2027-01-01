package streamlinks

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestStoreOpenUsesStableShortCodeAndReusesActiveChannel(t *testing.T) {
	store := NewStore(filepath.Join(t.TempDir(), "external-playback.json"))
	if err := store.Load(); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2027, 1, 2, 3, 4, 5, 0, time.UTC)
	first, err := store.Open("file-a", 7, 6*60*60, ProtocolHTTP, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Code) != codeLength {
		t.Fatalf("code length = %d, want %d", len(first.Code), codeLength)
	}
	for _, r := range first.Code {
		if !strings.ContainsRune(codeAlphabet, r) {
			t.Fatalf("code %q contains ambiguous or unexpected character %q", first.Code, r)
		}
	}
	if first.ExpiresAt == nil || !first.ExpiresAt.Equal(now.Add(6*time.Hour)) {
		t.Fatalf("expiry = %v, want now+6h", first.ExpiresAt)
	}

	later := now.Add(30 * time.Minute)
	again, err := store.Open("file-a", 7, 10*60, ProtocolHTTPS, later)
	if err != nil {
		t.Fatal(err)
	}
	if again.Code != first.Code || again.Protocol != ProtocolHTTP {
		t.Fatalf("re-open changed channel: first=%+v again=%+v", first, again)
	}
	if again.ExpiresAt == nil || !again.ExpiresAt.Equal(*first.ExpiresAt) {
		t.Fatalf("re-open changed expiry: %v vs %v", again.ExpiresAt, first.ExpiresAt)
	}

	// A different file gets a different stable code.
	other, err := store.Open("file-b", 7, 60, ProtocolHTTPS, now)
	if err != nil {
		t.Fatal(err)
	}
	if other.Code == first.Code {
		t.Fatalf("two files share short code %q", first.Code)
	}

	reloaded := NewStore(store.path)
	if err := reloaded.Load(); err != nil {
		t.Fatal(err)
	}
	resolved, ok := reloaded.Resolve(first.Code, later)
	if !ok || resolved.FileID != "file-a" || resolved.UserID != 7 || resolved.Protocol != ProtocolHTTP {
		t.Fatalf("resolved after reload = %+v, ok=%v", resolved, ok)
	}
	rerun, err := reloaded.Open("file-a", 7, 60, ProtocolHTTPS, later)
	if err != nil {
		t.Fatal(err)
	}
	if rerun.Code != first.Code {
		t.Fatalf("short code changed across restart: %q -> %q", first.Code, rerun.Code)
	}
}

func TestStoreExtendUnlimitedRevokeAndExpiry(t *testing.T) {
	store := NewStore(filepath.Join(t.TempDir(), "external-playback.json"))
	now := time.Date(2027, 1, 2, 3, 0, 0, 0, time.UTC)
	first, err := store.Open("file-a", 7, 600, ProtocolHTTP, now)
	if err != nil {
		t.Fatal(err)
	}
	extended, err := store.Extend("file-a", 3600, false, now.Add(2*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if extended.ExpiresAt == nil || !extended.ExpiresAt.Equal(first.ExpiresAt.Add(time.Hour)) {
		t.Fatalf("extended expiry = %v, want %v", extended.ExpiresAt, first.ExpiresAt.Add(time.Hour))
	}
	unlimited, err := store.Extend("file-a", 0, true, now.Add(3*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if !unlimited.Unlimited() {
		t.Fatal("extend unlimited should clear expiry")
	}
	if _, err := store.Extend("file-a", 60, false, now.Add(4*time.Minute)); err != ErrUnlimited {
		t.Fatalf("finite extend of unlimited channel error = %v, want ErrUnlimited", err)
	}
	items := store.List(now.Add(100 * 365 * 24 * time.Hour))
	if len(items) != 1 || !items[0].Unlimited() {
		t.Fatalf("unlimited channel should survive far-future list: %+v", items)
	}
	if revoked, err := store.Revoke("file-a"); err != nil || !revoked {
		t.Fatalf("revoke = %v, %v", revoked, err)
	}
	if _, ok := store.Resolve(first.Code, now); ok {
		t.Fatal("revoked channel still resolves")
	}

	second, err := store.Open("file-b", 7, 60, ProtocolHTTP, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := store.Resolve(second.Code, now.Add(61*time.Second)); ok {
		t.Fatal("expired channel still resolves")
	}
	if items := store.List(now.Add(2 * time.Minute)); len(items) != 0 {
		t.Fatalf("expired channels remain listed: %+v", items)
	}
	// The stable code is retained for a later reopen, but the channel stays off.
	reopened, err := store.Open("file-b", 7, 60, ProtocolHTTP, now.Add(3*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if reopened.Code != second.Code {
		t.Fatalf("stable code lost after expiry: %q -> %q", second.Code, reopened.Code)
	}
}

func TestStoreRevokeAllAndSettingsNormalization(t *testing.T) {
	store := NewStore(filepath.Join(t.TempDir(), "external-playback.json"))
	now := time.Date(2027, 1, 2, 3, 0, 0, 0, time.UTC)
	for _, id := range []string{"a", "b", "c"} {
		if _, err := store.Open(id, 7, 600, ProtocolHTTP, now); err != nil {
			t.Fatal(err)
		}
	}
	if count, err := store.RevokeAll(); err != nil || count != 3 {
		t.Fatalf("RevokeAll = %d, %v", count, err)
	}
	if len(store.List(now)) != 0 {
		t.Fatal("RevokeAll left channels behind")
	}
	if err := store.SetSettings(Settings{DefaultDurationSeconds: 42, Protocol: "ftp"}); err != nil {
		t.Fatal(err)
	}
	got := store.Settings()
	if got.DefaultDurationSeconds != DefaultDurationSeconds || got.Protocol != ProtocolHTTP {
		t.Fatalf("normalized settings = %+v", got)
	}
	if err := store.SetSettings(Settings{DefaultDurationSeconds: UnlimitedSeconds, Protocol: ProtocolHTTPS}); err != nil {
		t.Fatal(err)
	}
	reloaded := NewStore(store.path)
	if err := reloaded.Load(); err != nil {
		t.Fatal(err)
	}
	if got := reloaded.Settings(); got.DefaultDurationSeconds != UnlimitedSeconds || got.Protocol != ProtocolHTTPS {
		t.Fatalf("persisted settings = %+v", got)
	}
}
