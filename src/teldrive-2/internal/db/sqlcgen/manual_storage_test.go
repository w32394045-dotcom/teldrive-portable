package sqlcgen

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
)

// Regression test for the /api/v1/storage/stats 500: modernc SQLite returns a
// JSON TEXT column as a Go string, which database/sql cannot scan directly into
// *json.RawMessage. The payload-safe method must read a real activity row.
func TestListRecentStorageActivityPayloadScansSQLiteText(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE user_events (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		user_id BIGINT NOT NULL,
		event_type TEXT NOT NULL,
		resource_type TEXT NOT NULL,
		resource_id TEXT,
		generation BIGINT,
		payload TEXT NOT NULL DEFAULT '{}',
		occurred_at TEXT NOT NULL
	)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO user_events
		(user_id, event_type, resource_type, resource_id, generation, payload, occurred_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		42, "file.created", "file", "file-1", 1, `{"name":"movie.mkv","size":734003200}`,
		"2026-12-31 12:00:00.000000000+00:00"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO user_events
		(user_id, event_type, resource_type, resource_id, generation, payload, occurred_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		42, "share.created", "share", "share-1", 1, `{"name":"holiday-photo.jpg"}`,
		"2026-12-31 12:01:00.000000000+00:00"); err != nil {
		t.Fatal(err)
	}
	rows, err := New(db).ListRecentStorageActivityPayload(context.Background(),
		ListRecentStorageActivityParams{UserID: 42, ActivityLimit: 8})
	if err != nil {
		t.Fatalf("ListRecentStorageActivityPayload: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("rows = %d, want 2", len(rows))
	}
	if rows[0].EventType != "share.created" || !strings.Contains(string(rows[0].Payload), "holiday-photo.jpg") {
		t.Fatalf("newest row = %+v payload=%s", rows[0], rows[0].Payload)
	}
	if rows[1].EventType != "file.created" || !strings.Contains(string(rows[1].Payload), "movie.mkv") {
		t.Fatalf("oldest row = %+v payload=%s", rows[1], rows[1].Payload)
	}
	if rows[1].ResourceID.String != "file-1" {
		t.Fatalf("resource id = %q", rows[1].ResourceID.String)
	}
	if !rows[1].OccurredAt.Valid || rows[1].OccurredAt.Time.IsZero() {
		t.Fatalf("occurred_at was not scanned: %+v", rows[1].OccurredAt)
	}
}
