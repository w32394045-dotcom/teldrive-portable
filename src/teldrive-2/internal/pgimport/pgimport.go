// Package pgimport moves an existing Teldrive v2 PostgreSQL dataset into the
// v3 SQLite database. It never writes to the original cluster: the old data
// directory is copied to a temporary location and PostgreSQL is started from
// that copy on a private loopback port, read, and stopped again.
package pgimport

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	tddb "github.com/tgdrive/teldrive/v2/internal/database"
)

// markerFile records that a legacy import has been attempted, so an empty old
// cluster does not trigger a PostgreSQL start on every launch.
const markerFile = "legacy-import.json"

// Report is written to the marker file and logged.
type Report struct {
	Source     string           `json:"source"`
	ImportedAt time.Time        `json:"importedAt"`
	Counts     map[string]int64 `json:"counts"`
	Skipped    []string         `json:"skipped,omitempty"`
}

// table describes one legacy table and the columns copied, in the order used
// by the SQLite schema.
type table struct {
	name    string
	columns []string
}

// Ordered parents-first. PRAGMA defer_foreign_keys makes the self-referencing
// files.parent_id constraint check at commit, so row order inside a table does
// not matter, but referenced tables still need to exist for the final check.
var tables = []table{
	{"users", []string{"user_id", "display_name", "username", "premium", "created_at", "updated_at", "role", "disabled_at"}},
	{"channels", []string{"channel_id", "user_id", "name", "selected", "health", "last_checked_at", "created_at", "updated_at"}},
	{"bots", []string{"bot_id", "user_id", "username", "token_ciphertext", "enabled", "session", "consecutive_failures", "last_error", "last_used_at", "retry_after", "created_at", "updated_at"}},
	{"bot_selection_counters", []string{"user_id", "operation", "next_value", "updated_at"}},
	{"files", []string{"id", "user_id", "parent_id", "name", "kind", "mime_type", "size", "hash_algorithm", "hash_value", "encryption", "encryption_key_version", "status", "mod_time", "generation", "created_at", "updated_at", "deleted_at"}},
	{"file_parts", []string{"file_id", "part_no", "channel_id", "message_id", "plain_size", "stored_size", "checksum", "salt", "created_at", "block_hashes"}},
	{"upload_sessions", []string{"id", "user_id", "parent_id", "name", "expected_size", "expected_hash_algorithm", "expected_hash_value", "mime_type", "mod_time", "encryption", "encryption_key_version", "conflict_policy", "part_size", "state", "file_id", "expires_at", "created_at", "updated_at", "completed_at"}},
	{"upload_parts", []string{"upload_id", "part_no", "channel_id", "message_id", "plain_size", "stored_size", "checksum", "salt", "state", "lease_token", "lease_expires_at", "last_error_code", "created_at", "updated_at", "block_hashes"}},
	{"file_shares", []string{"id", "file_id", "owner_id", "token_prefix", "token_hash", "password_hash", "expires_at", "max_downloads", "download_count", "created_at", "revoked_at", "permission"}},
	{"file_access_grants", []string{"id", "file_id", "owner_id", "grantee_id", "permission", "expires_at", "created_at", "updated_at", "revoked_at"}},
	{"file_view_states", []string{"user_id", "file_id", "viewer_kind", "position", "preferences", "bookmarks", "created_at", "updated_at"}},
	{"api_keys", []string{"id", "user_id", "name", "key_prefix", "secret_hash", "last_used_at", "expires_at", "revoked_at", "created_at"}},
	{"sessions", []string{"id", "user_id", "telegram_session", "refresh_token_hash", "expires_at", "last_used_at", "revoked_at", "created_at"}},
	{"audit_events", []string{"id", "user_id", "action", "resource_type", "resource_id", "metadata", "request_id", "created_at"}},
}

// DiscoverLegacyBundles finds old portable folders (v2.x) near where the
// program runs and in the user's Downloads folder. Each result is a folder
// containing config.toml, pgsql/bin/pg_ctl.exe and data/pgdata.
func DiscoverLegacyBundles(exeDir string) []string {
	seen := map[string]bool{}
	var found []string
	add := func(root string) {
		root = filepath.Clean(root)
		if seen[root] {
			return
		}
		seen[root] = true
		if isFile(filepath.Join(root, "config.toml")) &&
			isFile(filepath.Join(root, "pgsql", "bin", "pg_ctl.exe")) &&
			isDir(filepath.Join(root, "data", "pgdata")) {
			found = append(found, root)
		}
	}
	add(exeDir)
	add(filepath.Dir(exeDir))
	add(filepath.Join(filepath.Dir(exeDir), "teldrive-2-win64"))
	home, _ := os.UserHomeDir()
	for _, base := range []string{filepath.Join(home, "Downloads"), filepath.Join(home, "Desktop"), filepath.Join(home, "Documents")} {
		entries, err := os.ReadDir(base)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			name := strings.ToLower(entry.Name())
			if !strings.HasPrefix(name, "teldrive-2-win64") && !strings.HasPrefix(name, "teldrive-portable") {
				continue
			}
			root := filepath.Join(base, entry.Name())
			add(root)
			add(filepath.Join(root, "teldrive-2-win64"))
		}
	}
	sort.SliceStable(found, func(i, j int) bool {
		return dirModTime(filepath.Join(found[i], "data")) > dirModTime(filepath.Join(found[j], "data"))
	})
	return found
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func dirModTime(path string) int64 {
	info, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return info.ModTime().UnixNano()
}

// MaybeAutoImport imports the first legacy bundle that actually contains rows
// when the SQLite database has no users yet. It returns the report when data
// was imported, or nil when there was nothing to do. Failures are reported to
// the caller; the caller logs them and lets Teldrive start with a fresh store
// rather than refusing to run.
func MaybeAutoImport(ctx context.Context, dataDir string, legacyRoots []string, logger *slog.Logger) (*Report, error) {
	if logger == nil {
		logger = slog.Default()
	}
	marker := filepath.Join(dataDir, markerFile)
	if isFile(marker) {
		return nil, nil
	}
	dbPath := filepath.Join(dataDir, "teldrive.db")
	pool, err := tddb.Open(ctx, tddb.Config{Path: dbPath})
	if err != nil {
		return nil, fmt.Errorf("open SQLite for legacy import: %w", err)
	}
	defer pool.Close()
	if err := tddb.Migrate(ctx, pool, filepath.Join(dataDir, "backups"), logger); err != nil {
		return nil, fmt.Errorf("migrate SQLite before legacy import: %w", err)
	}
	var users int
	if err := pool.Reader().QueryRowContext(ctx, `SELECT count(*) FROM users`).Scan(&users); err != nil {
		return nil, err
	}
	if users > 0 {
		return nil, nil
	}

	var lastErr error
	attempted := false
	readableEmpty := false
	skippedRunning := false
	for _, root := range legacyRoots {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if pid, running := postmasterAlive(filepath.Join(root, "data", "pgdata")); running {
			lastErr = fmt.Errorf("%s: PostgreSQL (pid %d) is still running; stop the old Teldrive first", root, pid)
			skippedRunning = true
			logger.Warn("legacy_import.source_running", "root", root)
			continue
		}
		logger.Info("legacy_import.starting", "source", root)
		report, err := importOne(ctx, pool, root, dataDir, logger)
		if err != nil {
			lastErr = fmt.Errorf("%s: %w", root, err)
			logger.Warn("legacy_import.failed", "source", root, "error", err)
			continue
		}
		if report == nil {
			logger.Info("legacy_import.source_empty", "source", root)
			readableEmpty = true
			lastErr = nil
			continue
		}
		attempted = true
		report.Source = root
		report.ImportedAt = time.Now().UTC()
		raw, _ := json.MarshalIndent(report, "", "  ")
		_ = os.WriteFile(marker, raw, 0o644)
		return report, nil
	}
	if attempted {
		return nil, nil
	}
	// Nothing imported. Remember the check only if at least one source was
	// readable, so a transient failure (for example a cluster still in use by
	// the old program) can be retried on the next start.
	if skippedRunning && !attempted {
		// A newer old bundle is still in use: do not write the marker, so the
		// next start (after the user exits the old Teldrive) imports it.
		return nil, lastErr
	}
	if readableEmpty || lastErr == nil {
		raw, _ := json.MarshalIndent(Report{Source: "", ImportedAt: time.Now().UTC(), Counts: map[string]int64{}}, "", "  ")
		_ = os.WriteFile(marker, raw, 0o644)
	}
	return nil, lastErr
}

func postmasterAlive(pgdata string) (int, bool) {
	raw, err := os.ReadFile(filepath.Join(pgdata, "postmaster.pid"))
	if err != nil {
		return 0, false
	}
	lines := strings.Split(string(raw), "\n")
	if len(lines) == 0 {
		return 0, false
	}
	pid, err := strconv.Atoi(strings.TrimSpace(lines[0]))
	if err != nil || pid <= 0 {
		return 0, false
	}
	// On Windows os.FindProcess always succeeds; use tasklist to be certain.
	out, err := exec.Command("tasklist", "/FI", fmt.Sprintf("PID eq %d", pid), "/NH").Output()
	if err != nil {
		return pid, true
	}
	return pid, strings.Contains(string(out), strconv.Itoa(pid))
}

// ChooseLegacySource probes old bundles (newest first) and returns the first
// one whose cluster actually contains at least one user. The caller uses it to
// pair the imported rows with the config.toml (and therefore the data-key) of
// the same old bundle: each v2 extraction generated its own keys, so importing
// data from one bundle while copying another bundle's config would leave the
// stored Telegram sessions undecryptable.
func ChooseLegacySource(ctx context.Context, roots []string, dataDir string, logger *slog.Logger) string {
	if logger == nil {
		logger = slog.Default()
	}
	for _, root := range roots {
		if ctx.Err() != nil {
			return ""
		}
		if _, running := postmasterAlive(filepath.Join(root, "data", "pgdata")); running {
			continue
		}
		users, err := probeUsers(ctx, root, dataDir, logger)
		if err != nil {
			logger.Warn("legacy_import.probe_failed", "source", root, "error", err)
			continue
		}
		logger.Info("legacy_import.probed", "source", root, "users", users)
		if users > 0 {
			return root
		}
	}
	return ""
}

func probeUsers(ctx context.Context, root, dataDir string, logger *slog.Logger) (int64, error) {
	binDir := filepath.Join(root, "pgsql", "bin")
	pgCtl := filepath.Join(binDir, "pg_ctl.exe")
	workDir := filepath.Join(dataDir, "tmp", "legacy-probe-"+time.Now().UTC().Format("20060102-150405"))
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		return 0, err
	}
	defer os.RemoveAll(workDir)
	copyData := filepath.Join(workDir, "pgdata")
	if err := copyTree(filepath.Join(root, "data", "pgdata"), copyData); err != nil {
		return 0, fmt.Errorf("copy legacy cluster: %w", err)
	}
	_ = os.Remove(filepath.Join(copyData, "postmaster.pid"))
	_ = os.Remove(filepath.Join(copyData, "postmaster.opts"))
	port, err := freePort()
	if err != nil {
		return 0, err
	}
	logPath := filepath.Join(workDir, "postgres.log")
	if err := startTempPG(ctx, pgCtl, copyData, logPath, workDir, port); err != nil {
		return 0, err
	}
	defer func() {
		stopCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		stop := exec.CommandContext(stopCtx, pgCtl, "-D", copyData, "-m", "fast", "-w", "stop")
		stop.Env = append(os.Environ(), "PGUSER=postgres")
		if _, err := stop.CombinedOutput(); err != nil {
			logger.Warn("legacy_import.probe_stop_failed", "error", err)
		}
	}()
	conn, err := pgx.Connect(ctx, fmt.Sprintf("postgres://postgres@127.0.0.1:%d/teldrive?sslmode=disable", port))
	if err != nil {
		return 0, err
	}
	defer conn.Close(context.Background())
	schema := "teldrive"
	for _, candidate := range []string{"teldrive", "public"} {
		var exists bool
		if err := conn.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM information_schema.tables WHERE table_schema = $1 AND table_name = 'users')`, candidate).Scan(&exists); err == nil && exists {
			schema = candidate
			break
		}
	}
	var users int64
	if err := conn.QueryRow(ctx, "SELECT count(*) FROM "+quoteIdent(schema)+".users").Scan(&users); err != nil {
		return 0, err
	}
	return users, nil
}

// importOne copies the old cluster, starts it on a private port, copies every
// known table into SQLite inside one transaction, verifies counts, and stops
// the temporary server.
func importOne(ctx context.Context, pool *tddb.Pool, root, dataDir string, logger *slog.Logger) (*Report, error) {
	srcData := filepath.Join(root, "data", "pgdata")
	binDir := filepath.Join(root, "pgsql", "bin")
	pgCtl := filepath.Join(binDir, "pg_ctl.exe")
	workDir := filepath.Join(dataDir, "tmp", "legacy-pg-"+time.Now().UTC().Format("20060102-150405"))
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		return nil, err
	}
	defer os.RemoveAll(workDir)
	copyData := filepath.Join(workDir, "pgdata")
	if err := copyTree(srcData, copyData); err != nil {
		return nil, fmt.Errorf("copy legacy cluster: %w", err)
	}
	// A copied pid file would make PostgreSQL refuse to start.
	_ = os.Remove(filepath.Join(copyData, "postmaster.pid"))
	_ = os.Remove(filepath.Join(copyData, "postmaster.opts"))

	port, err := freePort()
	if err != nil {
		return nil, err
	}
	logPath := filepath.Join(workDir, "postgres.log")
	if err := startTempPG(ctx, pgCtl, copyData, logPath, workDir, port); err != nil {
		return nil, err
	}
	defer func() {
		stopCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		stop := exec.CommandContext(stopCtx, pgCtl, "-D", copyData, "-m", "fast", "-w", "stop")
		stop.Env = append(os.Environ(), "PGUSER=postgres")
		if out, err := stop.CombinedOutput(); err != nil {
			logger.Warn("legacy_import.stop_failed", "error", err, "output", strings.TrimSpace(string(out)))
		}
	}()

	dsn := fmt.Sprintf("postgres://postgres@127.0.0.1:%d/teldrive?sslmode=disable", port)
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return nil, fmt.Errorf("connect temporary PostgreSQL: %w", err)
	}
	defer conn.Close(context.Background())

	// Which schema holds the tables? v2 used "teldrive"; some manual setups use public.
	schema := "teldrive"
	for _, candidate := range []string{"teldrive", "public"} {
		var exists bool
		if err := conn.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM information_schema.tables WHERE table_schema = $1 AND table_name = 'users')`, candidate).Scan(&exists); err == nil && exists {
			schema = candidate
			break
		}
	}

	tx, err := pool.Writer().BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `PRAGMA defer_foreign_keys = ON`); err != nil {
		return nil, err
	}

	report := &Report{Counts: map[string]int64{}}
	total := int64(0)
	for _, spec := range tables {
		var exists bool
		if err := conn.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM information_schema.tables WHERE table_schema = $1 AND table_name = $2)`, schema, spec.name).Scan(&exists); err != nil {
			return nil, err
		}
		if !exists {
			report.Skipped = append(report.Skipped, spec.name+" (missing in source)")
			continue
		}
		quoted := make([]string, len(spec.columns))
		placeholders := make([]string, len(spec.columns))
		for i, col := range spec.columns {
			quoted[i] = quoteIdent(col)
			placeholders[i] = "?"
		}
		selectSQL := fmt.Sprintf("SELECT %s FROM %s.%s", strings.Join(quoted, ", "), quoteIdent(schema), quoteIdent(spec.name))
		insertSQL := fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)", quoteIdent(spec.name), strings.Join(quoted, ", "), strings.Join(placeholders, ", "))

		rows, err := conn.Query(ctx, selectSQL)
		if err != nil {
			report.Skipped = append(report.Skipped, spec.name+" ("+err.Error()+")")
			continue
		}
		var count int64
		for rows.Next() {
			values, err := rows.Values()
			if err != nil {
				rows.Close()
				return nil, fmt.Errorf("read %s: %w", spec.name, err)
			}
			args := make([]any, len(values))
			for i, value := range values {
				args[i] = normalizeValue(value)
			}
			if _, err := tx.ExecContext(ctx, insertSQL, args...); err != nil {
				rows.Close()
				return nil, fmt.Errorf("insert %s row %d: %w", spec.name, count+1, err)
			}
			count++
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("iterate %s: %w", spec.name, err)
		}
		if count > 0 {
			report.Counts[spec.name] = count
			total += count
		}
	}
	if total == 0 {
		_ = tx.Rollback()
		return nil, nil
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit imported rows: %w", err)
	}

	// Verify counts against the copy we just read.
	for name, want := range report.Counts {
		var got int64
		if err := pool.Reader().QueryRowContext(ctx, "SELECT count(*) FROM "+quoteIdent(name)).Scan(&got); err != nil {
			return nil, fmt.Errorf("verify %s: %w", name, err)
		}
		if got != want {
			return nil, fmt.Errorf("row count mismatch for %s: imported %d, stored %d", name, want, got)
		}
	}
	logger.Info("legacy_import.completed", "source", root, "tables", len(report.Counts), "rows", total)
	return report, nil
}

// startTempPG runs `pg_ctl start` for a throw-away copy of an old cluster.
// Its stdout/stderr go to a FILE, never an OS pipe: the PostgreSQL server
// children inherit the handle and would keep a pipe open forever, making
// CombinedOutput (and therefore the launcher) hang after the server is ready.
func startTempPG(ctx context.Context, pgCtl, dataDir, logPath, workDir string, port int) error {
	ctlOut := filepath.Join(workDir, "pgctl-start.log")
	outFile, err := os.OpenFile(ctlOut, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	defer outFile.Close()
	start := exec.CommandContext(ctx, pgCtl, "-D", dataDir, "-l", logPath, "-o",
		fmt.Sprintf("-p %d -c listen_addresses=127.0.0.1 -c fsync=off", port), "-w", "start")
	start.Env = append(os.Environ(), "PGUSER=postgres")
	start.Stdout = outFile
	start.Stderr = outFile
	if err := start.Run(); err != nil {
		outBytes, _ := os.ReadFile(ctlOut)
		logTail, _ := os.ReadFile(logPath)
		return fmt.Errorf("start temporary PostgreSQL: %v (%s) %s", err, strings.TrimSpace(string(outBytes)), tail(string(logTail), 400))
	}
	return nil
}

// normalizeValue converts pgx driver values into what the SQLite writer
// accepts. UUIDs become canonical text; everything else already has a Go type
// database/sql understands (time.Time is formatted by our driver wrapper).
func normalizeValue(value any) any {
	switch typed := value.(type) {
	case [16]byte:
		return uuid.UUID(typed).String()
	case [4]byte:
		return int64(typed[0])<<24 | int64(typed[1])<<16 | int64(typed[2])<<8 | int64(typed[3])
	case int16:
		return int64(typed)
	case int8:
		return int64(typed)
	case float32:
		return float64(typed)
	case []byte:
		return typed
	default:
		return value
	}
}

func quoteIdent(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if !d.Type().IsRegular() {
			return nil
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			return err
		}
		if _, err := io.Copy(out, in); err != nil {
			out.Close()
			return err
		}
		return out.Close()
	})
}

func freePort() (int, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port, nil
}

func tail(s string, n int) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n"))
	if len(s) <= n {
		return s
	}
	return s[len(s)-n:]
}

// dsnFor is kept separate for tests/documentation of the connection form.
func dsnFor(port int) string {
	return (&url.URL{Scheme: "postgres", User: url.User("postgres"), Host: net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), Path: "/teldrive", RawQuery: "sslmode=disable"}).String()
}

var _ = errors.New
