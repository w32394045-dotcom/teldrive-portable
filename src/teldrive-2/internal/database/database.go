// Package database owns the embedded SQLite store that replaced PostgreSQL.
//
// One file on local disk is the whole database. Writes go through a single
// connection (SQLite allows one writer at a time anyway); reads use a small
// pool of reader connections under WAL, so browsing, search and WebDAV reads
// never queue behind a metadata write.
package database

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	sqlite "modernc.org/sqlite"

	sqlitemigrations "github.com/tgdrive/teldrive/v2/db/sqlite"
)

// TimeLayout is the on-disk text format for every TIMESTAMPTZ column. It is
// fixed width, always UTC, and parseable by pgtype.Timestamptz, so plain text
// ordering equals chronological ordering.
const TimeLayout = "2006-01-02 15:04:05.000000000+00:00"

const driverName = "teldrive-sqlite"

var (
	registerOnce sync.Once
	baseDriver   *sqlite.Driver
)

// Config controls how the database file is opened.
type Config struct {
	// Path is the SQLite database file. ":memory:" is only useful for
	// throwaway single-connection tests.
	Path string `koanf:"path" default:"" description:"SQLite database file path; empty uses <data-dir>/teldrive.db"`
	// MaxReaders is the size of the read-only connection pool. Defaults to 8.
	MaxReaders int `koanf:"max-readers" default:"8" validate:"gte=1" description:"Read-only SQLite connections for concurrent browsing and search"`
	// BusyTimeout is how long a statement waits for a lock. Defaults to 10s.
	BusyTimeout time.Duration `koanf:"busy-timeout" default:"10s" validate:"gte=0" description:"How long a statement waits for the database write lock"`
}

// ErrNoRows mirrors database/sql's sentinel so callers can keep using one
// spelling for "not found".
var ErrNoRows = sql.ErrNoRows

// TxOptions exists so call sites written against pgx keep compiling; SQLite
// only supports the default deferred/immediate transaction behaviour.
type TxOptions struct {
	ReadOnly bool
}

func registerDriver() {
	registerOnce.Do(func() {
		baseDriver = &sqlite.Driver{}
		mustRegisterScalar("td_now", 0, func(*sqlite.FunctionContext, []driver.Value) (driver.Value, error) {
			return time.Now().UTC().Format(TimeLayout), nil
		})
		mustRegisterScalar("td_now_plus", 1, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
			secs, _ := args[0].(int64)
			return time.Now().UTC().Add(time.Duration(secs) * time.Second).Format(TimeLayout), nil
		})
		mustRegisterScalar("td_uuid", 0, func(*sqlite.FunctionContext, []driver.Value) (driver.Value, error) {
			return uuid.NewString(), nil
		})
		mustRegisterScalar("td_similarity", 2, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
			return trigramSimilarity(asString(args[0]), asString(args[1])), nil
		})
		mustRegisterScalar("td_regexp", 2, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
			pattern, value := asString(args[0]), asString(args[1])
			if regexpMatch(pattern, value) {
				return int64(1), nil
			}
			return int64(0), nil
		})
		mustRegisterScalar("td_b64decode", 1, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
			decoded, err := base64.StdEncoding.DecodeString(asString(args[0]))
			if err != nil {
				return nil, err
			}
			return decoded, nil
		})
		sql.Register(driverName, &timeFormattingDriver{base: baseDriver})
	})
}

func mustRegisterScalar(name string, nArgs int32, fn func(*sqlite.FunctionContext, []driver.Value) (driver.Value, error)) {
	if err := baseDriver.RegisterScalarFunction(name, nArgs, fn); err != nil {
		panic(fmt.Sprintf("register sqlite function %s: %v", name, err))
	}
}

func asString(v driver.Value) string {
	switch t := v.(type) {
	case string:
		return t
	case []byte:
		return string(t)
	case nil:
		return ""
	default:
		return fmt.Sprint(t)
	}
}

var regexCache = struct {
	mu    sync.Mutex
	items map[string]*regexp.Regexp
}{items: map[string]*regexp.Regexp{}}

func regexpMatch(pattern, value string) bool {
	regexCache.mu.Lock()
	re := regexCache.items[pattern]
	if re == nil {
		if len(regexCache.items) > 256 {
			regexCache.items = map[string]*regexp.Regexp{}
		}
		compiled, err := regexp.Compile("(?i)" + pattern)
		if err != nil {
			regexCache.mu.Unlock()
			return false
		}
		regexCache.items[pattern] = compiled
		re = compiled
	}
	regexCache.mu.Unlock()
	return re.MatchString(value)
}

func trigramSet(s string) map[string]struct{} {
	runes := []rune("  " + strings.ToLower(strings.TrimSpace(s)) + "  ")
	set := map[string]struct{}{}
	for i := 0; i+3 <= len(runes); i++ {
		gram := string(runes[i : i+3])
		if gram == "   " {
			continue
		}
		set[gram] = struct{}{}
	}
	return set
}

func trigramSimilarity(a, b string) float64 {
	sa, sb := trigramSet(a), trigramSet(b)
	if len(sa) == 0 || len(sb) == 0 {
		return 0
	}
	shared := 0
	for gram := range sa {
		if _, ok := sb[gram]; ok {
			shared++
		}
	}
	total := len(sa) + len(sb) - shared
	if total == 0 {
		return 0
	}
	return float64(shared) / float64(total)
}

// ---------------------------------------------------------------------------
// Driver wrapper: database/sql gives drivers time.Time arguments for any
// pgtype.Timestamptz value. modernc would write Go's time.String() layout,
// which pgtype cannot read back and which does not sort chronologically, so
// every time argument is rewritten to TimeLayout here.
// ---------------------------------------------------------------------------

type timeFormattingDriver struct{ base *sqlite.Driver }

func (d *timeFormattingDriver) Open(name string) (driver.Conn, error) {
	conn, err := d.base.Open(name)
	if err != nil {
		return nil, err
	}
	return &timeFormattingConn{Conn: conn}, nil
}

type timeFormattingConn struct{ driver.Conn }

func normalizeArgs(args []driver.NamedValue) []driver.NamedValue {
	out := make([]driver.NamedValue, len(args))
	for i, arg := range args {
		if tm, ok := arg.Value.(time.Time); ok {
			arg.Value = tm.UTC().Format(TimeLayout)
		}
		out[i] = arg
	}
	return out
}

func (c *timeFormattingConn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	return c.Conn.(driver.ExecerContext).ExecContext(ctx, query, normalizeArgs(args))
}

func (c *timeFormattingConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	return c.Conn.(driver.QueryerContext).QueryContext(ctx, query, normalizeArgs(args))
}

func (c *timeFormattingConn) PrepareContext(ctx context.Context, query string) (driver.Stmt, error) {
	stmt, err := c.Conn.(driver.ConnPrepareContext).PrepareContext(ctx, query)
	if err != nil {
		return nil, err
	}
	return &timeFormattingStmt{Stmt: stmt}, nil
}

type timeFormattingStmt struct{ driver.Stmt }

func (s *timeFormattingStmt) ExecContext(ctx context.Context, args []driver.NamedValue) (driver.Result, error) {
	return s.Stmt.(driver.StmtExecContext).ExecContext(ctx, normalizeArgs(args))
}

func (s *timeFormattingStmt) QueryContext(ctx context.Context, args []driver.NamedValue) (driver.Rows, error) {
	return s.Stmt.(driver.StmtQueryContext).QueryContext(ctx, normalizeArgs(args))
}

// ---------------------------------------------------------------------------
// Pool
// ---------------------------------------------------------------------------

// Pool is the database handle handed to every service. It exposes the
// database/sql style methods sqlc-generated code needs plus pgx-flavoured
// convenience methods used by handwritten callers.
type Pool struct {
	write *sql.DB
	read  *sql.DB
	cfg   Config
}

func buildDSN(path string, cfg Config, reader bool) string {
	timeoutMs := cfg.BusyTimeout.Milliseconds()
	if timeoutMs <= 0 {
		timeoutMs = 10000
	}
	params := []string{
		"_pragma=busy_timeout(" + fmt.Sprint(timeoutMs) + ")",
		"_pragma=foreign_keys(1)",
		"_pragma=synchronous(NORMAL)",
		"_pragma=temp_store(MEMORY)",
	}
	if reader {
		params = append(params, "_pragma=query_only(1)")
	} else {
		params = append(params, "_pragma=journal_mode(WAL)", "_txlock=immediate")
	}
	return "file:" + filepath.ToSlash(path) + "?" + strings.Join(params, "&")
}

// Open opens (creating if needed) the SQLite database file. It verifies the
// file is usable with a ping; it never creates schema and never resets data.
func Open(ctx context.Context, cfg Config) (*Pool, error) {
	registerDriver()
	if strings.TrimSpace(cfg.Path) == "" {
		return nil, errors.New("database path is required")
	}
	if cfg.MaxReaders <= 0 {
		cfg.MaxReaders = 8
	}
	if cfg.BusyTimeout <= 0 {
		cfg.BusyTimeout = 10 * time.Second
	}
	if cfg.Path != ":memory:" {
		if err := os.MkdirAll(filepath.Dir(cfg.Path), 0o755); err != nil {
			return nil, fmt.Errorf("create database directory: %w", err)
		}
	}

	write, err := sql.Open(driverName, buildDSN(cfg.Path, cfg, false))
	if err != nil {
		return nil, fmt.Errorf("open database writer: %w", err)
	}
	write.SetMaxOpenConns(1)
	write.SetMaxIdleConns(1)
	write.SetConnMaxLifetime(0)

	read, err := sql.Open(driverName, buildDSN(cfg.Path, cfg, true))
	if err != nil {
		write.Close()
		return nil, fmt.Errorf("open database reader: %w", err)
	}
	read.SetMaxOpenConns(cfg.MaxReaders)
	read.SetMaxIdleConns(cfg.MaxReaders)
	read.SetConnMaxLifetime(0)

	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := write.PingContext(pingCtx); err != nil {
		write.Close()
		read.Close()
		return nil, fmt.Errorf("open database %s: %w", cfg.Path, err)
	}
	return &Pool{write: write, read: read, cfg: cfg}, nil
}

// Path returns the database file path.
func (p *Pool) Path() string { return p.cfg.Path }

// Writer returns the single write connection pool.
func (p *Pool) Writer() *sql.DB { return p.write }

// Reader returns the read-only connection pool.
func (p *Pool) Reader() *sql.DB { return p.read }

// Close checkpoints the WAL where possible and closes both handles.
func (p *Pool) Close() error {
	if p == nil {
		return nil
	}
	if p.write != nil && p.cfg.Path != ":memory:" {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		_, _ = p.write.ExecContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)")
		cancel()
	}
	var firstErr error
	if p.read != nil {
		if err := p.read.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if p.write != nil {
		if err := p.write.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// Ping verifies the database accepts queries.
func (p *Pool) Ping(ctx context.Context) error {
	return p.write.PingContext(ctx)
}

func trimQuery(query string) string {
	s := strings.TrimSpace(query)
	for strings.HasPrefix(s, "--") || strings.HasPrefix(s, "/*") {
		if strings.HasPrefix(s, "--") {
			if i := strings.IndexByte(s, '\n'); i >= 0 {
				s = strings.TrimSpace(s[i+1:])
				continue
			}
			return ""
		}
		if i := strings.Index(s, "*/"); i >= 0 {
			s = strings.TrimSpace(s[i+2:])
			continue
		}
		return ""
	}
	return s
}

// readQuery reports whether a statement can be served by the read pool.
func readQuery(query string) bool {
	s := strings.ToUpper(trimQuery(query))
	switch {
	case strings.HasPrefix(s, "SELECT"), strings.HasPrefix(s, "PRAGMA"), strings.HasPrefix(s, "EXPLAIN"), strings.HasPrefix(s, "VALUES"):
		return true
	case strings.HasPrefix(s, "WITH"):
		// A CTE may end in UPDATE/INSERT/DELETE with RETURNING; route those
		// to the writer.
		padded := " " + strings.Join(strings.Fields(s), " ") + " "
		for _, verb := range []string{" UPDATE ", " INSERT ", " DELETE ", " REPLACE "} {
			if strings.Contains(padded, verb) {
				return false
			}
		}
		return strings.Contains(padded, " SELECT ")
	default:
		return false
	}
}

func (p *Pool) handle(query string) *sql.DB {
	if readQuery(query) {
		return p.read
	}
	return p.write
}

// ExecContext implements sqlc's DBTX.
func (p *Pool) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	return p.write.ExecContext(ctx, query, args...)
}

// QueryContext implements sqlc's DBTX.
func (p *Pool) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	return p.handle(query).QueryContext(ctx, query, args...)
}

// QueryRowContext implements sqlc's DBTX.
func (p *Pool) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	return p.handle(query).QueryRowContext(ctx, query, args...)
}

// PrepareContext implements sqlc's DBTX (statements run on the writer).
func (p *Pool) PrepareContext(ctx context.Context, query string) (*sql.Stmt, error) {
	return p.write.PrepareContext(ctx, query)
}

// Exec runs a statement on the writer and returns sql.Result.
func (p *Pool) Exec(ctx context.Context, query string, args ...any) (sql.Result, error) {
	return p.write.ExecContext(ctx, query, args...)
}

// Query runs a possibly-read statement on the appropriate pool.
func (p *Pool) Query(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	return p.handle(query).QueryContext(ctx, query, args...)
}

// QueryRow runs a row query on the appropriate pool.
func (p *Pool) QueryRow(ctx context.Context, query string, args ...any) *sql.Row {
	return p.handle(query).QueryRowContext(ctx, query, args...)
}

// BeginTx starts a write transaction on the single writer connection.
func (p *Pool) BeginTx(ctx context.Context, _ TxOptions) (*Tx, error) {
	tx, err := p.write.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	return &Tx{tx: tx}, nil
}

// Begin is an alias for BeginTx with default options.
func (p *Pool) Begin(ctx context.Context) (*Tx, error) { return p.BeginTx(ctx, TxOptions{}) }

// Acquire returns a logical connection handle. It does not pin a physical
// connection: advisory locks are in-process and the writer pool serialises
// transactions itself, so a handle never starves other work.
func (p *Pool) Acquire(ctx context.Context) (*Conn, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return &Conn{pool: p}, nil
}

// Backup writes a consistent snapshot of the live database to dest using
// VACUUM INTO. The destination must not exist.
func (p *Pool) Backup(ctx context.Context, dest string) error {
	if strings.TrimSpace(dest) == "" {
		return errors.New("backup destination is required")
	}
	if _, err := os.Stat(dest); err == nil {
		return fmt.Errorf("backup destination already exists: %s", dest)
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return fmt.Errorf("create backup directory: %w", err)
	}
	if _, err := p.write.ExecContext(ctx, "VACUUM INTO ?", dest); err != nil {
		_ = os.Remove(dest)
		return fmt.Errorf("snapshot database: %w", err)
	}
	return nil
}

// Checkpoint folds the WAL back into the main database file.
func (p *Pool) Checkpoint(ctx context.Context) error {
	_, err := p.write.ExecContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)")
	return err
}

// IntegrityCheck runs SQLite's integrity_check and fails on any finding.
func (p *Pool) IntegrityCheck(ctx context.Context) error {
	rows, err := p.read.QueryContext(ctx, "PRAGMA integrity_check")
	if err != nil {
		return err
	}
	defer rows.Close()
	var problems []string
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			return err
		}
		if line != "ok" {
			problems = append(problems, line)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(problems) > 0 {
		return fmt.Errorf("database integrity check failed: %s", strings.Join(problems, "; "))
	}
	return nil
}

// ---------------------------------------------------------------------------
// Tx / Conn
// ---------------------------------------------------------------------------

// Tx wraps a SQLite write transaction with both database/sql and pgx-style
// helpers.
type Tx struct{ tx *sql.Tx }

func (t *Tx) Raw() *sql.Tx { return t.tx }

func (t *Tx) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	return t.tx.ExecContext(ctx, query, args...)
}
func (t *Tx) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	return t.tx.QueryContext(ctx, query, args...)
}
func (t *Tx) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	return t.tx.QueryRowContext(ctx, query, args...)
}
func (t *Tx) PrepareContext(ctx context.Context, query string) (*sql.Stmt, error) {
	return t.tx.PrepareContext(ctx, query)
}
func (t *Tx) Exec(ctx context.Context, query string, args ...any) (sql.Result, error) {
	return t.tx.ExecContext(ctx, query, args...)
}
func (t *Tx) Query(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	return t.tx.QueryContext(ctx, query, args...)
}
func (t *Tx) QueryRow(ctx context.Context, query string, args ...any) *sql.Row {
	return t.tx.QueryRowContext(ctx, query, args...)
}
func (t *Tx) Commit(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		_ = t.tx.Rollback()
		return err
	}
	return t.tx.Commit()
}
func (t *Tx) Rollback(ctx context.Context) error {
	err := t.tx.Rollback()
	if errors.Is(err, sql.ErrTxDone) {
		return nil
	}
	return err
}

// Conn is a logical connection handle bound to a Pool.
type Conn struct{ pool *Pool }

func (c *Conn) Release() {}

func (c *Conn) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	return c.pool.ExecContext(ctx, query, args...)
}
func (c *Conn) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	return c.pool.QueryContext(ctx, query, args...)
}
func (c *Conn) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	return c.pool.QueryRowContext(ctx, query, args...)
}
func (c *Conn) PrepareContext(ctx context.Context, query string) (*sql.Stmt, error) {
	return c.pool.PrepareContext(ctx, query)
}
func (c *Conn) Exec(ctx context.Context, query string, args ...any) (sql.Result, error) {
	return c.pool.Exec(ctx, query, args...)
}
func (c *Conn) Query(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	return c.pool.Query(ctx, query, args...)
}
func (c *Conn) QueryRow(ctx context.Context, query string, args ...any) *sql.Row {
	return c.pool.QueryRow(ctx, query, args...)
}
func (c *Conn) BeginTx(ctx context.Context, _ TxOptions) (*Tx, error) {
	return c.pool.BeginTx(ctx, TxOptions{})
}
func (c *Conn) Begin(ctx context.Context) (*Tx, error) { return c.pool.Begin(ctx) }

// ---------------------------------------------------------------------------
// Errors
// ---------------------------------------------------------------------------

// IsUniqueViolation reports whether err is a SQLite uniqueness/primary-key
// constraint failure (the replacement for pgconn.PgError code 23505).
func IsUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	var sqliteErr *sqlite.Error
	if errors.As(err, &sqliteErr) {
		code := sqliteErr.Code()
		return code == 2067 || code == 1555 || code == 19 // SQLITE_CONSTRAINT(_UNIQUE|_PRIMARYKEY)
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "unique constraint") || strings.Contains(msg, "constraint failed: unique") || strings.Contains(msg, "primary key")
}

// IsBusy reports whether err is SQLITE_BUSY / SQLITE_LOCKED.
func IsBusy(err error) bool {
	if err == nil {
		return false
	}
	var sqliteErr *sqlite.Error
	if errors.As(err, &sqliteErr) {
		code := sqliteErr.Code()
		return code == 5 || code == 6 // BUSY, LOCKED
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "database is locked") || strings.Contains(msg, "database table is locked")
}

// ---------------------------------------------------------------------------
// Schema migrations
// ---------------------------------------------------------------------------

// ErrSchemaTooNew is returned when the database file was written by a newer
// build than the running program.
var ErrSchemaTooNew = errors.New("database schema is newer than this program")

type migration struct {
	Version int
	Name    string
	SQL     string
}

func availableMigrations() []migration {
	entries, err := sqlitemigrations.Files.ReadDir("migrations")
	if err != nil {
		panic("read embedded migrations: " + err.Error())
	}
	items := make([]migration, 0, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, ".sql") {
			continue
		}
		body, err := sqlitemigrations.Files.ReadFile("migrations/" + name)
		if err != nil {
			panic("read embedded migration " + name + ": " + err.Error())
		}
		version := 0
		if _, err := fmt.Sscanf(name, "%04d", &version); err != nil || version <= 0 {
			panic("migration file name must start with a 4-digit version: " + name)
		}
		items = append(items, migration{Version: version, Name: name, SQL: string(body)})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Version < items[j].Version })
	return items
}

// LatestSchemaVersion is the highest migration embedded in this build.
func LatestSchemaVersion() int {
	items := availableMigrations()
	if len(items) == 0 {
		return 0
	}
	return items[len(items)-1].Version
}

// Migrate applies pending schema migrations. Before changing an existing
// database it writes a consistent snapshot under backupDir (when non-empty).
// A failure leaves the database exactly as it was: each migration runs inside
// one transaction and SQLite DDL is transactional. It never drops or resets
// data.
func Migrate(ctx context.Context, pool *Pool, backupDir string, logger *slog.Logger) error {
	if logger == nil {
		logger = slog.Default()
	}
	items := availableMigrations()
	if _, err := pool.write.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version INTEGER PRIMARY KEY,
		name TEXT NOT NULL,
		applied_at TIMESTAMPTZ NOT NULL DEFAULT (td_now())
	)`); err != nil {
		return fmt.Errorf("create schema_migrations: %w", err)
	}
	applied := map[int]bool{}
	rows, err := pool.write.QueryContext(ctx, `SELECT version FROM schema_migrations`)
	if err != nil {
		return fmt.Errorf("read applied migrations: %w", err)
	}
	for rows.Next() {
		var v int
		if err := rows.Scan(&v); err != nil {
			rows.Close()
			return err
		}
		applied[v] = true
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	latest := 0
	if len(items) > 0 {
		latest = items[len(items)-1].Version
	}
	for v := range applied {
		if v > latest {
			return fmt.Errorf("%w: database is at schema %d, this build knows up to %d; install the newer Teldrive", ErrSchemaTooNew, v, latest)
		}
	}

	pending := make([]migration, 0)
	for _, m := range items {
		if !applied[m.Version] {
			pending = append(pending, m)
		}
	}
	if len(pending) == 0 {
		return nil
	}

	if backupDir != "" && len(applied) > 0 && pool.cfg.Path != ":memory:" {
		from := 0
		for v := range applied {
			if v > from {
				from = v
			}
		}
		dest := filepath.Join(backupDir, fmt.Sprintf("pre-migrate-v%d-%s.db", from, time.Now().UTC().Format("20060102T150405Z")))
		if err := pool.Backup(ctx, dest); err != nil {
			return fmt.Errorf("automatic backup before schema upgrade failed, upgrade aborted: %w", err)
		}
		logger.Info("database.backup.before_migration", "path", dest, "from_version", from)
	}

	for _, m := range pending {
		tx, err := pool.write.BeginTx(ctx, nil)
		if err != nil {
			return fmt.Errorf("begin migration %s: %w", m.Name, err)
		}
		if _, err := tx.ExecContext(ctx, m.SQL); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("apply migration %s: %w", m.Name, err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations (version, name) VALUES (?, ?)`, m.Version, m.Name); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("record migration %s: %w", m.Name, err)
		}
		if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", m.Version)); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("set user_version for %s: %w", m.Name, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit migration %s: %w", m.Name, err)
		}
		logger.Info("database.migrated", "version", m.Version, "name", m.Name)
	}
	return nil
}

// SchemaVersion returns the highest applied migration version (0 for a fresh
// file).
func SchemaVersion(ctx context.Context, pool *Pool) (int, error) {
	var version sql.NullInt64
	if err := pool.write.QueryRowContext(ctx, `SELECT MAX(version) FROM schema_migrations`).Scan(&version); err != nil {
		return 0, err
	}
	if !version.Valid {
		return 0, nil
	}
	return int(version.Int64), nil
}
