package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/pflag"
)

func TestDefaultsUseFixedDataDirectory(t *testing.T) {
	cfg := Default()
	if strings.TrimSpace(cfg.DataDir) == "" {
		t.Fatal("data-dir default must not be empty")
	}
	if cfg.HTTP.Address != "127.0.0.1:18787" {
		t.Fatalf("http address default = %q", cfg.HTTP.Address)
	}
	if cfg.Database.Path != "" {
		t.Fatalf("database path default = %q, want empty (resolved to <data-dir>/teldrive.db)", cfg.Database.Path)
	}
}

func TestValidateRequiresDataKey(t *testing.T) {
	cfg := Default()
	cfg.Security.DataKey = ""
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "data-key") {
		t.Fatalf("Validate() = %v, want data-key complaint", err)
	}
}

func TestLoadReadsFileAndEnvironment(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.toml")
	content := strings.Join([]string{
		"[http]",
		`address = "127.0.0.1:19001"`,
		"[security]",
		`signing-key = "0123456789012345678901234567890123456789"`,
		`data-key = "file-data-key"`,
		"[database]",
		`path = "` + filepath.ToSlash(filepath.Join(dir, "file.db")) + `"`,
		`max-readers = 4`,
	}, "\n") + "\n"
	if err := os.WriteFile(configPath, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TELDRIVE_HTTP_ADDRESS", "127.0.0.1:19002")

	flags := pflag.NewFlagSet("teldrive", pflag.ContinueOnError)
	loader := NewLoader()
	loader.RegisterFlags(flags)
	if err := flags.Set("config", configPath); err != nil {
		t.Fatal(err)
	}
	cfg, err := loader.Load(flags)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.HTTP.Address != "127.0.0.1:19002" {
		t.Fatalf("environment override ignored: address = %q", cfg.HTTP.Address)
	}
	if cfg.Database.MaxReaders != 4 {
		t.Fatalf("max-readers = %d, want 4", cfg.Database.MaxReaders)
	}
	if !strings.HasSuffix(filepath.ToSlash(cfg.Database.Path), "/file.db") {
		t.Fatalf("database path = %q", cfg.Database.Path)
	}
	if cfg.Security.DataKey != "file-data-key" {
		t.Fatalf("data key not loaded from file")
	}
}

func TestLoadIgnoresLegacyPostgresKeys(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.toml")
	content := strings.Join([]string{
		"[database]",
		`schema = "teldrive"`,
		`url = "postgres://postgres@127.0.0.1:5433/teldrive?sslmode=disable"`,
		`max-connections = 25`,
		`auto-migrate-legacy = true`,
		"[security]",
		`signing-key = "0123456789012345678901234567890123456789"`,
		`data-key = "legacy-data-key"`,
	}, "\n") + "\n"
	if err := os.WriteFile(configPath, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	flags := pflag.NewFlagSet("teldrive", pflag.ContinueOnError)
	loader := NewLoader()
	loader.RegisterFlags(flags)
	if err := flags.Set("config", configPath); err != nil {
		t.Fatal(err)
	}
	cfg, err := loader.Load(flags)
	if err != nil {
		t.Fatalf("a v2 config with [database] PostgreSQL keys must still load: %v", err)
	}
	if cfg.Security.DataKey != "legacy-data-key" {
		t.Fatal("data key lost while reading legacy config")
	}
	if cfg.Database.Path != "" {
		t.Fatalf("legacy url leaked into path: %q", cfg.Database.Path)
	}
}

func TestLoadAcceptsLegacyDownloadPoolSwitch(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.toml")
	content := strings.Join([]string{
		"[security]",
		`signing-key = "0123456789012345678901234567890123456789"`,
		`data-key = "legacy-data-key"`,
		"[telegram]",
		`download-client-pool = false`,
		`download-read-buffers = 48`,
		`download-read-parallel = 6`,
	}, "\n") + "\n"
	if err := os.WriteFile(configPath, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	flags := pflag.NewFlagSet("teldrive", pflag.ContinueOnError)
	loader := NewLoader()
	loader.RegisterFlags(flags)
	if err := flags.Set("config", configPath); err != nil {
		t.Fatal(err)
	}
	cfg, err := loader.Load(flags)
	if err != nil {
		t.Fatalf("a config written with the retired download pool switch must still load: %v", err)
	}
	if cfg.Telegram.DownloadReadBuffers != 48 || cfg.Telegram.DownloadReadParallel != 6 {
		t.Fatalf("download tuning = buffers:%d parallel:%d, want 48/6", cfg.Telegram.DownloadReadBuffers, cfg.Telegram.DownloadReadParallel)
	}
}
