// Package datadir resolves the single fixed directory that holds Teldrive's
// durable state: the SQLite database, backups, logs, settings and LAN device
// registry. Data must never live inside the extracted program folder, so that
// replacing or moving the executable (or unzipping a new release next to it)
// cannot touch the user's files or logins.
package datadir

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

// EnvVar overrides the data directory for a single launch.
const EnvVar = "TELDRIVE_DATA_DIR"

var (
	mu       sync.RWMutex
	override string
)

// Set pins the data directory for this process. It creates the directory but
// never touches existing contents.
func Set(dir string) error {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return nil
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(abs, 0o755); err != nil {
		return err
	}
	mu.Lock()
	override = abs
	mu.Unlock()
	return nil
}

// Reset clears the pinned directory (tests only).
func Reset() {
	mu.Lock()
	override = ""
	mu.Unlock()
}

// Explicit returns the directory chosen by the launcher or the environment,
// or "" when neither asked for one.
func Explicit() string {
	mu.RLock()
	value := override
	mu.RUnlock()
	if value != "" {
		return value
	}
	if env := strings.TrimSpace(os.Getenv(EnvVar)); env != "" {
		if abs, err := filepath.Abs(env); err == nil {
			return abs
		}
		return env
	}
	return ""
}

// Default is where Teldrive keeps data when nothing overrides it:
// %LOCALAPPDATA%\Teldrive on Windows, ~/.teldrive elsewhere.
func Default() string {
	if explicit := Explicit(); explicit != "" {
		return explicit
	}
	if runtime.GOOS == "windows" {
		if local := strings.TrimSpace(os.Getenv("LOCALAPPDATA")); local != "" {
			return filepath.Join(local, "Teldrive")
		}
		if configDir, err := os.UserConfigDir(); err == nil && configDir != "" {
			return filepath.Join(configDir, "Teldrive")
		}
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return "teldrive-data"
	}
	return filepath.Join(home, ".teldrive")
}

// Dir resolves the active data directory, pinned override first.
func Dir() string { return Default() }

// Path joins parts onto the active data directory.
func Path(parts ...string) string {
	return filepath.Join(append([]string{Dir()}, parts...)...)
}
