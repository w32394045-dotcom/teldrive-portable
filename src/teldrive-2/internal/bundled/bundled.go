// Package bundled holds the pieces of the portable launcher that are not
// specific to one platform: first-run configuration, where the data directory
// lives, choosing a free port, finding an already-running instance and opening
// the browser. PostgreSQL and the native window shell are gone; the database is
// an in-process SQLite file that needs no preparation.
package bundled

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/tgdrive/teldrive/v2/internal/datadir"
)

const (
	// SigningKeyPlaceholder and DataKeyPlaceholder mark a config that has never
	// been started. The distributed template ships them so no two installs share
	// keys; the first run replaces them with fresh randomness.
	SigningKeyPlaceholder = "__SIGNING_KEY__"
	DataKeyPlaceholder    = "__DATA_KEY__"

	signingKeyBytes = 36 // 48 base64 characters
	dataKeyBytes    = 32 // 44 base64 characters
)

// Layout is the on-disk shape of a v3 installation. Programs live wherever the
// user put them; state lives in DataDir, outside every program folder.
type Layout struct {
	// Root is the folder containing teldrive.exe (or the install directory).
	Root string
	// DataDir holds teldrive.db, config.toml, logs, backups, settings.
	DataDir string
	// ConfigPath is DataDir/config.toml.
	ConfigPath string
}

// Detect builds the v3 layout for the running executable. Unlike v2 it never
// depends on a PostgreSQL folder being present: any copy of teldrive.exe can
// start, and it always uses the fixed per-user data directory.
func Detect(root string) (Layout, bool) {
	dataDir := datadir.Dir()
	layout := Layout{
		Root:       root,
		DataDir:    dataDir,
		ConfigPath: filepath.Join(dataDir, "config.toml"),
	}
	if strings.TrimSpace(root) == "" {
		return layout, false
	}
	return layout, true
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// DefaultConfigTemplate is written on first run. Every other setting falls back
// to the built-in defaults, so the file stays short and readable.
const DefaultConfigTemplate = `# Teldrive v3 configuration. Generated on first run; edit and restart to apply.
# Data lives in the fixed data directory (default: %LOCALAPPDATA%\Teldrive).

[http]
address = "127.0.0.1:18787"

[security]
# Randomly generated per installation. Keep them: changing data-key makes
# previously stored Telegram credentials unreadable.
signing-key = "__SIGNING_KEY__"
data-key = "__DATA_KEY__"

[telegram]
backend = "remote"
app-id = 2496
app-hash = "8da85b0d5bfe62527e5b244c209159c3"
`

// EnsureConfig makes sure a config file exists in the data directory. A config
// from an older portable bundle next to the executable is adopted once (copied,
// never moved), so existing keys and settings carry over. It returns a short
// description of what happened: "existing", "migrated", or "created".
func EnsureConfig(configPath string, legacyCandidates ...string) (string, error) {
	if isFile(configPath) {
		return "existing", nil
	}
	if err := os.MkdirAll(filepath.Dir(configPath), 0o755); err != nil {
		return "", fmt.Errorf("create config directory: %w", err)
	}
	for _, legacy := range legacyCandidates {
		if strings.TrimSpace(legacy) == "" {
			continue
		}
		if same, _ := filepath.Abs(legacy); same == configPath {
			continue
		}
		raw, err := os.ReadFile(legacy)
		if err != nil {
			continue
		}
		if err := writeFileAtomic(configPath, raw, 0o600); err != nil {
			return "", fmt.Errorf("adopt legacy config: %w", err)
		}
		return "migrated", nil
	}
	if err := writeFileAtomic(configPath, []byte(DefaultConfigTemplate), 0o600); err != nil {
		return "", fmt.Errorf("write default config: %w", err)
	}
	return "created", nil
}

func writeFileAtomic(path string, data []byte, mode os.FileMode) error {
	temporary := path + ".tmp"
	if err := os.WriteFile(temporary, data, mode); err != nil {
		return err
	}
	if err := os.Rename(temporary, path); err != nil {
		_ = os.Remove(temporary)
		return err
	}
	return nil
}

// EnsureKeys replaces the first-run key placeholders in config.toml. It reports
// whether it wrote anything, and refuses to leave a placeholder behind.
func EnsureKeys(configPath string) (bool, error) {
	raw, err := os.ReadFile(configPath)
	if err != nil {
		return false, fmt.Errorf("read config: %w", err)
	}
	needsSigning := bytes.Contains(raw, []byte(SigningKeyPlaceholder))
	needsData := bytes.Contains(raw, []byte(DataKeyPlaceholder))
	if !needsSigning && !needsData {
		return false, nil
	}

	secrets := make([]byte, signingKeyBytes+dataKeyBytes)
	if _, err := rand.Read(secrets); err != nil {
		return false, fmt.Errorf("generate keys: %w", err)
	}
	updated := raw
	if needsSigning {
		key := base64.StdEncoding.EncodeToString(secrets[:signingKeyBytes])
		updated = bytes.ReplaceAll(updated, []byte(SigningKeyPlaceholder), []byte(key))
	}
	if needsData {
		key := base64.StdEncoding.EncodeToString(secrets[signingKeyBytes:])
		updated = bytes.ReplaceAll(updated, []byte(DataKeyPlaceholder), []byte(key))
	}
	if bytes.Contains(updated, []byte(SigningKeyPlaceholder)) || bytes.Contains(updated, []byte(DataKeyPlaceholder)) {
		return false, fmt.Errorf("config still contains key placeholders after generation: %s", configPath)
	}
	info, err := os.Stat(configPath)
	if err != nil {
		return false, err
	}
	if err := writeFileAtomic(configPath, updated, info.Mode().Perm()); err != nil {
		return false, fmt.Errorf("write config: %w", err)
	}
	return true, nil
}

// Launcher owns the per-process view of the portable launcher: where the
// server listens, where a previous run recorded its port, and the browser.
type Launcher struct {
	layout   Layout
	out      io.Writer
	logger   *slog.Logger
	httpAddr string
}

func New(layout Layout, out io.Writer, logger *slog.Logger) *Launcher {
	if logger == nil {
		logger = slog.Default()
	}
	if out == nil {
		out = io.Discard
	}
	return &Launcher{layout: layout, out: out, logger: logger}
}

// SetHTTPAddress records where the server will listen, for the browser and the
// already-running check.
func (l *Launcher) SetHTTPAddress(address string) { l.httpAddr = address }

// OpenBrowserWhenReady waits for the server to answer and then opens the default
// browser. Failures are logged, never fatal: the URL is printed either way.
func (l *Launcher) OpenBrowserWhenReady(ctx context.Context, url string) {
	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		if ctx.Err() != nil {
			return
		}
		if probeErr := probe(ctx, url+"/health/live"); probeErr == nil {
			if err := OpenBrowser(url); err != nil {
				l.logger.Warn("launcher.browser.open_failed", "error", err, "url", url)
			}
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(200 * time.Millisecond):
		}
	}
	l.logger.Warn("launcher.browser.timeout", "url", url)
}

func probe(ctx context.Context, url string) error {
	requestCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(requestCtx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	response, err := (&http.Client{Timeout: 2 * time.Second}).Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, response.Body)
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("status %d", response.StatusCode)
	}
	return nil
}

// OpenBrowser hands url to the platform's default browser without waiting for it.
func OpenBrowser(url string) error {
	var command *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		command = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		command = exec.Command("open", url)
	default:
		command = exec.Command("xdg-open", url)
	}
	if err := command.Start(); err != nil {
		return err
	}
	return command.Process.Release()
}
