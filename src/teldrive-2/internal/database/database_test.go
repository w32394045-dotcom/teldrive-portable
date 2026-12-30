package database_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/tgdrive/teldrive/v2/internal/database"
	"github.com/tgdrive/teldrive/v2/internal/db/sqlcgen"
	"github.com/tgdrive/teldrive/v2/internal/dbtypes"
)

func openTestDB(t *testing.T) (*database.Pool, string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "teldrive.db")
	pool, err := database.Open(context.Background(), database.Config{Path: path})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = pool.Close() })
	if err := database.Migrate(context.Background(), pool, filepath.Join(dir, "backups"), nil); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return pool, dir
}

func TestMigrateIsIdempotentAndFreshOnlyOnce(t *testing.T) {
	pool, dir := openTestDB(t)
	ctx := context.Background()

	// Re-running migrations changes nothing and creates no backup.
	if err := database.Migrate(ctx, pool, filepath.Join(dir, "backups"), nil); err != nil {
		t.Fatalf("second migrate: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "backups")); !os.IsNotExist(err) {
		t.Fatalf("no backup expected when nothing is pending, err=%v", err)
	}
	version, err := database.SchemaVersion(ctx, pool)
	if err != nil || version != database.LatestSchemaVersion() {
		t.Fatalf("schema version = %d, err=%v, want %d", version, err, database.LatestSchemaVersion())
	}
	if err := pool.IntegrityCheck(ctx); err != nil {
		t.Fatalf("integrity: %v", err)
	}

	q := sqlcgen.New(pool)
	user, err := q.UpsertUser(ctx, sqlcgen.UpsertUserParams{
		UserID:      1001,
		DisplayName: dbtypes.Text("Alice"),
		Premium:     true,
	})
	if err != nil {
		t.Fatalf("UpsertUser: %v", err)
	}
	if user.Role != dbtypes.UserRoleOwner {
		t.Fatalf("first user role = %q, want owner", user.Role)
	}
	second, err := q.UpsertUser(ctx, sqlcgen.UpsertUserParams{UserID: 1002})
	if err != nil {
		t.Fatalf("UpsertUser second: %v", err)
	}
	if second.Role != dbtypes.UserRoleUser {
		t.Fatalf("second user role = %q, want user", second.Role)
	}
	if _, err := q.GetUser(ctx, 1002); err != nil {
		t.Fatalf("GetUser: %v", err)
	}
	if _, err := q.GetUser(ctx, 9999); !errors.Is(err, database.ErrNoRows) {
		t.Fatalf("GetUser missing err = %v, want ErrNoRows", err)
	}

	// A snapshot is a complete, standalone database.
	snapshot := filepath.Join(dir, "backups", "manual.db")
	if err := pool.Backup(ctx, snapshot); err != nil {
		t.Fatalf("backup: %v", err)
	}
	snap, err := database.Open(ctx, database.Config{Path: snapshot})
	if err != nil {
		t.Fatalf("open snapshot: %v", err)
	}
	defer snap.Close()
	if err := snap.IntegrityCheck(ctx); err != nil {
		t.Fatalf("snapshot integrity: %v", err)
	}
	var count int
	if err := snap.Reader().QueryRowContext(ctx, `SELECT count(*) FROM users`).Scan(&count); err != nil || count != 2 {
		t.Fatalf("snapshot users = %d, err=%v", count, err)
	}
}

func TestSchemaTooNewIsRefused(t *testing.T) {
	pool, dir := openTestDB(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `INSERT INTO schema_migrations (version, name) VALUES (9999, 'future.sql')`); err != nil {
		t.Fatal(err)
	}
	err := database.Migrate(ctx, pool, filepath.Join(dir, "backups"), nil)
	if !errors.Is(err, database.ErrSchemaTooNew) {
		t.Fatalf("err = %v, want ErrSchemaTooNew", err)
	}
}

func TestTriggersEmitUserEvents(t *testing.T) {
	pool, _ := openTestDB(t)
	ctx := context.Background()
	q := sqlcgen.New(pool)
	if _, err := q.UpsertUser(ctx, sqlcgen.UpsertUserParams{UserID: 1, Premium: false}); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	folderID := dbtypes.UUID(uuid.New())
	created, err := q.CreateFolder(ctx, sqlcgen.CreateFolderParams{
		ID: folderID, UserID: 1, Name: "docs", ModTime: dbtypes.Time(now),
	})
	if err != nil {
		t.Fatalf("CreateFolder: %v", err)
	}
	if created.Kind != dbtypes.FileKindFolder || created.Status != dbtypes.FileStatusActive {
		t.Fatalf("unexpected folder: %+v", created)
	}
	trashed, err := q.TrashFile(ctx, sqlcgen.TrashFileParams{FileID: folderID, UserID: 1})
	if err != nil || trashed.Status != dbtypes.FileStatusTrashed {
		t.Fatalf("TrashFile: %+v err=%v", trashed, err)
	}
	restored, err := q.RestoreFileSubtree(ctx, sqlcgen.RestoreFileSubtreeParams{UserID: 1, FileID: folderID})
	if err != nil || len(restored) != 1 || restored[0].Status != dbtypes.FileStatusActive {
		t.Fatalf("RestoreFileSubtree: %+v err=%v", restored, err)
	}

	rows, err := pool.Reader().QueryContext(ctx, `SELECT event_type, payload FROM user_events WHERE user_id = 1 ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var types []string
	for rows.Next() {
		var eventType, payload string
		if err := rows.Scan(&eventType, &payload); err != nil {
			t.Fatal(err)
		}
		types = append(types, eventType)
		if payload == "" || payload[0] != '{' {
			t.Fatalf("payload not an object: %q", payload)
		}
	}
	want := []string{"file.created", "file.trashed", "file.restored"}
	if len(types) != len(want) {
		t.Fatalf("events = %v, want %v", types, want)
	}
	for i := range want {
		if types[i] != want[i] {
			t.Fatalf("events = %v, want %v", types, want)
		}
	}
	var lastID int64
	if err := pool.Reader().QueryRowContext(ctx, `SELECT last_event_id FROM user_event_stream_state WHERE user_id = 1`).Scan(&lastID); err != nil || lastID == 0 {
		t.Fatalf("stream state last_event_id=%d err=%v", lastID, err)
	}
}

func TestUniqueViolationDetected(t *testing.T) {
	pool, _ := openTestDB(t)
	ctx := context.Background()
	q := sqlcgen.New(pool)
	if _, err := q.UpsertUser(ctx, sqlcgen.UpsertUserParams{UserID: 1}); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	for i := 0; i < 2; i++ {
		_, err := q.CreateFolder(ctx, sqlcgen.CreateFolderParams{
			ID: dbtypes.UUID(uuid.New()), UserID: 1, Name: "same", ModTime: dbtypes.Time(now),
		})
		if i == 1 && !database.IsUniqueViolation(err) {
			t.Fatalf("duplicate folder err = %v, want unique violation", err)
		}
	}
}

func TestSearchFunctions(t *testing.T) {
	pool, _ := openTestDB(t)
	ctx := context.Background()
	var sim float64
	if err := pool.Reader().QueryRowContext(ctx, `SELECT td_similarity('holiday-photo.jpg', 'holiday photo')`).Scan(&sim); err != nil || sim <= 0.3 {
		t.Fatalf("similarity = %v err=%v", sim, err)
	}
	var matched int
	if err := pool.Reader().QueryRowContext(ctx, `SELECT td_regexp('^IMG_.*[.]JPG$', 'img_001.jpg')`).Scan(&matched); err != nil || matched != 1 {
		t.Fatalf("regexp = %d err=%v", matched, err)
	}
}
